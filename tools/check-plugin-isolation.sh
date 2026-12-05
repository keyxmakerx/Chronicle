#!/usr/bin/env bash
# check-plugin-isolation.sh — fail PRs introducing new plugin-name string
# literals OUTSIDE the owning plugin directory (T-B2, plugin isolation).
#
# Diff-scoped FAIL: only checks lines INTRODUCED by the PR vs origin/main.
# Existing violations in main are grandfathered — this guard only catches
# NEW additions. Covers all plugin slugs; each slug has a per-slug allowlist
# to suppress English-word collisions, URL segments, PackageType enum values,
# addon-slug lookups, and the @layer CSS reservation line.
#
# Forbidden tokens are reconstructed via fragment join so this script can
# scan its own directory tree without matching itself.

set -euo pipefail

# ---------------------------------------------------------------------------
# Token reconstruction — adjacent quoted strings concatenate at shell-runtime
# so these literals never appear in this file and can't self-trigger.
# ---------------------------------------------------------------------------

# foundry_vtt tokens
fv1="fou""ndry-vtt"
fv2="fou""ndry-module"
fv3="fou""ndry_vtt"

# calendar
cal1="cal""endar"

# maps — skip: too common an English word; false-positive rate too high.
# maps_tok="ma""ps"

# media — skip: common English word (media picker, media upload, etc.)
# media_tok="me""dia"

# settings — skip: extremely common English word.
# settings_tok="set""tings"

# syncapi
sync1="syn""capi"

# ai_workspace
ai1="ai""_workspace"

# bestiary
best1="bes""tiary"

# armory
arm1="ar""mory"

# designlab
dl1="des""ignlab"

# sessions — skip: common word.
# sess_tok="ses""sions"

# packages
pkg1="pac""kages"

# npcs — skip: very short; appears in entity names, comments, etc.
# npcs_tok="np""cs"

# widgetbindings
wb1="wid""getbindings"

# timeline
tl1="tim""eline"

# backup / restore — skip: common English words.

# addons — skip: short common word; addon references are integral to most plugins.

# smtp — skip: common abbreviation used in comments everywhere.

# ---------------------------------------------------------------------------
# Per-plugin owned prefixes
# ---------------------------------------------------------------------------

fv_prefix="internal/plugins/fou""ndry_vtt/"
cal_prefix="internal/plugins/cal""endar/"
sync_prefix="internal/plugins/syn""capi/"
ai_prefix="internal/plugins/ai""_workspace/"
best_prefix="internal/plugins/bes""tiary/"
arm_prefix="internal/plugins/ar""mory/"
dl_prefix="internal/plugins/des""ignlab/"
pkg_prefix="internal/plugins/pac""kages/"
wb_prefix="internal/plugins/wid""getbindings/"
tl_prefix="internal/plugins/tim""eline/"

