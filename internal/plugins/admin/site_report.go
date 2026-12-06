package admin

import (
	"context"
	"fmt"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/keyxmakerx/chronicle/internal/hostinfo"
)

// This file is the "which versions is this server running?" half of Health &
// diagnostics: the facts shown at the top of Parts of Chronicle and the short
// and long debug reports on the AI helper. Every fact is read from the running
// process or the database, never from an image label, and an unknown stays
// "unknown" instead of a plausible guess.

// InstalledPackage is one package the package manager installed: a game
// system or the Foundry sync module.
type InstalledPackage struct {
	Kind    string // PackageKindSystem or PackageKindModule
	Name    string
	Slug    string
	Version string // "" when not installed yet
	Pinned  string // the version it is held at, "" when it follows updates
	Problem string // the last install or load failure, "" when healthy
}

// Package kinds, named here so admin never spells the package manager's own
// type strings.
const (
	PackageKindSystem = "system"
	PackageKindModule = "vtt-module"
)

// ConnectedModule is one Chronicle Sync module version that Foundry worlds
// reported when they last called in, grouped across their API keys.
type ConnectedModule struct {
	Version     string
	Connections int
	LastSeen    time.Time
}

// InstalledInventory lists what the package manager installed and which
// module versions connected Foundry worlds report. Wired from internal/app
// so admin imports neither packages nor syncapi.
type InstalledInventory interface {
	InstalledPackages(ctx context.Context) ([]InstalledPackage, error)
	ConnectedModules(ctx context.Context) ([]ConnectedModule, error)
}

// SetInstalledInventory wires the inventory; nil leaves the lists out.
func (h *Handler) SetInstalledInventory(inv InstalledInventory) { h.inventory = inv }

// SetRuntimeMode records whether the server runs as production or
// development, which decides whether the security checks speak.
func (h *Handler) SetRuntimeMode(env string) { h.runtimeMode = env }

// ServerIdentity is which Chronicle build this process is.
type ServerIdentity struct {
	Version      string // release number, "main @ <rev>", or "unknown"
	Revision     string // short git revision, "" when the build was not stamped
	RevisionTime string // commit time of that revision, "" when unknown
	TreeState    string // "clean", "had local changes" or "" when unrecorded
	GoVersion    string
	Platform     string
	Mode         string
	Started      time.Time
}

// readServerIdentity gathers the running build's identity.
func readServerIdentity(mode string) ServerIdentity {
	b := hostinfo.ReadBuild()
	id := ServerIdentity{
		Version:   hostinfo.Version(),
		GoVersion: runtime.Version(),
		Platform:  runtime.GOOS + "/" + runtime.GOARCH,
		Mode:      mode,
		Started:   hostinfo.ProcessStart(),
	}
	if b.Stamped {
		id.Revision = b.ShortRevision()
		id.RevisionTime = b.RevisionTime
		if b.ModifiedKnown {
			id.TreeState = "clean"
			if b.Modified {
				id.TreeState = "had local changes"
			}
		}
	}
	if id.Mode == "" {
		id.Mode = "unknown"
	}
	return id
}

// siteVersions is what the top of Parts of Chronicle shows.
type siteVersions struct {
	Server    ServerIdentity
	Packages  []InstalledPackage
	Connected []ConnectedModule
	// InventoryErr is set when the lists could not be read; the page says so
	// rather than showing an empty list that reads as "nothing installed".
	InventoryErr string
	// NoInventory is true when the package manager is not wired at all.
	NoInventory bool
}

