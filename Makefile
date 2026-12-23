# ============================================================================
# Chronicle Makefile
# ============================================================================
# All development commands for the Chronicle project.
# Run `make help` for a list of available targets.
# ============================================================================

# --- Variables ---
APP_NAME    := chronicle
BUILD_DIR   := ./bin
MAIN_PKG    := ./cmd/server
MIGRATIONS  := ./db/migrations
DOCKER_COMP := docker-compose.yml
# Overlay that swaps the published GHCR image for a local source build. Kept
# separate so the published tag has exactly one producer — see the file header.
DOCKER_COMP_BUILD := docker-compose.build.yml
# Overlay for `make docker-up`: publishes MariaDB and Redis on loopback.
DOCKER_COMP_DEV := docker-compose.dev.yml

# Database URL for migrations (override via env or .env file)
DATABASE_URL ?= mysql://chronicle:chronicle@tcp(localhost:3306)/chronicle

# --- Help ---
.PHONY: help
help: ## Show this help message
	@grep -E '^[a-zA-Z_-]+:.*?## .*$$' $(MAKEFILE_LIST) | sort | \
		awk 'BEGIN {FS = ":.*?## "}; {printf "\033[36m%-20s\033[0m %s\n", $$1, $$2}'

# --- Development ---
.PHONY: dev
# Both read .env when it exists (tools/with-env.sh); exported variables win.
dev: ## Start dev server with hot reload (air)
	./tools/with-env.sh air

.PHONY: run
run: ## Run the server directly (no hot reload)
	./tools/with-env.sh go run $(MAIN_PKG)

# --- Build ---
# `build` depends on `templ`: *_templ.go is generated and gitignored, so a
# clean checkout has none of it. `rm -f` first so a failed build can't leave a
# stale binary that looks fresh. No -ldflags: the Go toolchain stamps
# vcs.revision/vcs.time/vcs.modified automatically when git is on PATH, and
# internal/hostinfo reads those stamps.
.PHONY: build
build: templ ## Build production binary (regenerates templ first)
	rm -f $(BUILD_DIR)/$(APP_NAME)
	CGO_ENABLED=0 go build -o $(BUILD_DIR)/$(APP_NAME) $(MAIN_PKG)

.PHONY: clean
clean: ## Remove built artifacts
	rm -rf $(BUILD_DIR) tmp/

# --- Code Generation ---
.PHONY: templ
templ: ## Regenerate Templ .go files from .templ sources
	templ generate

.PHONY: foundry-error-catalog
foundry-error-catalog: ## Regenerate the foundry_vtt error-catalog.json from errors.go
	go run ./cmd/foundry-error-catalog

.PHONY: tailwind
tailwind: ## Regenerate Tailwind CSS (pinned binary, fetched into bin/ on first use)
	./tools/tailwind.sh -i static/css/input.css -o static/css/app.css --minify

.PHONY: tailwind-watch
tailwind-watch: ## Watch mode for Tailwind CSS
	./tools/tailwind.sh -i static/css/input.css -o static/css/app.css --watch

.PHONY: tiptap-bundle
tiptap-bundle: ## Rebuild TipTap editor bundle (table extensions, etc.)
	npx esbuild static/vendor/tiptap-bundle.src.js --bundle --minify --outfile=static/vendor/tiptap-bundle.min.js --format=iife --global-name=__TipTapInternal

.PHONY: generate
generate: templ tailwind ## Run all code generation (templ + tailwind)

# --- Testing ---
.PHONY: test
test: ## Run all tests
	go test ./... -v

.PHONY: test-unit
test-unit: ## Run unit tests only (skip integration)
	go test ./... -v -short

.PHONY: test-int
test-int: ## Run the tests with the database ones (needs CHRONICLE_TEST_DB_DSN)
	@# Database tests skip when no database answers, and a skip reads as a pass.
	@# So require the DSN, run every package (database tests share no naming
	@# rule), and require proof that one reached the server.
	@if [ -z "$$CHRONICLE_TEST_DB_DSN" ]; then \
		echo "test-int: set CHRONICLE_TEST_DB_DSN, or run 'make test-int-local'" >&2; exit 2; \
	fi
	bash -o pipefail -c 'go test ./... -v -count=1 -timeout 20m 2>&1 | tee test-int.log'
	@grep -q -- '--- PASS: TestDB_' test-int.log || { \
		echo "test-int: no database test ran; is the server in CHRONICLE_TEST_DB_DSN up?" >&2; exit 1; }

