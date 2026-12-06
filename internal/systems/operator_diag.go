// Package systems — operator_diag.go is the operator-facing analogue of the
// campaign AI-Export: a catalog of named, read-only diagnostics the admin runs
// and pastes to the AI assistant.
//
// Why a CATALOG and not one big dump: a monolithic export wastes the assistant's
// context with data it didn't ask for. Instead the assistant requests ONE named
// diagnostic at a time (e.g. "run `system.files drawsteel`"); the operator runs
// just that and pastes a small, targeted result. The full dump (`system.health`)
// exists but is opt-in — requested by name only when actually needed.
//
// Safety: read-only by construction (only stats/hashes files the loader already
// serves; the probe commands are SUGGESTED, never executed by Chronicle). All
// output passes through redactSecrets as defense-in-depth, so a future diagnostic
// that accidentally surfaces a config value can't leak a credential.
package systems

import (
	"fmt"
	"html"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
)

// InstalledPackage is the package-manager's view of one installed system,
// injected from the packages plugin via SetInstalledPackagesProvider (dependency
// inversion — systems must not import packages). Powers the installed-vs-loaded
// and on-disk-versions diagnostics.
type InstalledPackage struct {
	Slug        string
	Version     string // the DB's installed_version
	InstallPath string // the version dir the last install wrote
}

// installedPackagesFn returns the installed system packages, or nil if the
// packages plugin hasn't wired it (in which case the relevant diagnostics say so
// rather than failing).
var installedPackagesFn func() []InstalledPackage

// SetInstalledPackagesProvider wires the packages plugin's installed-system list
// so the cross-layer diagnostics can compare DB state to the live loader. Called
// once at startup from the app wiring.
func SetInstalledPackagesProvider(fn func() []InstalledPackage) { installedPackagesFn = fn }

// Diagnostic is one named, read-only check in the catalog. Adding a diagnostic =
// appending one of these — the renderer, route, and redaction are unchanged
// ("modular and templated"). Run returns markdown; Arg is "" for no-argument
// diagnostics.
type Diagnostic struct {
	Name     string                  // dotted id the assistant requests, e.g. "system.files"
	Title    string                  // human title
	Desc     string                  // one-line "what you get / when to use"
	ArgHint  string                  // "" when the diagnostic takes no argument
	FullDump bool                    // true = heavy/verbose; a batch must set full_dump:true to authorize it
	Run      func(arg string) string // produces the (pre-redaction) markdown result
}

