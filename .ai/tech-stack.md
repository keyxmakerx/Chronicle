# Technology Stack

Exact versions live in `go.mod`, `package.json` and the files named here. This
page says what each thing is for and where it is pinned.

## Core

| Technology | Version | Where it is pinned | Role |
|---|---|---|---|
| Go | `go.mod` | `go.mod`, `Dockerfile`, CI | Server language |
| Echo | v5 | `go.mod` | HTTP framework |
| Templ | `go.mod` (library); the generator separately | generator: `Dockerfile`, `ci.yml`, `live-checks.yml`, `.claude/hooks/session-start.sh`, `CONTRIBUTING.md` | HTML templates compiled to Go |
| HTMX | 2.0 | `static/vendor/htmx.min.js` | Server-driven page updates |
| Alpine.js | 3.14 | `static/vendor/alpine.min.js`, with the collapse add-on | Menus, dialogs, toggles |
| MariaDB | `latest` in compose, 11.4 in CI; 10.11 or later needed | `docker-compose.yml`, `ci.yml` | Database |
| Redis | `alpine` tag in compose, 7 in CI | `docker-compose.yml`, `ci.yml` | Sign-ins, caches |
| Tailwind CSS | 3.4 (standalone binary, no Node) | `tools/tailwind.sh`, `Dockerfile` | CSS |

Rate limits are kept in the server's memory (`internal/middleware/ratelimit.go`),
so they start again after a restart.

## Browser libraries

All are files in `static/vendor/`, committed to the repository. Node is needed
only to rebuild a bundle and to run the JS tests.

| Library | Version | Role |
|---------|---------|------|
| TipTap | `package.json` (3.x) | Page editor; `tiptap-bundle.min.js`, built from `tiptap-bundle.src.js` |
| Mermaid | `package.json` | Diagrams; loaded only when one is drawn; `make mermaid-vendor` |
| three.js | `package.json` | 3D dice; `three-dice.min.js`, built from `three-dice.src.js`, loaded on the first throw; `make dice-vendor` |
| cannon-es | `package.json` | Dice physics; `make dice-vendor` |
| Leaflet + markercluster | 1.9 | Maps |
| D3 | 7.9 | Timeline, relation graph, database explorer |

Loaded from other sites in `base.templ`: Font Awesome 6.5 Free (cdnjs, with an
integrity hash) and the fonts Inter and Spectral (Google Fonts).

## Go packages

| Package | Role |
|---------|------|
| `github.com/labstack/echo/v5` | HTTP |
| `github.com/a-h/templ` | Templates |
| `github.com/go-sql-driver/mysql` | MariaDB driver |
| `github.com/redis/go-redis/v9` | Redis client; `github.com/alicebob/miniredis/v2` stands in for it in tests |
| `github.com/golang-migrate/migrate/v4` | Core migrations, and the `migrate` program behind `make migrate-*` |
| `golang.org/x/crypto` | Password hashing (argon2id) |
| `github.com/pquerna/otp` | Two-factor codes |
| `github.com/coreos/go-oidc/v3`, `golang.org/x/oauth2` | Sign-in provider |
| `github.com/microcosm-cc/bluemonday` | HTML cleaning |
| `github.com/yuin/goldmark`, `github.com/JohannesKaufmann/html-to-markdown`, `github.com/PuerkitoBio/goquery` | Markdown to HTML and back, reading HTML |
| `github.com/gorilla/websocket` | Live updates |
| `golang.org/x/image` | Picture formats and resizing |
| `github.com/extism/go-sdk` + `github.com/tetratelabs/wazero` | WASM extensions |
| `github.com/google/uuid` | Ids |

## Developer tools

| Tool | For |
|------|---------|
| `air` | `make dev`, hot reload |
| `templ` | `make templ` |
| `tailwindcss` | `make tailwind`; the binary is fetched into `bin/` |
| `golangci-lint`, `gosec`, `govulncheck` | Lint and security checks |
| `migrate` | `make migrate-up`, `migrate-down`, `migrate-create` |

## Containers

| Service | Image | Notes |
|---------|-------|------|
| `chronicle` | `ghcr.io/keyxmakerx/chronicle`, or `chronicle:local` from source | Serves HTTP itself, no nginx |
| `chronicle-db` | `mariadb:latest` | |
| `chronicle-redis` | `redis:alpine` | 128 MB, drops the least used keys, append-only file on |

## Settings

`internal/config/config.go` (`Load()`) reads them. `docs/deployment.md` §5 lists
each with its default; a test fails when one is missing there.