.PHONY: test-freshdb
test-freshdb: ## Replay core + every plugin migration against a NEVER-migrated schema (requires running DB)
	# Every other integration test assumes `make migrate-up` already ran, so
	# this replays the real bootstrap (core migrations -> plugin migrations)
	# against a throwaway schema. Creates and drops its own scratch schema;
	# never touches the dev database.
	go test ./cmd/server/ -v -run 'TestFreshDatabase_|TestUpgradeDatabase_'
	# Also exercises the plugin-migration pre-flight + resume-after-partial-
	# failure logic against a half-applied migration.
	go test ./internal/database/ -v -run 'TestPluginMigration_'

.PHONY: test-cover
test-cover: ## Run tests with coverage report
	go test ./... -coverprofile=coverage.out
	go tool cover -html=coverage.out -o coverage.html

.PHONY: mermaid-vendor
mermaid-vendor: ## Copy the pinned Mermaid build (package.json) into static/vendor
	npm ci --no-audit --no-fund
	cp node_modules/mermaid/dist/mermaid.min.js static/vendor/mermaid.min.js

.PHONY: dice-vendor
dice-vendor: ## Rebuild the dice's three.js bundle and copy cannon-es (pinned in package.json) into static/vendor
	npm ci --no-audit --no-fund
	npx esbuild static/vendor/three-dice.src.js --bundle --minify --format=esm --legal-comments=eof --outfile=static/vendor/three-dice.min.js
	cp node_modules/cannon-es/dist/cannon-es.js static/vendor/cannon-es.js

.PHONY: cutout
cutout: ## Fetch the token maker's smart cutout into static/vendor/cutout (about 60 MB, not in git)
	python3 -m venv bin/cutout-venv
	bin/cutout-venv/bin/pip install -q onnxruntime==1.31.1 onnx==1.23.2
	bin/cutout-venv/bin/python -I tools/fetch_cutout.py static/vendor/cutout