// diagnosticCatalog is the registry. Ordered cheapest/most-common first.
func diagnosticCatalog() []Diagnostic {
	return []Diagnostic{
		// host.* comes FIRST: every diagnostic below describes what the server
		// is serving, and all are worthless if the build itself is wrong.
		// Defined in operator_diag_host.go.
		hostBuildDiagnostic(),
		// The composite is the ONE thing to run after a deploy: it assembles
		// what host.build, host.assets, host.embedded and
		// packages.installed-vs-loaded each answer separately. Defined in
		// operator_diag_deploy.go.
		hostDeployCheckDiagnostic(),
		hostRuntimeDiagnostic(),
		// What the server has been getting WRONG, defined in
		// operator_diag_errors.go — the diagnostic route to that question
		// instead of shell/log access. The summary is usually the better
		// first read; its Desc says so.
		hostErrorsDiagnostic(),
		hostErrorsSummaryDiagnostic(),
		// The asset half of the same question, defined in
		// operator_diag_assets.go. host.embedded sits alongside host.assets
		// because Chronicle serves its front-end from TWO places — the on-disk
		// static root and each plugin's //go:embed-ed FS — and only one of
		// them is reachable by a shell.
		hostAssetsDiagnostic(),
		hostAssetContainsDiagnostic(),
		hostEmbeddedDiagnostic(),
		hostEmbeddedContainsDiagnostic(),
		// The extension tiers, defined in operator_diag_plugins.go.
		// host.widgets answers "what widget versions are live?" and
		// host.plugins answers "is this plugin even loaded?" — both
		// interpretations of the same two storage mechanisms listed above.
		hostWidgetsDiagnostic(),
		hostPluginsDiagnostic(),
		{
			Name:  "system.versions",
			Title: "Loaded system versions (compact)",
			Desc:  "One line per loaded system: id, served version, source, served dir. The first thing to check for 'is the new version live?'.",
			Run: func(string) string {
				var b strings.Builder
				b.WriteString("## system.versions\n\n")
				h := LoadedHealth()
				if len(h) == 0 {
					b.WriteString("_No systems loaded._\n")
					return b.String()
				}
				for _, s := range h {
					fmt.Fprintf(&b, "- `%s` v**%s** (%s) — `%s`\n", s.ID, s.Version, s.Source, s.Dir)
				}
				return b.String()
			},
		},
		{
			Name:    "system.files",
			Title:   "Served file fingerprints for ONE system",
			Desc:    "size + sha256[:16] + mtime of each widget/manifest file for the given system id. Use to prove which build the loader serves.",
			ArgHint: "<system-id>",
			Run: func(arg string) string {
				var b strings.Builder
				fmt.Fprintf(&b, "## system.files %s\n\n", arg)
				h := LoadedHealth()
				if arg == "" {
					b.WriteString("_Needs a system id. Loaded ids: ")
					ids := make([]string, 0, len(h))
					for _, s := range h {
						ids = append(ids, "`"+s.ID+"`")
					}
					b.WriteString(strings.Join(ids, ", ") + "._\n")
					return b.String()
				}
				for _, s := range h {
					if s.ID != arg {
						continue
					}
					fmt.Fprintf(&b, "loaded v**%s** from `%s`\n\n", s.Version, s.Dir)
					for _, f := range s.Files {
						if f.Exists {
							fmt.Fprintf(&b, "- `%s` — %d · `%s` · %s\n", f.Path, f.Size, f.SHA256, f.ModTime)
						} else {
							fmt.Fprintf(&b, "- `%s` — **MISSING**\n", f.Path)
						}
					}
					return b.String()
				}
				fmt.Fprintf(&b, "_No loaded system with id %q._\n", arg)
				return b.String()
			},
		},
		{
			Name:     "system.health",
			Title:    "FULL systems health (all systems + all file hashes)",
			Desc:     "The complete served-reality dump. Larger — request only when a targeted diagnostic isn't enough.",
			FullDump: true,
			Run: func(string) string {
				var b strings.Builder
				renderSystemsSection(&b, LoadedHealth())
				return b.String()
			},
		},
		{
			Name:  "packages.installed-vs-loaded",
			Title: "Installed (DB) vs loaded (registry) per system package",
			Desc:  "THE check for 'Admin▸Packages says X but the old file renders': compares each installed system package's version to what the loader actually serves (matched by install path). Flags 'installed but NOT loaded' and version mismatches.",
			Run:   func(string) string { return renderInstalledVsLoaded() },
		},
		{
			Name:  "packages.on-disk-versions",
			Title: "All on-disk version folders per package (find shadowing leftovers)",
			Desc:  "Lists every installed version folder for each system package, tagging which is the DB-installed one and which the loader actually serves — surfaces a stale folder shadowing the newest.",
			Run:   func(string) string { return renderOnDiskVersions() },
		},
		{
			Name:  "packages.prune-preview",
			Title: "Stale version folders that cleanup would reclaim (dry-run)",
			Desc:  "Read-only: lists old on-disk version folders per package that are safe to delete — everything EXCEPT the newest, the DB-installed, and any currently-loaded version — with sizes and a reclaimable total. Nothing is deleted.",
			Run:   func(string) string { return renderPrunePreview() },
		},
		{
			Name:  "systems.load-events",
			Title: "System loader event log (discovered / skipped / failed)",
			Desc:  "The loader's in-memory events: what loaded, which duplicate copy was SKIPPED (and why), and load failures. Answers 'did the new version load, and if a copy was ignored, why?'.",
			Run:   func(string) string { return renderLoadEvents(DiagnosticEvents()) },
		},
		{
			Name:    "system.file-contains",
			Title:   "Check a served file for marker string(s)",
			Desc:    "Reads a served widget/manifest file (clamped to its system dir) and reports whether each comma-separated marker is present — confirms the live build's CONTENT, not just its hash.",
			ArgHint: "<system-id>:<relative-path>:<marker[,marker2]>",
			Run:     renderFileContains,
		},
		{
			Name:  "campaigns.list",
			Title: "List campaigns (id, name, slug)",
			Desc:  "All campaigns with their ids — the entry point for the entity.* and campaign.* diagnostics, which all need a campaign id. Run this first if you don't know the id.",
			Run:   renderCampaignList,
		},
		// The campaign family, placed after the discovery entry that supplies
		// their argument. They answer a different question from everything
		// above: host.* says WHICH CODE IS RUNNING, these say WHY THIS
		// CAMPAIGN LOOKS LIKE THIS. Defined in operator_diag_campaign.go.
		campaignSurfacesDiagnostic(),
		campaignConfigDiagnostic(),
		// The calendar plugin's own state, narrower than campaign.config's
		// addon row: counts, migration version, Foundry sync state. Defined
		// in operator_diag_calendar.go (calendar-v5 seams, #778).
		calendarStatsDiagnostic(),
		{
			Name:    "entity.types",
			Title:   "List a campaign's entity types (id, slug, preset, count)",
			Desc:    "Discover the entity types in a campaign so you can pass the right type to entity.field-coverage — no need to know ids.",
			ArgHint: "<campaignId>",
			Run:     renderEntityTypes,
		},
		{
			Name:    "entity.find",
			Title:   "Search a campaign's entities by name",
			Desc:    "Find an entity (and its id) by a name/slug substring — so you can target entity.fields / sync.inbound without knowing the id.",
			ArgHint: "<campaignId>:<nameQuery>",
			Run:     renderEntityFind,
		},
		{
			Name:    "entity.fields",
			Title:   "Stored field values for ONE entity",
			Desc:    "Dumps an entity's stored field key→value map (redacted). THE check for 'is this hero's data actually populated?' when a sheet renders blank.",
			ArgHint: "<campaignId>:<entityIdOrSlug>",
			Run:     renderEntityFields,
		},
		{
			Name:    "entity.sync-mappings",
			Title:   "Is this entity linked to an external (Foundry) actor?",
			Desc:    "Shows the sync mappings for an entity (external system/id ↔ chronicle id, last sync). No mappings = nothing will ever sync to it — the root cause of a permanently-blank hero.",
			ArgHint: "<campaignId>:<entityIdOrSlug>",
			Run:     renderEntitySyncMappings,
		},
		{
			Name:    "entity.field-coverage",
			Title:   "Declared-field population across a type's entities",
			Desc:    "For one entity type, shows how many of its declared fields are actually non-empty across its entities (emptiest first). Surfaces 'declared but never populated' — the backfill/sync smell.",
			ArgHint: "<campaignId>:<entityTypeIdOrName>",
			Run:     renderFieldCoverage,
		},
		{
			Name:    "sync.inbound",
			Title:   "Recent inbound sync payloads for ONE entity (what Foundry SENT)",
			Desc:    "The most recent field payloads an external client (e.g. the Foundry module) sent for this entity. Compare against entity.fields to see if data is arriving but not stored.",
			ArgHint: "<campaignId>:<entityIdOrSlug>",
			Run:     renderSyncInbound,
		},
		{
			Name:  "sync.recent",
			Title: "Recent inbound sync payloads across ALL entities",
			Desc:  "The last several inbound field payloads from external clients, newest first — a quick 'is anything syncing at all?' check.",
			Run:   func(string) string { return renderSyncRecent() },
		},
		{
			Name:  "probes",
			Title: "Run-and-paste-back probe library (including the traps)",
			Desc:  "docker / browser-console / SQL commands for state the server CAN'T self-report (the browser's cached ?v=, on-disk folders, logs, the Docker daemon's view). Also carries the TRAP annotations: which natural-looking shell commands return a truthful-but-misleading answer, and which host.* diagnostic to prefer instead.",
			Run: func(string) string {
				var b strings.Builder
				renderProbesSection(&b, defaultProbes())
				return b.String()
			},
		},
	}
}