# ---------------------------------------------------------------------------
# Allowlisted files that may legitimately reference any plugin slug
# (e.g. the plugin registry, CI tools, docs)
# ---------------------------------------------------------------------------
# ---------------------------------------------------------------------------
# The four operator-diagnostic test files listed at the end of the array below
# are the unit tests for host.embedded / host.widgets / host.plugins /
# host.deploy-check, whose whole job is to report on plugins: which
# registered, which mounted an embedded static FS, and what is inside it.
# Their fixtures carry plugin slugs ("calendar", "foundry-vtt") as data — a
# URL segment, a map key, an expected output string — not as a cross-plugin
# import, which is what this guard exists to stop.
#
# Listed as full filenames. Matching here is by PREFIX, so these are
# effectively exact — deliberately not the directory, which would exempt
# every future test in internal/systems.
# ---------------------------------------------------------------------------
always_allowed_prefixes=(
  "internal/app/routes.go"
  "internal/app/plugins.go"
  "internal/app/app.go"
  # The usual features a new campaign starts with, named in the composition
  # root so the campaigns plugin only says when; the test pins the list.
  "internal/app/starter_features"
  "tools/"
  ".github/"
  "cmd/"
  "internal/systems/operator_diag_assets_test.go"
  "internal/systems/operator_diag_deploy_test.go"
  "internal/systems/operator_diag_plugins_test.go"
  "internal/app/operator_diag_plugins_test.go"
  # The campaign diagnostics' fixtures: these tests assert what
  # `campaign.config` / `campaign.surfaces` print about the calendar addon
  # specifically — a disabled-addon row, and the sidebar item that links to
  # it — so a non-colliding slug would leave the test asserting nothing about
  # the case it is named for.
  "internal/systems/operator_diag_campaign_test.go"
  # The admin sidebar links every admin page by URL and groups them into
  # sections, one of which is named after the packages area; it renders
  # links only and imports no plugin.
  "internal/templates/layouts/admin_nav_data.go"
  "internal/templates/layouts/admin_nav_data_test.go"
  # sessions/migrations carries `FOREIGN KEY (calendar_id) REFERENCES
  # calendars(id)`, so a sessions row-level test needs the calendar plugin's
  # migrations applied first. It loads them off disk with os.DirFS to avoid a
  # real sessions→calendar import (forbidden by
  # internal/wire/plugin_import_guard_test.go), so the slug here names a
  # migrations directory in a test fixture, not a runtime dependency.
  "internal/plugins/sessions/dbtest_support_test.go"
  # Same case as the sessions entry above: timeline/migrations carries the
  # same calendar_id foreign key, so its real-MariaDB reachability harness
  # loads the calendar plugin's migrations off disk via os.DirFS rather than
  # importing the plugin.
  "internal/plugins/timeline/search_visibility_reachability_test.go"
  # Same reason: its scratch-schema helper applies calendar's migrations first.
  "internal/plugins/timeline/repository_test.go"
  # Test fixtures that name an event's or binding's source by its stored
  # value ("calendar"), the way the rows really hold it.
  "internal/plugins/timeline/scribe_write_visibility_test.go"
  "internal/plugins/widgetbindings/handler_test.go"
  # Same reason: the timeline visibility tests' scratch schema gets calendar's
  # and then timeline's migrations, named by slug in the fixture.
  "internal/app/timeline_entity_visibility_leak_test.go"
  # Pins isCalendarImportPath, the global BodyLimit skipper's route match
  # (app.go, itself already allowed above) against literal URL path
  # fixtures — the exact "URL segment in a test fixture" case this script's
  # own error message names as a legitimate exception, not a cross-plugin
  # code dependency.
  "internal/app/calendar_import_body_limit_test.go"
  # builtinAddons is the catalogue that names every plugin slug by design
  # (one description per addon), so an edit to any entry would otherwise read
  # as a new cross-plugin reference.
  "internal/plugins/addons/service.go"
)

# ---------------------------------------------------------------------------
# const-registry files: narrower than always_allowed_prefixes — for a file
# that DEFINES a colliding const label rather than USING a plugin. Matched
# by EXACT path; only a bare `Name = "slug"` const-assignment line is
# exempt, every other line in the file is checked normally.
#
# import_report.go: two report section/kind labels that happen to spell
# plugin slugs. operator_diag_campaign.go: a layout block type
# (`blockTypeCalendar`) spelling the calendar slug — internal/systems can't
# import a plugin to reuse calendar.PluginSlug directly.
#
# Pinned by tools/test-plugin-isolation.sh (mutation-tests narrowness both
# ways: a const line passes, any other line with the same slug fails).
# ---------------------------------------------------------------------------
const_registry_files=(
  "internal/plugins/campaigns/import_report.go"
  "internal/systems/operator_diag_campaign.go"
  # The sync history's calendar kind: a label on the history wire that the
  # Foundry module sends too, not a use of the calendar plugin.
  "internal/plugins/syncapi/sync_history_kinds.go"
  # AI Import's calendar block: the front-matter value `kind: calendar`, a
  # word of the import format, not a use of the calendar plugin's slug.
  "internal/plugins/ai_workspace/records/calendar_kind.go"
  # AI Import's `what: calendar` lookup: a word of the import format, not a
  # use of the calendar plugin's slug.
  "internal/plugins/ai_workspace/records/lookup_calendar_info.go"
  # The add-on slugs that gate core layout blocks: the entities plugin can't
  # import the owning plugins to reuse their PluginSlug consts.
  "internal/plugins/entities/block_addon_slugs.go"
)

# ---------------------------------------------------------------------------
# Diff base detection
# ---------------------------------------------------------------------------
base="${DIFF_BASE:-}"
if [[ -z "${base}" ]]; then
  if [[ -n "${GITHUB_BASE_REF:-}" ]]; then
    base="origin/${GITHUB_BASE_REF}"
  else
    base="origin/main"
  fi
fi