.PHONY: test-js
test-js: ## Run JS runtime tests (sidebar, availability, widgets — node --test)
	node --test test/js/*.test.mjs

# playwright is resolved from NODE_PATH (a global install), not a devDependency,
# so the repo carries no browser-sized dependency tree; CI and local setups
# both put it in the global root. Override NODE_PATH to point elsewhere.
.PHONY: test-e2e
test-e2e: ## Run Playwright browser tests (needs global playwright + chromium)
	NODE_PATH="$${NODE_PATH:-$$(npm root -g)}" node --test test/e2e/*.spec.mjs

# Starts the real binary on an EMPTIED scratch database (DB_NAME, default
# chronicle_live) and runs the click-path checks in test/live against it.
.PHONY: test-live
test-live: ## Run the live checks against a scratch instance (needs MariaDB + Redis)
	./tools/live-checks.sh

# Crawls a RUNNING scratch instance (SMOKE_BASE, default localhost:8080) and
# fails on any server error or page crash. It writes an account and a
# campaign, so never point it at production.
.PHONY: smoke
smoke: ## Crawl a running scratch instance for server errors and page crashes
	NODE_PATH="$${NODE_PATH:-$$(npm root -g)}" node tools/smoke-crawl.mjs

# --- Linting & Security ---
# --- Local CI ---
# `make verify` runs the same checks as the CI "Build & Test" and "JS tests"
# jobs, so a green run here is the strongest local signal a PR will land green.
#
# NOT included, each a CI job of its own: golangci-lint (`make lint`),
# govulncheck (`make vuln`), and whatever needs a database, a running server or
# Docker (`make test-int-local`, `test-e2e`, `player-crawl`, `full-stack-check`,
# tools/test-restore-drill.sh).
#
# The diff-scoped guards resolve their base as origin/main and need real git
# history; in a shallow clone they silently report OK. Override with
# DIFF_BASE=<ref>.
.PHONY: verify
verify: ## Run the full local CI sequence (templ → build → vet → guards → go test → js test)
	@echo "==> templ generate";                templ generate
	@echo "==> go build ./...";                go build ./...
	@echo "==> go vet ./...";                  go vet ./...
	@echo "==> guard: no-instance-hostname";   ./tools/check-no-instance-hostname.sh
	@echo "==> guard: plugin-isolation (self-test)"; ./tools/test-plugin-isolation.sh
	@echo "==> guard: plugin-isolation";       ./tools/check-plugin-isolation.sh
	@echo "==> guard: comment-clutter (self-test)"; ./tools/test-comment-clutter.sh
	@echo "==> guard: comment-clutter";        ./tools/check-comment-clutter.sh
	@echo "==> restore.sh self-test";          ./tools/test-restore-script.sh
	@echo "==> with-env.sh self-test";         ./tools/test-with-env.sh
	@echo "==> guard: migration-immutability"; ./tools/check-migration-immutability.sh
	@echo "==> guard: migration-numbers";     ./tools/check-migration-numbers.sh
	@echo "==> guard: live-check todos";      ./tools/check-live-todos.sh
	@echo "==> guard: v2-motion-discipline";   ./tools/check-v2-motion-discipline.sh
	@echo "==> guard: page-scripts";           ./tools/check-page-scripts.sh
	@echo "==> guard: decision-citations";     ./tools/check-decision-citations.sh
	@echo "==> guard: widget-mounts";          ./tools/check-widget-mounts.sh
	@echo "==> guard: z-index";               ./tools/check-z-index.sh
	@echo "==> guard: escape-helpers";         ./tools/check-escape-helpers.sh
	@echo "==> guard: customize-discipline";   ./tools/check-customize-discipline.sh
	@echo "==> guard: templ-packages";         ./tools/check-templ-packages.sh
	@echo "==> guard: date-format";            ./tools/check-date-format.sh
	@echo "==> guard: accent-text";            ./tools/check-accent-text.sh
	@echo "==> guard: css-emissions (self-test)"; ./tools/test-css-emissions.sh
	@echo "==> guard: css-emissions";          ./tools/check-css-emissions.sh
	@echo "==> guard: foundry-vendored (self-test)"; ./tools/test-foundry-vendored.sh
	@echo "==> guard: foundry-vendored";       ./tools/check-foundry-vendored.sh
	@echo "==> guard: sky-shaders";             node tools/build-sky-shaders.mjs --check
	@echo "==> go test ./... -short";          go test ./... -short
	@echo "==> make test-js";                  $(MAKE) test-js
	@echo "==> verify: OK"

.PHONY: lint
lint: ## Run golangci-lint
	golangci-lint run ./...

.PHONY: check-scrub
check-scrub: ## Verify operator instance hostnames are absent from source
	./tools/check-no-instance-hostname.sh

.PHONY: security
security: ## Run gosec security scanner
	gosec ./...

.PHONY: vuln
vuln: ## Run govulncheck (same allow-list as CI)
	./tools/check-govulncheck.sh

# --- Database Migrations ---
.PHONY: migrate-up
migrate-up: ## Apply all pending migrations
	migrate -path $(MIGRATIONS) -database "$(DATABASE_URL)" up

.PHONY: migrate-down
migrate-down: ## Rollback last migration
	migrate -path $(MIGRATIONS) -database "$(DATABASE_URL)" down 1

.PHONY: migrate-create
migrate-create: ## Create new migration (usage: make migrate-create NAME=description)
	migrate create -ext sql -dir $(MIGRATIONS) -seq $(NAME)

.PHONY: migrate-status
migrate-status: ## Show current migration version
	migrate -path $(MIGRATIONS) -database "$(DATABASE_URL)" version

.PHONY: seed
seed: ## Seed dev database with sample data (TODO: implement cmd/seed)
	@echo "cmd/seed not yet implemented. Default entity types are seeded automatically when creating a campaign."

# --- Docker ---
.PHONY: docker-up
test-db-up: ## Start a local MariaDB for integration tests WITHOUT Docker (port 13306)
	@./tools/start-test-db.sh

test-db-down: ## Stop the local test MariaDB
	@./tools/start-test-db.sh --stop

test-int-local: ## Run integration tests against the local test MariaDB (starts it if needed)
	@./tools/start-test-db.sh >/dev/null
	@CHRONICLE_TEST_DB_DSN='root@tcp(127.0.0.1:13306)/' go test ./... -count=1 -timeout 20m

# The dev overlay publishes both on 127.0.0.1 so a source run can reach them.
docker-up: ## Start MariaDB + Redis containers for a source run (localhost:3306, localhost:6379)
	docker compose -f $(DOCKER_COMP) -f $(DOCKER_COMP_DEV) up -d chronicle-db chronicle-redis

.PHONY: docker-down
docker-down: ## Stop all containers
	docker compose -f $(DOCKER_COMP) down

.PHONY: docker-logs
docker-logs: ## Tail container logs
	docker compose -f $(DOCKER_COMP) logs -f

# Building from source goes through the override file, which tags the result
# `chronicle:local` instead of the GHCR name, so a local build can never be
# mistaken for (or silently replace) the published image. See
# docker-compose.build.yml.
.PHONY: docker-build
docker-build: ## Build the Chronicle Docker image locally (tags chronicle:local)
	docker compose -f $(DOCKER_COMP) -f $(DOCKER_COMP_BUILD) build chronicle

.PHONY: docker-all
docker-all: ## Start full stack from the PUBLISHED image (pulls first)
	docker compose -f $(DOCKER_COMP) up -d

.PHONY: docker-all-local
docker-all-local: ## Start full stack from a LOCAL source build (chronicle:local)
	docker compose -f $(DOCKER_COMP) -f $(DOCKER_COMP_BUILD) up -d --build

.PHONY: player-crawl
player-crawl: ## Seed hidden content in a scratch instance, walk it as player, scribe and stranger (CRAWL_BASE=url)
	CRAWL_BASE="$(or $(CRAWL_BASE),http://localhost:8080)" node tools/player-crawl/run.mjs

# Same script CI runs. Uses its own compose project and throwaway secrets, and
# deletes what it created; refuses to run beside a stack that uses the fixed
# container names.
.PHONY: full-stack-check
full-stack-check: ## Build from source, boot the full compose stack, wait for /healthz, tear down
	./tools/full-stack-check.sh

# ============================================================================
# Backup & Restore
# ============================================================================
# Operator-facing wrappers around scripts/backup.sh and scripts/restore.sh.
# All targets invoke the script inside the chronicle container, where
# mariadb-client and the data volume are already in place. See
# docs/deployment.md for the full operator runbook.

.PHONY: backup
backup: ## Snapshot DB + media to $$BACKUP_DIR (pass BACKUP_ARGS for flags)
	docker compose -f $(DOCKER_COMP) exec -T chronicle /app/scripts/backup.sh $(BACKUP_ARGS)

.PHONY: backup-check
backup-check: ## Validate backup environment without writing anything
	docker compose -f $(DOCKER_COMP) exec -T chronicle /app/scripts/backup.sh --check

.PHONY: backup-list
backup-list: ## List backup artifacts in the chronicle-data volume
	docker compose -f $(DOCKER_COMP) exec -T chronicle ls -lh /app/data/backups

.PHONY: restore
# A one-off container, not `exec`, because Chronicle has to be stopped first.
# The target refuses here while the chronicle container is running; restore.sh
# checks again over the compose network.
restore: ## Restore from a manifest, Chronicle stopped (usage: docker compose stop chronicle; make restore RESTORE_ARGS="--manifest /app/data/backups/chronicle_manifest_TS.txt --force")
	@if [ -n "$$(docker compose -f $(DOCKER_COMP) ps --status running -q chronicle)" ]; then \
		echo "RESTORE=failed reason=server_running: run 'docker compose stop chronicle' first" >&2; exit 2; \
	fi
	docker compose -f $(DOCKER_COMP) run --rm chronicle sh /app/scripts/restore.sh $(RESTORE_ARGS)