// loadSiteVersions reads the server identity and the installed lists.
func (h *Handler) loadSiteVersions(ctx context.Context) siteVersions {
	v := siteVersions{Server: readServerIdentity(h.runtimeMode)}
	if h.inventory == nil {
		v.NoInventory = true
		return v
	}
	var errs []string
	pkgs, err := h.inventory.InstalledPackages(ctx)
	if err != nil {
		errs = append(errs, "packages: "+err.Error())
	}
	conns, err := h.inventory.ConnectedModules(ctx)
	if err != nil {
		errs = append(errs, "connected modules: "+err.Error())
	}
	sortPackages(pkgs)
	sort.SliceStable(conns, func(i, j int) bool { return conns[i].LastSeen.After(conns[j].LastSeen) })
	v.Packages, v.Connected = pkgs, conns
	v.InventoryErr = strings.Join(errs, "; ")
	return v
}

// sortPackages puts game systems first, then Foundry modules, each by name.
func sortPackages(p []InstalledPackage) {
	sort.SliceStable(p, func(i, j int) bool {
		if p[i].Kind != p[j].Kind {
			return p[i].Kind == PackageKindSystem
		}
		return strings.ToLower(p[i].Name) < strings.ToLower(p[j].Name)
	})
}

// packageKindLabel names a package kind in words.
func packageKindLabel(kind string) string {
	switch kind {
	case PackageKindSystem:
		return "Game system"
	case PackageKindModule:
		return "Foundry module"
	}
	return kind
}

// versionOrDash shows an empty version as not installed.
func versionOrDash(v string) string {
	if v == "" {
		return "not installed"
	}
	return v
}

// buildLine is the one line describing where the build came from.
func (s ServerIdentity) buildLine() string {
	if s.Revision == "" {
		return "not recorded in this build"
	}
	out := s.Revision
	if s.RevisionTime != "" {
		if t, err := time.Parse(time.RFC3339, s.RevisionTime); err == nil {
			out += ", committed " + t.UTC().Format("2 Jan 2006 15:04 UTC")
		}
	}
	if s.TreeState == "had local changes" {
		out += ", built with local changes"
	}
	return out
}

// reportUptime prints a duration as days, hours and minutes.
func reportUptime(d time.Duration) string {
	d = d.Round(time.Minute)
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh", days, hours)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	}
	return fmt.Sprintf("%dm", mins)
}

// ReportSize is how much the debug report carries.
type ReportSize string

const (
	// ReportShort fits in a chat message: versions, check results, problems.
	ReportShort ReportSize = "short"
	// ReportLong adds every check's detail and the catalog's build, runtime,
	// error, plugin and loader diagnostics.
	ReportLong ReportSize = "long"
)

// siteReportInput is everything the report prints, gathered first so the
// rendering is a pure function and testable.
type siteReportInput struct {
	Size     ReportSize
	Now      time.Time
	Versions siteVersions
	Health   *HealthResult
	Parts    []PluginMigrationStatus
	PartsErr string
	Core     *CoreMigrationStatus
	// Extra is the catalog diagnostics appended to the long report.
	Extra string
}

