package database

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const gib = uint64(1) << 30

func TestDiskVerdict(t *testing.T) {
	tests := []struct {
		name       string
		g          diskGroup
		backupNeed uint64
		status     string
		contains   []string
		absent     []string
	}{
		{
			name:     "plenty free",
			g:        diskGroup{labels: []string{"uploads and game systems", "backups"}, stat: diskStat{Free: 40 * gib, Total: 100 * gib}},
			status:   "pass",
			contains: []string{"uploads and game systems and backups", "40.0 GB free of 100.0 GB (40%)"},
		},
		{
			name:     "under 1 GB free on a small disk",
			g:        diskGroup{labels: []string{"backups"}, backups: true, stat: diskStat{Free: gib / 2, Total: 4 * gib}},
			status:   "warn",
			contains: []string{"nearly full", "keep fewer days of backups"},
			absent:   []string{"uploads stop"},
		},
		{
			name:     "under 10 percent on a big disk",
			g:        diskGroup{labels: []string{"uploads"}, uploads: true, stat: diskStat{Free: 50 * gib, Total: 1000 * gib}},
			status:   "warn",
			contains: []string{"(5%)", "nearly full", "uploads stop below 100 MB", "give the volume more space"},
			absent:   []string{"backups"},
		},
		{
			name:       "next backup will not fit",
			g:          diskGroup{labels: []string{"backups"}, backups: true, stat: diskStat{Free: 5 * gib, Total: 20 * gib}},
			backupNeed: 6 * gib,
			status:     "warn",
			contains:   []string{"about 6.0 GB", "may not fit"},
			absent:     []string{"nearly full"},
		},
		{
			name:       "backup estimate ignored on a disk without backups",
			g:          diskGroup{labels: []string{"uploads"}, stat: diskStat{Free: 5 * gib, Total: 20 * gib}},
			backupNeed: 6 * gib,
			status:     "pass",
		},
		{
			name:     "not writable",
			g:        diskGroup{labels: []string{"backups"}, stat: diskStat{Free: 50 * gib, Total: 100 * gib}, unusable: []string{"backups (/x) can't be written to: permission denied"}},
			status:   "warn",
			contains: []string{"can't be written to"},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := tt.g
			status, msg := diskVerdict(&g, tt.backupNeed)
			if status != tt.status {
				t.Fatalf("status = %q, want %q (%s)", status, tt.status, msg)
			}
			for _, c := range tt.contains {
				if !strings.Contains(msg, c) {
					t.Errorf("message %q lacks %q", msg, c)
				}
			}
			for _, c := range tt.absent {
				if strings.Contains(msg, c) {
					t.Errorf("message %q should not contain %q", msg, c)
				}
			}
		})
	}
}

func TestCheckDisksGroupsFoldersOnOneDisk(t *testing.T) {
	media, backups := t.TempDir(), t.TempDir()
	orig := statDisk
	t.Cleanup(func() { statDisk = orig })
	statDisk = func(string) (diskStat, error) {
		return diskStat{Free: 50 * gib, Total: 100 * gib, Dev: 7}, nil
	}

	r := &HealthCheckResult{}
	checkDisks([]DiskPath{
		{Label: "uploads and game systems", Path: media},
		{Label: "backups", Path: backups, Backups: true},
		{Label: "unset", Path: ""},
	}, 0, r)

	if len(r.Checks) != 1 {
		t.Fatalf("want one row for one disk, got %+v", r.Checks)
	}
	if c := r.Checks[0]; c.Status != "pass" || !strings.Contains(c.Message, "uploads and game systems and backups") {
		t.Errorf("row = %+v", c)
	}
}

func TestCheckDisksMissingFolderUsesParent(t *testing.T) {
	root := t.TempDir()
	var asked string
	orig := statDisk
	t.Cleanup(func() { statDisk = orig })
	statDisk = func(p string) (diskStat, error) {
		asked = p
		return diskStat{Free: 50 * gib, Total: 100 * gib}, nil
	}

	r := &HealthCheckResult{}
	checkDisks([]DiskPath{{Label: "backups", Path: filepath.Join(root, "not", "made", "yet")}}, 0, r)
	if asked != root {
		t.Errorf("statfs on %q, want the existing parent %q", asked, root)
	}
	if r.Warns != 0 {
		t.Errorf("a folder not made yet on a writable disk should pass: %+v", r.Checks)
	}
	if entries, _ := os.ReadDir(root); len(entries) != 0 {
		t.Errorf("writability probe left files behind: %v", entries)
	}
}