// renderCatalog is the default landing (no ?name): a tiny menu the assistant
// reads to decide what to request next. Deliberately small — no payload data.
func renderCatalog(cat []Diagnostic) string {
	var b strings.Builder
	b.WriteString("# Chronicle Operator Diagnostics — catalog\n\n")
	b.WriteString("Read-only, secret-redacted. The AI assistant names ONE diagnostic; you run it and paste the (small, targeted) result back. Run with `GET /admin/diagnostics?name=<name>[&arg=<arg>]`.\n\n")
	for _, d := range cat {
		arg := ""
		if d.ArgHint != "" {
			arg = " `" + d.ArgHint + "`"
		}
		fmt.Fprintf(&b, "- **`%s`**%s — %s\n", d.Name, arg, d.Desc)
	}
	b.WriteString("\nThe assistant should request the cheapest diagnostic that answers its question; `system.health` (full dump) only when a targeted one won't do.\n")
	return b.String()
}

// RenderDiagnosticsHTML builds a self-contained interactive admin page (no Templ
// dependency): a Run button per catalog diagnostic, an arg box for the ones that
// take one, a result pane, and a Copy button. It fetches the SAME endpoint with
// ?name=… (which returns markdown) — so the human clicks instead of typing URLs,
// then copies the small result to the assistant. Browsers reach this via content
// negotiation on the bare /admin/diagnostics path.
func RenderDiagnosticsHTML(cat []Diagnostic) string {
	var rows strings.Builder
	for _, d := range cat {
		arg := ""
		if d.ArgHint != "" {
			arg = fmt.Sprintf(`<input class="arg" data-for="%s" placeholder="%s" size="18">`,
				html.EscapeString(d.Name), html.EscapeString(d.ArgHint))
		}
		fmt.Fprintf(&rows, `<div class="diag"><div class="row"><button class="run" data-name="%s">Run</button> <b>%s</b> %s</div><div class="desc">%s</div></div>`,
			html.EscapeString(d.Name), html.EscapeString(d.Name), arg, html.EscapeString(d.Desc))
	}
	// The JS fetches /admin/diagnostics?name=…&arg=… (markdown), shows it, and
	// copies it. Output is set via textContent (never innerHTML) — no injection.
	return `<!doctype html><html lang="en"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Operator Diagnostics — Chronicle</title>
<style>
body{font-family:system-ui,-apple-system,sans-serif;max-width:920px;margin:24px auto;padding:0 16px;background:#0f172a;color:#e2e8f0;line-height:1.5}
h1{font-size:20px;margin:0 0 4px} p.lead{color:#94a3b8;margin:0 0 16px;font-size:14px}
a{color:#60a5fa}
.diag{border:1px solid #334155;border-radius:8px;padding:10px 12px;margin:8px 0;background:#1e293b}
.row{display:flex;align-items:center;gap:8px;flex-wrap:wrap}
.diag b{font-family:ui-monospace,monospace;font-size:13px}
.desc{color:#94a3b8;font-size:13px;margin-top:6px}
button{background:#2563eb;color:#fff;border:0;border-radius:6px;padding:5px 12px;cursor:pointer;font:inherit}
button:hover{background:#1d4ed8}
input.arg{background:#0f172a;border:1px solid #334155;color:#e2e8f0;border-radius:6px;padding:5px 8px;font:inherit}
#bar{display:flex;gap:8px;align-items:center;margin:16px 0 6px}
#status{color:#94a3b8;font-size:13px}
pre{white-space:pre-wrap;word-break:break-word;background:#0b1220;border:1px solid #334155;border-radius:8px;padding:12px;max-height:60vh;overflow:auto;font-size:12.5px}
</style></head><body>
<h1>Operator Diagnostics</h1>
<p class="lead">Read-only &amp; secret-redacted. The assistant names a check; run it here and paste the result back. (Probes that need a shell/console are listed by the <b>probes</b> check.)</p>
` + rows.String() + `
<div id="bar"><button id="copy">Copy result</button><span id="status"></span></div>
<pre id="out">— run a check above —</pre>
<script>
(function(){
  var out=document.getElementById('out'), status=document.getElementById('status');
  function argFor(name){var el=document.querySelector('input.arg[data-for="'+CSS.escape(name)+'"]');return el?el.value.trim():'';}
  document.querySelectorAll('button.run').forEach(function(b){
    b.addEventListener('click',function(){
      var name=b.getAttribute('data-name');
      var url='/admin/diagnostics?name='+encodeURIComponent(name);
      var a=argFor(name); if(a) url+='&arg='+encodeURIComponent(a);
      status.textContent='running '+name+'…'; out.textContent='';
      fetch(url,{headers:{'Accept':'text/markdown'}}).then(function(r){return r.text();})
        .then(function(t){out.textContent=t; status.textContent=name;})
        .catch(function(e){out.textContent='error: '+e; status.textContent='';});
    });
  });
  document.getElementById('copy').addEventListener('click',function(){
    var t=out.textContent||'';
    (navigator.clipboard&&navigator.clipboard.writeText(t)||Promise.reject()).then(function(){status.textContent='copied';},function(){
      var r=document.createRange();r.selectNode(out);var s=getSelection();s.removeAllRanges();s.addRange(r);
      try{document.execCommand('copy');status.textContent='copied';}catch(e){status.textContent='select + copy manually';}
    });
  });
})();
</script></body></html>`
}