# Files changed in the PR.
changed_files=$(git diff --name-only "${base}"...HEAD -- '*.go' '*.templ' '*.css' 2>/dev/null || true)
if [[ -z "${changed_files}" ]]; then
  echo "check-plugin-isolation: no changed Go/templ/CSS files vs ${base}; nothing to check."
  exit 0
fi

# ---------------------------------------------------------------------------
# check_token <file> <added_lines> <token_regex> <owned_prefix>
# Returns 0 (clean) or emits a finding to stdout.
# Callers accumulate findings into $violations.
# ---------------------------------------------------------------------------
check_one() {
  local file="$1"
  local added="$2"
  local tok_re="$3"
  local owned="$4"

  # Skip if this file is owned by the plugin.
  case "${file}" in
    "${owned}"*) return 0 ;;
  esac

  # Skip always-allowed paths (app wiring, tools, CI, cmd).
  for ap in "${always_allowed_prefixes[@]}"; do
    case "${file}" in
      "${ap}"*) return 0 ;;
    esac
  done

  # Strip whole-line `//` comments before scanning: a full-line comment that
  # quotes a plugin slug is documentation, not a cross-plugin code reference, and
  # shouldn't trip the guard (RC-15.2 — it flagged doc comments in #530). ONLY
  # lines that START with `//` (after the diff `+` and indentation) are dropped —
  # the entire line is then a comment, so no code can hide behind the skip.
  # Block comments (`/* */`), block-comment continuations (` * `), inline/trailing
  # comments, and CSS `#id` / `*{}` / `* x` selectors are deliberately NOT skipped:
  # dropping a line that merely BEGINS with a comment token would delete the real
  # code after it and open a bypass (e.g. `/* x */ f("calendar")`).
  local code_added
  code_added=$(echo "${added}" | grep -vE '^\+[[:space:]]*//' || true)
  [[ -z "${code_added}" ]] && return 0

  # Amendment R4-S26-A — const-registry files: drop bare const-assignment
  # lines, and ONLY those. The anchored `$` is what keeps this narrow; without
  # it, `X = "calendar"; report.Fail("calendar", …)` would slip through. An
  # inline trailing comment is not permitted either — the declaration must be
  # the whole line, so nothing can hide to the right of it.
  local crf
  for crf in "${const_registry_files[@]}"; do
    if [[ "${file}" == "${crf}" ]]; then
      code_added=$(echo "${code_added}" | grep -vE '^\+[[:space:]]*[A-Za-z_][A-Za-z0-9_]*[[:space:]]*=[[:space:]]*"[^"]*"[[:space:]]*$' || true)
      break
    fi
  done
  [[ -z "${code_added}" ]] && return 0

  if echo "${code_added}" | grep -qE "\"${tok_re}\""; then
    echo "${file}:"
    echo "${code_added}" | grep -nE "\"${tok_re}\"" || true
    echo ""
  fi
}

violations=""
while IFS= read -r file; do
  [[ -z "${file}" ]] && continue
  [[ -f "${file}" ]] || continue  # skip deleted files

  added=$(git diff -U0 "${base}"...HEAD -- "${file}" | grep -E '^\+' | grep -vE '^\+\+\+' || true)
  [[ -z "${added}" ]] && continue

  # Check each plugin token
  hit=$(check_one "${file}" "${added}" "(${fv1}|${fv2}|${fv3})" "${fv_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${cal1}" "${cal_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${sync1}" "${sync_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${ai1}" "${ai_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${best1}" "${best_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${arm1}" "${arm_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${dl1}" "${dl_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${pkg1}" "${pkg_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${wb1}" "${wb_prefix}")
  violations+="${hit}"

  hit=$(check_one "${file}" "${added}" "${tl1}" "${tl_prefix}")
  violations+="${hit}"

done <<< "${changed_files}"

if [[ -n "${violations}" ]]; then
  cat <<MSG
ERROR — new plugin-isolation violations introduced (T-B2 / M-B2.1):

${violations}

Plugin-name string literals must live inside the owning plugin's directory
or pass through the plugin-registration interface (PluginSlug const, service
interfaces, etc.). Tenet T-B2 (plugin isolation).

Existing violations in main are grandfathered. This guard only catches NEW
additions. If your change is a legitimate cross-plugin reference (e.g. the
plugin registry wiring in internal/app/routes.go, a CI tool, or a URL
segment in a test fixture), add the file prefix to always_allowed_prefixes
in this script with a comment citing the allowance.
MSG
  exit 1
fi

echo "check-plugin-isolation: OK — no new plugin-isolation violations introduced."
exit 0