// renderSiteReport writes the report as plain Markdown. Redaction is applied
// by the caller over the whole text.
func renderSiteReport(in siteReportInput) string {
	var b strings.Builder
	title := "short"
	if in.Size == ReportLong {
		title = "long"
	}
	fmt.Fprintf(&b, "# Chronicle debug report (%s)\n\n", title)
	fmt.Fprintf(&b, "Made %s. Passwords, keys, tokens and email addresses are removed.\n\n", in.Now.UTC().Format("2 Jan 2006 15:04 UTC"))

	s := in.Versions.Server
	b.WriteString("## Chronicle\n\n")
	fmt.Fprintf(&b, "- Version: %s\n", s.Version)
	fmt.Fprintf(&b, "- Build: %s\n", s.buildLine())
	fmt.Fprintf(&b, "- Mode: %s\n", s.Mode)
	fmt.Fprintf(&b, "- Running for: %s\n", reportUptime(in.Now.Sub(s.Started)))
	fmt.Fprintf(&b, "- Go %s on %s\n", strings.TrimPrefix(s.GoVersion, "go"), s.Platform)
	if in.Core != nil {
		fmt.Fprintf(&b, "- Database schema: %d of %d", in.Core.Version, in.Core.Highest)
		switch {
		case in.Core.Dirty:
			b.WriteString(" (an update stopped partway)")
		case in.Core.Ahead:
			b.WriteString(" (database is newer than this build)")
		case in.Core.Pending > 0:
			fmt.Fprintf(&b, " (%d waiting)", in.Core.Pending)
		}
		b.WriteString("\n")
	}
	b.WriteString("\n")

	b.WriteString("## Packages and modules\n\n")
	v := in.Versions
	switch {
	case v.NoInventory:
		b.WriteString("- The package manager is not running on this server.\n")
	default:
		if len(v.Packages) == 0 {
			b.WriteString("- No packages installed.\n")
		}
		for _, p := range v.Packages {
			fmt.Fprintf(&b, "- %s: %s (%s) %s", packageKindLabel(p.Kind), p.Name, p.Slug, versionOrDash(p.Version))
			if p.Pinned != "" {
				fmt.Fprintf(&b, ", held at %s", p.Pinned)
			}
			if p.Problem != "" {
				fmt.Fprintf(&b, ", problem: %s", oneLine(p.Problem))
			}
			b.WriteString("\n")
		}
		if len(v.Connected) == 0 {
			b.WriteString("- No Foundry world has reported its Chronicle Sync version.\n")
		}
		for _, c := range v.Connected {
			fmt.Fprintf(&b, "- Connected Foundry worlds: Chronicle Sync %s on %d %s, last seen %s\n",
				c.Version, c.Connections, plural(c.Connections, "key", "keys"), c.LastSeen.UTC().Format("2 Jan 2006 15:04 UTC"))
		}
		if v.InventoryErr != "" {
			fmt.Fprintf(&b, "- Could not read everything: %s\n", oneLine(v.InventoryErr))
		}
	}
	b.WriteString("\n")

	b.WriteString("## Database checks\n\n")
	if in.Health == nil {
		b.WriteString("- Not available on this server.\n")
	} else {
		fmt.Fprintf(&b, "- %d passed, %d %s, %d failed\n", in.Health.Passed, in.Health.Warns, plural(in.Health.Warns, "warning", "warnings"), in.Health.Errors)
		for _, c := range in.Health.Checks {
			if c.Status == "pass" && in.Size != ReportLong {
				continue
			}
			// " · " rather than ": " so a check named for a password is not
			// read as a secret by the redaction and its advice blanked.
			fmt.Fprintf(&b, "- %s %s · %s\n", c.Status, c.Name, oneLine(c.Message))
		}
	}
	b.WriteString("\n")

	b.WriteString("## Parts of Chronicle\n\n")
	var bad []PluginMigrationStatus
	for _, p := range in.Parts {
		if !p.Healthy || p.Pending > 0 {
			bad = append(bad, p)
		}
	}
	switch {
	case in.PartsErr != "":
		fmt.Fprintf(&b, "- Could not read: %s\n", oneLine(in.PartsErr))
	case len(bad) == 0:
		fmt.Fprintf(&b, "- All %d parts are healthy and up to date.\n", len(in.Parts))
	default:
		for _, p := range bad {
			if !p.Healthy {
				fmt.Fprintf(&b, "- %s: not working: %s\n", p.Slug, oneLine(p.Error))
			} else {
				fmt.Fprintf(&b, "- %s: %d database %s waiting\n", p.Slug, p.Pending, plural(p.Pending, "update", "updates"))
			}
		}
	}
	if in.Size == ReportLong {
		for _, p := range in.Parts {
			fmt.Fprintf(&b, "- %s schema %d of %d\n", p.Slug, p.CurrentVersion, p.LatestVersion)
		}
	}
	b.WriteString("\n")

	if in.Size == ReportLong && in.Extra != "" {
		b.WriteString("## Detail\n\n")
		b.WriteString(in.Extra)
	}
	return strings.TrimRight(b.String(), "\n") + "\n"
}

// oneLine keeps a message on its row of the report.
func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