// RunDiagnostic looks up a named diagnostic and returns its REDACTED markdown, or
// ("", false) if no such name. Pure dispatch — unit-tested directly.
func RunDiagnostic(cat []Diagnostic, name, arg string) (string, bool) {
	for _, d := range cat {
		if d.Name == name {
			return redactSecrets(d.Run(arg)), true
		}
	}
	return "", false
}

// secretLine matches "<secret-ish key> [:=] <value...>" so an accidental config
// echo can't leak a credential. The optional [\w-]* prefix catches prefixed env
// names like DB_PASSWORD / MY_API_KEY (underscore is a word char, so a plain \b
// would miss them); a required [:=] separator plus a trailing \b avoids mangling
// prose like "secretive" or a bare "sha256: …" hash line. The value is redacted
// to end-of-line so a token after "Authorization:" goes too.
var secretLine = regexp.MustCompile(`(?i)([\w-]*(?:password|passwd|secret|token|api[-_ ]?key|access[-_ ]?key|private[-_ ]?key|authorization|bearer))\b\s*[:=]\s*\S.*`)

// bearerToken catches the space-separated form ("Bearer <token>") that secretLine
// misses because it has no [:=] separator.
var bearerToken = regexp.MustCompile(`(?i)\bbearer\s+\S+`)

// redactSecrets scrubs obvious credential-bearing substrings from diagnostic
// output (defense-in-depth; the systems diagnostics are secret-free by
// construction, but future ones may not be). Line-oriented — a secret split
// across lines is not caught, which is acceptable for this safety net.
func redactSecrets(s string) string {
	s = secretLine.ReplaceAllString(s, "$1=[REDACTED]")
	s = bearerToken.ReplaceAllString(s, "bearer [REDACTED]")
	s = urlCredentials.ReplaceAllString(s, "$1[REDACTED]@")
	s = driverDSN.ReplaceAllString(s, "[REDACTED]@$1(")
	s = emailAddress.ReplaceAllString(s, "[EMAIL]")
	return s
}

// urlCredentials catches a password inside a connection string or URL
// ("redis://user:pass@host"), which has no key name
// for secretLine to find. The scheme stays so the reader still sees the kind.
var urlCredentials = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://)[^\s/@:]*:[^\s/@]*@`)

// driverDSN is the MySQL driver's own form, "user:pass@tcp(host)/db",
// which has no scheme for urlCredentials to anchor on.
var driverDSN = regexp.MustCompile(`[^\s/@:]*:\S*@(tcp|unix)\(`)

// emailAddress is removed from anything an operator pastes outside the site:
// a report for support or an AI must not carry who uses this server.
var emailAddress = regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}`)

// RedactSecrets is the same safety net for text built outside the catalog,
// such as the admin debug report.
func RedactSecrets(s string) string { return redactSecrets(s) }

// RunNamed runs the named catalog diagnostics in order and joins their
// redacted results. An unknown name is skipped rather than failing the rest.
func RunNamed(names ...string) string {
	cat := diagnosticCatalog()
	var b strings.Builder
	for _, n := range names {
		if out, ok := RunDiagnostic(cat, n, ""); ok {
			b.WriteString(strings.TrimRight(out, "\n"))
			b.WriteString("\n\n")
		}
	}
	return b.String()
}

// --- shared renderers (also used by the full bundle) -----------------------

// renderSystemsSection renders the served-reality table for each loaded system.
func renderSystemsSection(b *strings.Builder, systems []SystemHealth) {
	b.WriteString("## Loaded systems — what the server is ACTUALLY serving\n\n")
	if len(systems) == 0 {
		b.WriteString("_No systems loaded._\n\n")
		return
	}
	for _, s := range systems {
		fmt.Fprintf(b, "### `%s` — %s\n", s.ID, s.Name)
		fmt.Fprintf(b, "- loaded_version: **%s**  ·  source: %s\n", s.Version, s.Source)
		fmt.Fprintf(b, "- served dir: `%s`\n", s.Dir)
		if len(s.Files) > 0 {
			b.WriteString("- files (size · sha256[:16] · mtime):\n")
			for _, f := range s.Files {
				if f.Exists {
					fmt.Fprintf(b, "  - `%s` — %d · `%s` · %s\n", f.Path, f.Size, f.SHA256, f.ModTime)
				} else {
					fmt.Fprintf(b, "  - `%s` — **MISSING**\n", f.Path)
				}
			}
		}
		b.WriteString("\n")
	}
}

// renderProbesSection renders the run-and-paste-back probe library.
func renderProbesSection(b *strings.Builder, probes []Probe) {
	b.WriteString("## Probes — run each and paste the output back to the assistant\n\n")
	b.WriteString("Placeholders to substitute locally: `<chronicle>` / `<db>` container names, `<org>` the GitHub org in the image name, `<media>` in-container media path (see served dir above), `<campaignId>` the campaign UUID, `<password>` the database root password — substitute it as you run the command and do NOT paste it back with the output.\n\n")
	b.WriteString("**Read each `Why:` before running the command.** Some probes are marked TRAP: they return an answer that is correct about what it measured and misleading about what you wanted to know, and the note says what to run instead. Others are marked superseded, meaning a `host.*` diagnostic now answers them without a shell — they are kept here, annotated, rather than removed, because an operator who remembers the command will run it either way.\n\n")
	for _, p := range probes {
		fmt.Fprintf(b, "### [%s] %s\n", p.Where, p.Title)
		fmt.Fprintf(b, "_Why:_ %s\n\n", p.Why)
		b.WriteString("```\n")
		b.WriteString(p.Command)
		b.WriteString("\n```\n")
		b.WriteString("PASTE OUTPUT BELOW:\n\n\n")
	}
}