func TestCheckDisksStatError(t *testing.T) {
	orig := statDisk
	t.Cleanup(func() { statDisk = orig })
	statDisk = func(string) (diskStat, error) { return diskStat{}, errors.New("boom") }

	r := &HealthCheckResult{}
	checkDisks([]DiskPath{{Label: "backups", Path: t.TempDir()}}, 0, r)
	if r.Warns != 1 || !strings.Contains(r.Checks[0].Message, "can't read free space for backups") {
		t.Errorf("got %+v", r.Checks)
	}
}

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, body := range files {
		p := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestReadCgroupMemory(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string
		used, limit uint64
		ok          bool
	}{
		{
			name: "v2 with limit, cache left out",
			files: map[string]string{
				"memory.current": "600000000\n",
				"memory.max":     "1073741824\n",
				"memory.stat":    "anon 400000000\ninactive_file 100000000\n",
			},
			used: 500000000, limit: 1073741824, ok: true,
		},
		{
			name:  "v2 without limit",
			files: map[string]string{"memory.current": "1000\n", "memory.max": "max\n"},
			used:  1000, ok: true,
		},
		{
			name: "v1 with no limit reads as none",
			files: map[string]string{
				"memory/memory.usage_in_bytes": "2000\n",
				"memory/memory.limit_in_bytes": "9223372036854771712\n",
				"memory/memory.stat":           "total_inactive_file 500\n",
			},
			used: 1500, ok: true,
		},
		{
			name: "cache larger than usage never goes negative",
			files: map[string]string{
				"memory.current": "100\n",
				"memory.stat":    "inactive_file 900\n",
			},
			used: 0, ok: true,
		},
		{name: "nothing readable", files: map[string]string{}, ok: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tt.files)
			used, limit, ok := readCgroupMemory(dir)
			if used != tt.used || limit != tt.limit || ok != tt.ok {
				t.Errorf("got (%d, %d, %v), want (%d, %d, %v)", used, limit, ok, tt.used, tt.limit, tt.ok)
			}
		})
	}
}

func TestReadMeminfo(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{"meminfo": "MemTotal:        2048000 kB\nMemFree:  100 kB\nMemAvailable:     512000 kB\n"})
	total, avail := readMeminfo(filepath.Join(dir, "meminfo"))
	if total != 2048000*1024 || avail != 512000*1024 {
		t.Errorf("got %d/%d", total, avail)
	}
	if total, avail := readMeminfo(filepath.Join(dir, "missing")); total != 0 || avail != 0 {
		t.Errorf("missing file should read as zero, got %d/%d", total, avail)
	}
}

func TestMemVerdict(t *testing.T) {
	tests := []struct {
		name     string
		r        memReading
		status   string
		contains string
	}{
		{"under limit", memReading{CgroupOK: true, Used: 400 << 20, Limit: 1 << 30}, "pass", "of its 1.0 GB memory limit (39%)"},
		{"near limit", memReading{CgroupOK: true, Used: 950 << 20, Limit: 1 << 30}, "warn", "Docker stops the container"},
		{"no limit, host fine", memReading{CgroupOK: true, Used: 300 << 20, HostTotal: 8 * gib, HostAvail: 4 * gib}, "pass", "no memory limit"},
		{"no limit, host nearly out", memReading{HostTotal: 8 * gib, HostAvail: gib / 2}, "warn", "nearly out of memory"},
		{"nothing readable", memReading{}, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			status, msg := memVerdict(tt.r)
			if status != tt.status || !strings.Contains(msg, tt.contains) {
				t.Errorf("got (%q, %q), want status %q containing %q", status, msg, tt.status, tt.contains)
			}
		})
	}
}

func TestCheckMemorySilentWhenUnreadable(t *testing.T) {
	dir := t.TempDir()
	r := &HealthCheckResult{}
	checkMemory(dir, filepath.Join(dir, "none"), r)
	if len(r.Checks) != 0 {
		t.Errorf("unreadable memory should add no row, got %+v", r.Checks)
	}
}

func TestDBSizeLine(t *testing.T) {
	total, msg := dbSizeLine([]tableSize{
		{"users", 1 << 20}, {"entities", 300 << 20}, {"sheet_history", 120 << 20}, {"tags", 10 << 10},
	})
	if total != (1<<20)+(300<<20)+(120<<20)+(10<<10) {
		t.Errorf("total = %d", total)
	}
	want := "across 4 tables; largest: entities 300.0 MB, sheet_history 120.0 MB, users 1.0 MB"
	if !strings.Contains(msg, want) {
		t.Errorf("message %q lacks %q", msg, want)
	}
}

func TestPluginSchemaVerdict(t *testing.T) {
	status, msg := pluginSchemaVerdict(map[string]PluginHealth{"decks": {Healthy: true}, "shops": {Healthy: true}})
	if status != "pass" || !strings.Contains(msg, "all 2 features") {
		t.Errorf("healthy: (%q, %q)", status, msg)
	}
	status, msg = pluginSchemaVerdict(map[string]PluginHealth{
		"shops": {Healthy: false}, "decks": {Healthy: false}, "maps": {Healthy: true},
	})
	if status != "warn" || !strings.Contains(msg, "2 feature(s) switched off") || !strings.Contains(msg, "decks, shops") {
		t.Errorf("degraded: (%q, %q)", status, msg)
	}
}

func TestCheckRedis(t *testing.T) {
	r := &HealthCheckResult{}
	checkRedis(context.Background(), nil, r)
	if len(r.Checks) != 0 {
		t.Fatalf("nil ping should skip, got %+v", r.Checks)
	}
	checkRedis(context.Background(), func(context.Context) error { return nil }, r)
	checkRedis(context.Background(), func(context.Context) error { return errors.New("refused") }, r)
	if r.Passed != 1 || r.Warns != 1 || !strings.Contains(r.Checks[1].Message, "nobody can sign in") {
		t.Errorf("got %+v", r.Checks)
	}
}

func TestHumanBytes(t *testing.T) {
	for n, want := range map[uint64]string{0: "0 B", 1023: "1023 B", 1024: "1.0 KB", 1536 << 20: "1.5 GB"} {
		if got := humanBytes(n); got != want {
			t.Errorf("humanBytes(%d) = %q, want %q", n, got, want)
		}
	}
}
