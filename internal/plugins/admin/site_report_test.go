package admin

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"github.com/keyxmakerx/chronicle/internal/database"
	"github.com/keyxmakerx/chronicle/internal/systems"
)

func reportFixture(size ReportSize) siteReportInput {
	now := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	return siteReportInput{
		Size: size,
		Now:  now,
		Versions: siteVersions{
			Server: ServerIdentity{
				Version: "1.4.0", Revision: "abc123def456", RevisionTime: "2026-12-01T10:00:00Z",
				TreeState: "clean", GoVersion: "go1.27.1", Platform: "linux/amd64", Mode: "production",
				Started: now.Add(-50 * time.Hour),
			},
			Packages: []InstalledPackage{
				{Kind: PackageKindSystem, Name: "Draw Steel", Slug: "drawsteel", Version: "2.1.0"},
				{Kind: PackageKindModule, Name: "Chronicle Sync", Slug: "chronicle-sync", Version: "3.2.0", Pinned: "3.2.0"},
			},
			Connected: []ConnectedModule{{Version: "3.1.0", Connections: 2, LastSeen: now.Add(-time.Hour)}},
		},
		Health: &database.HealthCheckResult{
			Passed: 1, Warns: 1,
			Checks: []database.CheckOutcome{
				{Name: "db_connectivity", Status: "pass", Message: "ping 1ms"},
				{Name: "security_db_tls", Status: "warn", Message: "database connection is unencrypted"},
			},
		},
		Parts: []PluginMigrationStatus{
			{Slug: "part_a", Healthy: true, CurrentVersion: 4, LatestVersion: 4},
			{Slug: "part_b", Healthy: false, Error: "table missing"},
		},
		Core:  &CoreMigrationStatus{Version: 210, Highest: 210},
		Extra: "## host.build\n\nrevision abc\n",
	}
}

// The short report names every version and every problem, and leaves out
// passing checks and the catalog detail so it fits in a chat message.
func TestRenderSiteReportShort(t *testing.T) {
	out := renderSiteReport(reportFixture(ReportShort))
	for _, want := range []string{
		"# Chronicle debug report (short)",
		"- Version: 1.4.0",
		"- Build: abc123def456, committed 1 Dec 2026 10:00 UTC",
		"- Running for: 2d 2h",
		"- Database schema: 210 of 210",
		"- Game system: Draw Steel (drawsteel) 2.1.0",
		"- Foundry module: Chronicle Sync (chronicle-sync) 3.2.0, held at 3.2.0",
		"Chronicle Sync 3.1.0 on 2 keys",
		"- 1 passed, 1 warning, 0 failed",
		"- warn security_db_tls · database connection is unencrypted",
		"- part_b: not working: table missing",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("short report missing %q\n%s", want, out)
		}
	}
	for _, not := range []string{"db_connectivity", "## Detail", "part_a schema"} {
		if strings.Contains(out, not) {
			t.Errorf("short report should not carry %q", not)
		}
	}
}

// The long report adds passing checks, every part's schema and the detail.
func TestRenderSiteReportLong(t *testing.T) {
	out := renderSiteReport(reportFixture(ReportLong))
	for _, want := range []string{"(long)", "- pass db_connectivity · ping 1ms", "- part_a schema 4 of 4", "## Detail", "## host.build"} {
		if !strings.Contains(out, want) {
			t.Errorf("long report missing %q", want)
		}
	}
}

// Unknowns are said, never left blank or guessed.
func TestRenderSiteReportUnknowns(t *testing.T) {
	in := reportFixture(ReportShort)
	in.Versions = siteVersions{Server: ServerIdentity{Version: "unknown", Mode: "unknown", Started: in.Now}, NoInventory: true}
	in.Health, in.Core, in.Parts, in.PartsErr = nil, nil, nil, "the database explorer is not running"
	out := renderSiteReport(in)
	for _, want := range []string{"- Version: unknown", "- Build: not recorded in this build", "package manager is not running", "- Not available on this server.", "- Could not read: the database explorer is not running"} {
		if !strings.Contains(out, want) {
			t.Errorf("report missing %q\n%s", want, out)
		}
	}
}

// The report is redacted as a whole: a password, a key, a URL's credentials
// or an email address that reaches any section never leaves the server.
func TestSiteReportRedactsSecrets(t *testing.T) {
	in := reportFixture(ReportLong)
	in.Versions.Packages[0].Problem = "fetch https://bot:ghp_abcdef@github.com/x failed for owner@example.com"
	in.Extra = "DB_PASSWORD=hunter2\nAuthorization: Bearer abc.def\nredis://:s3cret@chronicle-redis:6379\n"
	out := systems.RedactSecrets(renderSiteReport(in))
	for _, leak := range []string{"hunter2", "ghp_abcdef", "owner@example.com", "abc.def", "s3cret"} {
		if strings.Contains(out, leak) {
			t.Errorf("report leaks %q\n%s", leak, out)
		}
	}
	in.Health.Checks = append(in.Health.Checks, database.CheckOutcome{Name: "security_db_password", Status: "warn", Message: "no database password set in production"})
	in.Extra += "chronicle:pw@tcp(chronicle-db:3306)/chronicle\n"
	out = systems.RedactSecrets(renderSiteReport(in))
	if !strings.Contains(out, "security_db_password · no database password set") {
		t.Errorf("the password check's advice was redacted away\n%s", out)
	}
	if strings.Contains(out, ":pw@") {
		t.Error("a driver DSN password leaked")
	}
	if !strings.Contains(out, "abc123def456") {
		t.Error("redaction must keep the build revision")
	}
}

// The versions section lists packages and connected modules and says when
// the lists are unavailable instead of drawing an empty list.
func TestSiteVersionsSectionRenders(t *testing.T) {
	var buf bytes.Buffer
	if err := siteVersionsSection(reportFixture(ReportShort).Versions).Render(context.Background(), &buf); err != nil {
		t.Fatal(err)
	}
	html := buf.String()
	for _, want := range []string{"This server", "1.4.0", "Draw Steel", "Game system", "Held at 3.2.0", "Chronicle Sync in Foundry", "3.1.0", "2 world keys"} {
		if !strings.Contains(html, want) {
			t.Errorf("section missing %q", want)
		}
	}
	buf.Reset()
	_ = siteVersionsSection(siteVersions{NoInventory: true}).Render(context.Background(), &buf)
	if !strings.Contains(buf.String(), "package manager is not running") {
		t.Error("missing the no-inventory sentence")
	}
}