// loadedUnderPath returns the loaded system whose served dir is at or under
// installPath (authoritative match — sidesteps slug-vs-manifest-id differences),
// or nil if none. The package DB's InstallPath always points at the NEWEST
// install; if no live system sits under it, the loader never picked it up.
func loadedUnderPath(loaded []SystemHealth, installPath string) *SystemHealth {
	if installPath == "" {
		return nil
	}
	for i := range loaded {
		d := loaded[i].Dir
		if d == installPath || strings.HasPrefix(d, installPath+string(os.PathSeparator)) {
			return &loaded[i]
		}
	}
	return nil
}

// renderInstalledVsLoaded compares each installed system package (DB) to the live
// loader — the smoking gun for stale-serve bugs.
func renderInstalledVsLoaded() string {
	var b strings.Builder
	b.WriteString("## packages.installed-vs-loaded\n\n")
	if installedPackagesFn == nil {
		b.WriteString("_Provider not wired (packages plugin not injected at startup)._\n")
		return b.String()
	}
	installed := installedPackagesFn()
	if len(installed) == 0 {
		b.WriteString("_No system packages installed via the package manager._\n")
		return b.String()
	}
	loaded := LoadedHealth()
	for _, p := range installed {
		m := loadedUnderPath(loaded, p.InstallPath)
		if m == nil {
			fmt.Fprintf(&b, "- `%s` installed **%s** — ⚠️ **NOT loaded**: no live system under `%s` (the registry never picked up this install; a restart or reinstall is needed).\n", p.Slug, p.Version, p.InstallPath)
			continue
		}
		flag := "OK"
		if m.Version != p.Version {
			flag = "⚠️ **MISMATCH**"
		}
		fmt.Fprintf(&b, "- `%s` installed **%s** · loaded **%s** (serves `%s`) — %s\n", p.Slug, p.Version, m.Version, m.Dir, flag)
	}
	return b.String()
}

// renderOnDiskVersions lists every version folder on disk per package, tagging the
// DB-installed one and the one the loader serves — so a shadowing leftover shows.
func renderOnDiskVersions() string {
	var b strings.Builder
	b.WriteString("## packages.on-disk-versions\n\n")
	if installedPackagesFn == nil {
		b.WriteString("_Provider not wired._\n")
		return b.String()
	}
	loaded := LoadedHealth()
	for _, p := range installedPackagesFn() {
		fmt.Fprintf(&b, "### `%s` — DB-installed %s\n", p.Slug, p.Version)
		slugDir := filepath.Dir(p.InstallPath) // …/packages/systems/<slug>
		entries, err := os.ReadDir(slugDir)
		if err != nil {
			fmt.Fprintf(&b, "- _cannot read `%s`: %v_\n", slugDir, err)
			continue
		}
		servedDir := ""
		if m := loadedUnderPath(loaded, p.InstallPath); m != nil {
			servedDir = m.Dir
		} else if m := loadedUnderPathAny(loaded, slugDir); m != nil {
			servedDir = m.Dir // loader serves SOME version under this slug, just not the installed one
		}
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			ver := e.Name()
			full := filepath.Join(slugDir, ver)
			tags := ""
			if ver == p.Version {
				tags += " `[installed-db]`"
			}
			if servedDir != "" && (servedDir == full || strings.HasPrefix(servedDir, full+string(os.PathSeparator))) {
				tags += " `[LOADED]`"
			}
			fmt.Fprintf(&b, "- `%s`%s\n", ver, tags)
		}
	}
	return b.String()
}

// staleVersion is one on-disk version folder the cleanup preview flags as
// safe to reclaim (not the newest, DB-installed, or currently-loaded version).
type staleVersion struct {
	Slug    string
	Version string
	Path    string
	Size    int64
}

// computeStaleVersions walks each installed package's slug dir and returns the
// version folders that are safe to reclaim: everything EXCEPT the top keepNewest
// versions (which always includes the newest), the DB-installed version, and any
// currently-loaded dir. It reads the filesystem but is deterministic for a given
// on-disk + loaded state, so it is unit-testable with temp dirs. keepNewest < 1
// is treated as 1. The loadedDirs set is the authoritative "do not delete — a
// running server is serving this" guard, protecting even an old version the
// loader is (perhaps wrongly) still serving.
func computeStaleVersions(installed []InstalledPackage, loadedDirs map[string]bool, keepNewest int) []staleVersion {
	if keepNewest < 1 {
		keepNewest = 1
	}
	var out []staleVersion
	for _, p := range installed {
		if p.InstallPath == "" {
			continue
		}
		slugDir := filepath.Dir(p.InstallPath) // …/packages/systems/<slug>
		entries, err := os.ReadDir(slugDir)
		if err != nil {
			continue
		}
		var vers []string
		for _, e := range entries {
			if e.IsDir() {
				vers = append(vers, e.Name())
			}
		}
		if len(vers) <= keepNewest {
			continue // nothing beyond the versions we always keep
		}
		// Sort newest-first via the loader's own semver comparator.
		sort.Slice(vers, func(i, j int) bool { return versionLess(vers[j], vers[i]) })

		protected := make(map[string]bool, keepNewest+1)
		for i := 0; i < keepNewest && i < len(vers); i++ {
			protected[vers[i]] = true // top keepNewest (includes the newest)
		}
		protected[p.Version] = true // the DB-installed version

		for _, v := range vers {
			full := filepath.Join(slugDir, v)
			if protected[v] || loadedDirs[full] {
				continue
			}
			out = append(out, staleVersion{Slug: p.Slug, Version: v, Path: full, Size: dirSizeBytes(full)})
		}
	}
	return out
}

// renderPrunePreview is the read-only markdown for the packages.prune-preview
// diagnostic: what stale-version cleanup WOULD reclaim, grouped by package with
// sizes and a total. Nothing is deleted.
func renderPrunePreview() string {
	var b strings.Builder
	b.WriteString("## packages.prune-preview\n\n")
	b.WriteString("_Dry-run — nothing is deleted. Lists old version folders safe to reclaim (everything except the newest, the DB-installed, and any currently-loaded version)._\n\n")
	if installedPackagesFn == nil {
		b.WriteString("_Provider not wired._\n")
		return b.String()
	}
	loadedDirs := map[string]bool{}
	for _, sh := range LoadedHealth() {
		if sh.Dir != "" {
			loadedDirs[sh.Dir] = true
		}
	}
	stale := computeStaleVersions(installedPackagesFn(), loadedDirs, 1)
	if len(stale) == 0 {
		b.WriteString("_No stale version folders — only protected versions on disk._\n")
		return b.String()
	}

	bySlug := map[string][]staleVersion{}
	var order []string
	for _, s := range stale {
		if _, ok := bySlug[s.Slug]; !ok {
			order = append(order, s.Slug)
		}
		bySlug[s.Slug] = append(bySlug[s.Slug], s)
	}
	var grand int64
	for _, slug := range order {
		fmt.Fprintf(&b, "### `%s`\n", slug)
		var sub int64
		for _, s := range bySlug[slug] {
			fmt.Fprintf(&b, "- `%s` (%s)\n", s.Version, humanBytes(s.Size))
			sub += s.Size
		}
		fmt.Fprintf(&b, "- **%d folder(s), %s**\n\n", len(bySlug[slug]), humanBytes(sub))
		grand += sub
	}
	fmt.Fprintf(&b, "**Total reclaimable: %s across %d folder(s)** (keep-newest=1; loaded / DB-installed / newest always kept)\n", humanBytes(grand), len(stale))
	return b.String()
}

// dirSizeBytes returns the total size of the regular files under path. Best
// effort — unreadable entries are skipped rather than failing the whole walk.
func dirSizeBytes(path string) int64 {
	var total int64
	_ = filepath.Walk(path, func(_ string, info os.FileInfo, err error) error {
		if err == nil && info != nil && !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total
}

// humanBytes formats a byte count as a short human-readable string (B/KB/MB…).
func humanBytes(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for x := n / unit; x >= unit; x /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

// loadedUnderPathAny returns any loaded system served from under slugDir (any
// version), used to surface the case where the loader serves an OLD version.
func loadedUnderPathAny(loaded []SystemHealth, slugDir string) *SystemHealth {
	for i := range loaded {
		if strings.HasPrefix(loaded[i].Dir, slugDir+string(os.PathSeparator)) {
			return &loaded[i]
		}
	}
	return nil
}

// renderLoadEvents renders the loader event log, newest first, capped.
func renderLoadEvents(events []LoadEvent) string {
	var b strings.Builder
	b.WriteString("## systems.load-events\n\n")
	if len(events) == 0 {
		b.WriteString("_No load events recorded._\n")
		return b.String()
	}
	const cap = 60
	start := 0
	if len(events) > cap {
		start = len(events) - cap
	}
	for i := len(events) - 1; i >= start; i-- {
		e := events[i]
		ts := e.Timestamp.UTC().Format(time.RFC3339)
		fmt.Fprintf(&b, "- `%s` **%s** `%s` (%s)", ts, e.Kind, e.SystemID, e.Source)
		if e.Error != "" {
			b.WriteString(" — " + e.Error)
		}
		if e.Dir != "" {
			fmt.Fprintf(&b, "  ·  `%s`", e.Dir)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// ProbeWhere names where a probe command is run.
type ProbeWhere string

const (
	ProbeDocker  ProbeWhere = "docker"          // host shell, against the running containers
	ProbeConsole ProbeWhere = "browser-console" // DevTools console on the relevant page
	ProbeSQL     ProbeWhere = "sql"             // a DB query (run via the DB container)
	ProbeURL     ProbeWhere = "url"             // open an admin URL and copy the response
)

// Probe is one run-and-paste-back diagnostic command. Adding one is appending to
// defaultProbes (the modular property).
type Probe struct {
	ID      string
	Title   string
	Where   ProbeWhere
	Command string // may carry <placeholder> tokens the operator fills locally
	Why     string
}

// defaultProbes is the curated probe library (state the server can't self-report).
//
// Two kinds of entry live here:
//
//   - Probes for state genuinely outside the process — the browser's view, the
//     database, the Docker daemon.
//   - TRAP annotations: natural-looking shell commands whose answer is correct
//     about what it measured but misleading about what the reader wanted to
//     know (e.g. `docker inspect` labels describing a different image than
//     the running container, or a filesystem grep that can't find an asset
//     compiled into the binary). Kept and annotated, not removed, because the
//     operator will type them anyway.
//
// A probe that a host.* diagnostic now answers better is likewise kept, with
// its Why saying which one to prefer.
func defaultProbes() []Probe {
	return []Probe{
		{
			ID:    "image-digest",
			Title: "TRAP — which image the container RUNS vs which image the tag points at NOW",
			Where: ProbeDocker,
			Command: `docker inspect --format 'container_image={{.Image}}{{"\n"}}config_image={{.Config.Image}}' <chronicle>
docker image inspect --format 'tag_image={{.Id}}{{"\n"}}label_revision={{index .Config.Labels "org.opencontainers.image.revision"}}{{"\n"}}label_created={{index .Config.Labels "org.opencontainers.image.created"}}' ghcr.io/<org>/chronicle:latest`,
			Why: "READ THIS BEFORE THE OUTPUT. **Docker image labels are NOT a reliable build identity on this project** — on 2026-08-11 they read revision=33f4cb07 / created=2026-02-19 and were used to declare the running binary six months stale. It had been built minutes earlier. The labels were accurate about a February image that still held the tag in the deploy host's local image store; `docker inspect <tag>` always answers for whichever image holds the tag NOW, never for the image a running container was created from. **If container_image and tag_image differ, the labels are describing something else entirely.** For the actual identity of the running binary use the `host.build` diagnostic, which reads it from inside the process. (Chronicle's Dockerfile now sets an org.opencontainers.image.* floor from build args that DEFAULT TO EMPTY, and CI overwrites them with real values — so an EMPTY label_revision means nobody passed one, typically a local build, and is not evidence of anything about the code.)",
		},
		{
			ID:      "container-restart-time",
			Title:   "Was the container ever recreated for this deploy?",
			Where:   ProbeDocker,
			Command: `docker inspect --format 'created={{.Created}}{{"\n"}}started={{.State.StartedAt}}{{"\n"}}restarts={{.RestartCount}}' <chronicle>`,
			Why:     "The commonest cause of 'I deployed and saw no change'. If StartedAt predates your deploy, nothing was replaced — no new image matters until something recreates the container. By default `docker compose up -d` neither rebuilds nor re-pulls when an image with that tag already exists locally: it just starts what is already on the host. Chronicle's compose file now sets `pull_policy: always` on the `chronicle` service so `up -d` does fetch the published image, and it no longer declares `build:` alongside `image:` — that combination gave one tag two producers and is what made a correct deploy look like a failed one on 2026-08-11. **Verify your own compose file matches**: a lingering `build:` block means you are still on the old shape and the default behaviour above applies. Run `docker compose pull` explicitly regardless — its output is the part that tells you whether anything new arrived. Build from source only via `docker compose -f docker-compose.yml -f docker-compose.build.yml up -d --build`, which tags the result `chronicle:local`. Cross-check against the uptime `host.build` reports from inside the process.",
		},
		{
			ID:      "binary-in-container",
			Title:   "Executable mtime + container clock, from outside the process",
			Where:   ProbeDocker,
			Command: `docker exec <chronicle> sh -lc 'ls -la /usr/local/bin/chronicle; date -u'`,
			Why:     "An independent cross-check of the executable mtime `host.build` reports — the two should agree exactly, and a disagreement means the file was replaced under the running process. `date -u` is there because every age and uptime in every diagnostic is computed against the container clock: if it is skewed, they are all wrong together, and this is the cheapest way to rule that out.",
		},
		{
			ID:      "plugin-asset-grep",
			Title:   "TRAP — grepping the container filesystem for a plugin's asset",
			Where:   ProbeDocker,
			Command: `docker exec <chronicle> sh -lc 'ls /app/static/js/widgets | head -20; echo "--- now the trap ---"; grep -rl calendar_widget /app/static 2>/dev/null || echo "NOT FOUND in /app/static (expected — see below)"'`,
			Why:     "**An empty result here is the EXPECTED result and is not evidence of missing code.** Chronicle serves its front-end from two places: `/app/static` on disk, and each plugin's `//go:embed`-ed filesystem INSIDE the binary. Plugin widgets (the calendar widget among them) exist only in the second, so no `ls`, `grep` or `find` over the container filesystem can ever see them. On 2026-08-11 exactly this empty grep was read as a missing feature. Use `host.embedded` / `host.widgets` to look inside the binary, and `host.deploy-check <marker>` to search BOTH places at once and get them reported separately.",
		},
		{
			ID:      "served-widget-version",
			Title:   "Version of the widget the BROWSER actually loaded",
			Where:   ProbeConsole,
			Command: `[...document.scripts].map(s=>s.src).filter(s=>/widgets\/.+\.js/.test(s))`,
			Why:     "The ?v= on each widget URL is the token the server emitted for the page this tab is showing. Still worth running: `host.widgets` reports what the SERVER will emit, and this reports what the browser was actually given — a difference between the two means this tab is holding an old page, not that the server is stale.",
		},
		{
			ID:      "page-asset-tokens",
			Title:   "Every versioned asset URL on the current page",
			Where:   ProbeConsole,
			Command: `[...document.querySelectorAll('script[src],link[rel=stylesheet]')].map(e=>e.src||e.href).filter(u=>u.includes('/static/')).sort()`,
			Why:     "The browser-side counterpart to `host.assets` / `host.widgets`. Compare token by token: a token here that the server does not report means a cached page; a URL with no ?v= at all means the app could not resolve that file when it rendered the link, which `host.assets` flags as BUILD-TOKEN FALLBACK.",
		},
		{
			ID:      "served-widget-content",
			Title:   "Fetch a served widget and check for an expected marker",
			Where:   ProbeConsole,
			Command: `fetch(document.querySelector('script[src*="character-sheet"]').src).then(r=>r.text()).then(t=>console.log('bytes',t.length,'hasPlayEntrance',t.includes('playEntrance')))`,
			Why:     "Confirms whether the bytes the browser receives are the new build (marker present) or a stale/cached copy. This is the only probe here that tests the delivery path end to end — `host.asset-contains` and `host.embedded-contains` answer the same question about the server's copy, so run this one when the two disagree.",
		},
		{
			ID:      "package-version-dirs",
			Title:   "On-disk installed version folders for a system",
			Where:   ProbeDocker,
			Command: `docker exec <chronicle> ls -la <media>/packages/systems/`,
			Why:     "Shows every installed version folder. Multiple folders → a stale one may shadow the newest. **Mostly superseded**: `packages.on-disk-versions` reports the same folders AND tags which one the DB installed and which one the loader is actually serving, which is the part this raw listing cannot tell you. Run this only when you suspect the server's own view is wrong.",
		},
		{
			ID:      "package-file-marker",
			Title:   "Which installed copy has the new code",
			Where:   ProbeDocker,
			Command: `docker exec <chronicle> sh -lc 'grep -rl playEntrance <media>/packages/systems/ 2>/dev/null'`,
			Why:     "Pinpoints which on-disk version folder actually contains the new build, vs the served dir in system.versions. This works because system PACKAGES are unpacked on disk — do not generalise it: the same grep against a plugin's assets always comes back empty (see the `plugin-asset-grep` trap above). `system.file-contains` answers this for the file the loader is serving, without a shell.",
		},
		{
			ID:      "chronicle-logs",
			Title:   "Recent Chronicle logs (install / rescan / panic lines)",
			Where:   ProbeDocker,
			Command: `docker logs --tail 200 <chronicle>`,
			Why:     "Shows package install, 'replacing system with preferred copy', 'ignoring duplicate system', and boot rescan lines — what the loader did with the new version. **Partly superseded**: `host.errors` / `host.errors-summary` now report 5xx responses and recovered panics without shell access. The log is still the only source for panic STACK TRACES, for loader lines, and for anything that happened before the last restart — the error ring is in memory and empties when the process does.",
		},
		{
			ID:      "plugin-schema-versions",
			Title:   "Applied plugin migrations, from the database itself",
			Where:   ProbeSQL,
			Command: `docker exec <db> mariadb -u root -p<password> chronicle -e "SELECT plugin_slug, MAX(version) AS applied, COUNT(*) AS rows_, MAX(applied_at) AS last_applied FROM plugin_schema_versions GROUP BY plugin_slug ORDER BY plugin_slug;"`,
			Why:     "The ground truth behind `host.plugins`'s applied-version column, which reads an in-memory registry populated once at boot. If they disagree, something changed the database after this process started. Note the slug spellings here are the migration runner's (e.g. `foundry_vtt`), not the metadata registry's (`foundry-vtt`).",
		},
		{
			ID:      "packages-db-state",
			Title:   "Package manager's DB view of installed system versions",
			Where:   ProbeSQL,
			Command: `docker exec <db> mariadb -u root -p<password> chronicle -e "SELECT slug, installed_version, pinned_version, install_path, last_installed_at FROM packages WHERE type='system' ORDER BY slug;"`,
			Why:     "The DB's record of what's installed/pinned, to compare against the loader (cross-check with packages.installed-vs-loaded).",
		},
		{
			ID:      "entity-type-tree",
			Title:   "Entity types + entity counts for a campaign",
			Where:   ProbeSQL,
			Command: `docker exec <db> mariadb -u root -p<password> chronicle -e "SELECT id, name, slug, preset_category, parent_type_id, (SELECT COUNT(*) FROM entities WHERE entity_type_id=et.id) AS n FROM entity_types et WHERE campaign_id='<campaignId>' ORDER BY parent_type_id, name;"`,
			Why:     "Surfaces duplicate preset categories (e.g. two 'character' types) and how many entities each holds — guides a merge/reconcile.",
		},
		{
			ID:      "sync-mapping-orphans",
			Title:   "Sync mappings pointing at missing entities",
			Where:   ProbeSQL,
			Command: `docker exec <db> mariadb -u root -p<password> chronicle -e "SELECT sm.id, sm.external_id, sm.chronicle_id FROM sync_mappings sm LEFT JOIN entities e ON e.id=sm.chronicle_id WHERE sm.campaign_id='<campaignId>' AND e.id IS NULL;"`,
			Why:     "Broken sync links that will fail on the next sync — orphaned after an entity was deleted.",
		},
	}
}
