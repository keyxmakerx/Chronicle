// Resource checks: free disk where Chronicle writes, its container's memory,
// the database's size, Redis, and the per-feature schemas. All are warnings
// at most: a full disk or a tight memory limit must never stop a boot, it
// must be visible on the Health tab before it stops uploads or a backup.
//
// Chronicle sees only its own container. MariaDB and Redis run in their
// own containers, so their memory and the database volume's free space are
// not visible here; the database size is, through information_schema.
package database

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// DiskPath is one folder whose disk the health checks watch.
type DiskPath struct {
	Label string // plain words, e.g. "uploads and game systems"
	Path  string
	// Backups marks the folder backups are written to: its row also says
	// whether the next backup is likely to fit.
	Backups bool
	// Uploads marks the folder uploads go to, which refuse to write below
	// the media plugin's 100 MB reserve.
	Uploads bool
}

// Disk thresholds. Uploads already refuse to write below 100 MB free (the
// media plugin's reserve); the warning has to come well before that.
const (
	diskWarnFreeBytes   = 1 << 30 // 1 GiB
	diskWarnFreePercent = 10
	memWarnPercent      = 90
	// cgroupNoLimit: cgroup v1 reports "no limit" as a huge page-aligned
	// number rather than "max".
	cgroupNoLimit = uint64(1) << 60
)

// diskStat is what the disk check needs from statfs and stat.
type diskStat struct {
	Free, Total uint64
	Dev         uint64
}

// statDisk reads the filesystem holding path. A variable so tests can stand
// in a filesystem of any size.
var statDisk = func(path string) (diskStat, error) {
	var fs syscall.Statfs_t
	if err := syscall.Statfs(path, &fs); err != nil {
		return diskStat{}, err
	}
	var st syscall.Stat_t
	if err := syscall.Stat(path, &st); err != nil {
		return diskStat{}, err
	}
	return diskStat{
		Free:  uint64(fs.Bavail) * uint64(fs.Bsize),
		Total: uint64(fs.Blocks) * uint64(fs.Bsize),
		Dev:   uint64(st.Dev), //nolint:unconvert // Dev is int32 on some platforms
	}, nil
}

// checkResources runs the resource checks in a fixed order.
func checkResources(db *sql.DB, cfg HealthCheckConfig, result *HealthCheckResult) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	dbBytes, dbOK := checkDBSize(ctx, db, result)
	backupNeed := uint64(0)
	if dbOK {
		if media, ok := mediaBytes(ctx, db); ok {
			backupNeed = dbBytes + media
		}
	}
	checkDisks(cfg.DiskPaths, backupNeed, result)
	checkMemory(cfg.CgroupRoot, cfg.MeminfoPath, result)
	checkRedis(ctx, cfg.RedisPing, result)
}

// --- Disk ---

// diskGroup is the folders that share one filesystem.
type diskGroup struct {
	labels   []string
	stat     diskStat
	backups  bool
	uploads  bool
	unusable []string // "<label> can't be written to"
}

// checkDisks reports one row per filesystem among the configured folders.
func checkDisks(paths []DiskPath, backupNeed uint64, result *HealthCheckResult) {
	var groups []*diskGroup
	byDev := map[uint64]*diskGroup{}
	for _, p := range paths {
		if p.Path == "" {
			continue
		}
		dir := existingAncestor(p.Path)
		st, err := statDisk(dir)
		if err != nil {
			addWarn(result, "disk_space", fmt.Sprintf("can't read free space for %s (%s): %v", p.Label, p.Path, err))
			continue
		}
		g, ok := byDev[st.Dev]
		if !ok {
			g = &diskGroup{stat: st}
			byDev[st.Dev] = g
			groups = append(groups, g)
		}
		g.labels = append(g.labels, p.Label)
		g.backups = g.backups || p.Backups
		g.uploads = g.uploads || p.Uploads
		if err := probeWritable(dir); err != nil {
			g.unusable = append(g.unusable, fmt.Sprintf("%s (%s) can't be written to: %v", p.Label, dir, err))
		}
	}
	for _, g := range groups {
		status, msg := diskVerdict(g, backupNeed)
		add(result, status, "disk_space", msg)
	}
}

// diskVerdict is the row for one filesystem. Pure, so the thresholds are
// tested without a real disk.
func diskVerdict(g *diskGroup, backupNeed uint64) (string, string) {
	what := strings.Join(g.labels, " and ")
	free, total := g.stat.Free, g.stat.Total
	pct := 0
	if total > 0 {
		pct = int(free * 100 / total)
	}
	line := fmt.Sprintf("%s: %s free of %s (%d%%)", what, humanBytes(free), humanBytes(total), pct)

	var problems []string
	problems = append(problems, g.unusable...)
	if free < diskWarnFreeBytes || pct < diskWarnFreePercent {
		problems = append(problems, lowSpaceAdvice(g))
	}
	if g.backups && backupNeed > 0 && free < backupNeed {
		problems = append(problems, fmt.Sprintf("the database plus uploads come to about %s before compression, so the next backup may not fit", humanBytes(backupNeed)))
	}
	if len(problems) > 0 {
		return "warn", line + " — " + strings.Join(problems, "; ")
	}
	return "pass", line
}

// lowSpaceAdvice says what a nearly full disk breaks and what frees space,
// naming only what lives on that disk.
func lowSpaceAdvice(g *diskGroup) string {
	msg := "the disk is nearly full"
	if g.uploads {
		msg += "; uploads stop below 100 MB free"
	}
	if g.backups {
		return msg + " — keep fewer days of backups (Site admin > Backups & restore) or give the volume more space"
	}
	return msg + " — give the volume more space"
}

// existingAncestor is path, or its nearest parent that exists: a folder
// that hasn't been made yet still lives on the parent's disk.
func existingAncestor(path string) string {
	p := filepath.Clean(path)
	for {
		if _, err := os.Stat(p); err == nil {
			return p
		}
		parent := filepath.Dir(p)
		if parent == p {
			return p
		}
		p = parent
	}
}

// probeWritable creates and removes a small file in dir. A read-only
// volume or a bind mount owned by another user is the common Docker
// mistake, and it only shows up at the first upload or backup otherwise.
func probeWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".chronicle-health-*")
	if err != nil {
		return unwrapPathErr(err)
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}

// unwrapPathErr drops the temp file's random name from the error.
func unwrapPathErr(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// --- Database size ---

// checkDBSize reports the database's size and its three largest tables.
// information_schema sizes are InnoDB estimates; close enough to see growth.
func checkDBSize(ctx context.Context, db *sql.DB, result *HealthCheckResult) (uint64, bool) {
	rows, err := db.QueryContext(ctx, `
		SELECT TABLE_NAME, COALESCE(DATA_LENGTH, 0) + COALESCE(INDEX_LENGTH, 0)
		FROM information_schema.TABLES
		WHERE TABLE_SCHEMA = DATABASE()`)
	if err != nil {
		addWarn(result, "db_size", "can't read the database size: "+err.Error())
		return 0, false
	}
	defer rows.Close()
	var tables []tableSize
	for rows.Next() {
		var t tableSize
		if err := rows.Scan(&t.Name, &t.Bytes); err != nil {
			addWarn(result, "db_size", "can't read the database size: "+err.Error())
			return 0, false
		}
		tables = append(tables, t)
	}
	if err := rows.Err(); err != nil {
		addWarn(result, "db_size", "can't read the database size: "+err.Error())
		return 0, false
	}
	total, msg := dbSizeLine(tables)
	addPass(result, "db_size", msg)
	return total, true
}

type tableSize struct {
	Name  string
	Bytes uint64
}

// dbSizeLine totals the tables and names the three biggest.
func dbSizeLine(tables []tableSize) (uint64, string) {
	var total uint64
	for _, t := range tables {
		total += t.Bytes
	}
	sort.SliceStable(tables, func(i, j int) bool { return tables[i].Bytes > tables[j].Bytes })
	var top []string
	for i := 0; i < len(tables) && i < 3; i++ {
		top = append(top, fmt.Sprintf("%s %s", tables[i].Name, humanBytes(tables[i].Bytes)))
	}
	msg := fmt.Sprintf("%s across %d tables", humanBytes(total), len(tables))
	if len(top) > 0 {
		msg += "; largest: " + strings.Join(top, ", ")
	}
	return total, msg
}

// mediaBytes is the recorded size of every upload, for the backup estimate.
func mediaBytes(ctx context.Context, db *sql.DB) (uint64, bool) {
	var n sql.NullInt64
	if err := db.QueryRowContext(ctx, "SELECT SUM(file_size) FROM media_files").Scan(&n); err != nil {
		return 0, false
	}
	if !n.Valid || n.Int64 < 0 {
		return 0, true
	}
	return uint64(n.Int64), true
}

// --- Memory ---

// memReading is what the memory check found. Limit 0 means the container
// has no memory limit; HostTotal 0 means /proc/meminfo was unreadable.
type memReading struct {
	Used, Limit          uint64
	HostTotal, HostAvail uint64
	CgroupOK             bool
}

// checkMemory reads the container's cgroup, falling back to the host.
func checkMemory(cgroupRoot, meminfoPath string, result *HealthCheckResult) {
	if cgroupRoot == "" {
		cgroupRoot = "/sys/fs/cgroup"
	}
	if meminfoPath == "" {
		meminfoPath = "/proc/meminfo"
	}
	var r memReading
	r.Used, r.Limit, r.CgroupOK = readCgroupMemory(cgroupRoot)
	r.HostTotal, r.HostAvail = readMeminfo(meminfoPath)
	status, msg := memVerdict(r)
	if msg == "" {
		return // Not Linux, or nothing readable: say nothing rather than guess.
	}
	add(result, status, "memory", msg)
}

// memVerdict is the memory row. Pure, so the thresholds are tested without
// a real cgroup.
func memVerdict(r memReading) (string, string) {
	const others = " (MariaDB and Redis run in their own containers and aren't counted)"
	if r.CgroupOK && r.Limit > 0 {
		pct := int(r.Used * 100 / r.Limit)
		line := fmt.Sprintf("Chronicle is using %s of its %s memory limit (%d%%)", humanBytes(r.Used), humanBytes(r.Limit), pct)
		if pct >= memWarnPercent {
			return "warn", line + " — Docker stops the container when it reaches the limit; set a higher limit (mem_limit on the chronicle service in docker-compose.yml, or your host's container settings) or restart Chronicle and watch whether it climbs again" + others
		}
		return "pass", line + others
	}
	if r.HostTotal == 0 {
		return "", ""
	}
	pct := int(r.HostAvail * 100 / r.HostTotal)
	line := fmt.Sprintf("no memory limit on Chronicle's container; the server has %s of %s free (%d%%)", humanBytes(r.HostAvail), humanBytes(r.HostTotal), pct)
	if r.CgroupOK {
		line = fmt.Sprintf("Chronicle is using %s; ", humanBytes(r.Used)) + line
	}
	if 100-pct >= memWarnPercent {
		return "warn", line + " — the server is nearly out of memory, and Linux will stop a process (often the database) to free some"
	}
	return "pass", line
}

// readCgroupMemory reads usage and limit from cgroup v2, then v1. Usage
// leaves out inactive file cache, as `docker stats` does, because the
// kernel drops that cache before it hits the limit.
func readCgroupMemory(root string) (used, limit uint64, ok bool) {
	if cur, err := readUint(filepath.Join(root, "memory.current")); err == nil {
		used = cur - min(cur, statField(filepath.Join(root, "memory.stat"), "inactive_file"))
		if raw, err := os.ReadFile(filepath.Join(root, "memory.max")); err == nil {
			if v, err := strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64); err == nil && v < cgroupNoLimit {
				limit = v
			}
		}
		return used, limit, true
	}
	v1 := filepath.Join(root, "memory")
	if cur, err := readUint(filepath.Join(v1, "memory.usage_in_bytes")); err == nil {
		used = cur - min(cur, statField(filepath.Join(v1, "memory.stat"), "total_inactive_file"))
		if v, err := readUint(filepath.Join(v1, "memory.limit_in_bytes")); err == nil && v < cgroupNoLimit {
			limit = v
		}
		return used, limit, true
	}
	return 0, 0, false
}

// readMeminfo returns MemTotal and MemAvailable in bytes, or zeros.
func readMeminfo(path string) (total, avail uint64) {
	f, err := os.Open(path)
	if err != nil {
		return 0, 0
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		kb, err := strconv.ParseUint(fields[1], 10, 64)
		if err != nil {
			continue
		}
		switch fields[0] {
		case "MemTotal:":
			total = kb * 1024
		case "MemAvailable:":
			avail = kb * 1024
		}
	}
	if avail > total {
		return 0, 0
	}
	return total, avail
}

func readUint(path string) (uint64, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(strings.TrimSpace(string(raw)), 10, 64)
}

// statField reads one "key value" line from a cgroup memory.stat; 0 if absent.
func statField(path, key string) uint64 {
	raw, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		f := strings.Fields(line)
		if len(f) == 2 && f[0] == key {
			v, _ := strconv.ParseUint(f[1], 10, 64)
			return v
		}
	}
	return 0
}

// --- Redis and feature schemas ---

// checkRedis pings Redis, where every sign-in session lives.
func checkRedis(ctx context.Context, ping func(context.Context) error, result *HealthCheckResult) {
	if ping == nil {
		return
	}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := ping(pctx); err != nil {
		addWarn(result, "redis", "Redis did not answer — nobody can sign in or stay signed in until it does; check the chronicle-redis container: "+err.Error())
		return
	}
	addPass(result, "redis", fmt.Sprintf("answered in %dms", time.Since(start).Milliseconds()))
}

// checkPluginSchemas names any feature whose database setup failed at
// startup. Each such feature is switched off while the rest of Chronicle
// runs, so the other checks can all pass while it is gone.
func checkPluginSchemas(cfg HealthCheckConfig, result *HealthCheckResult) {
	if cfg.PluginHealth == nil {
		return
	}
	status, msg := pluginSchemaVerdict(cfg.PluginHealth.All())
	add(result, status, "plugin_schemas", msg)
}

// pluginSchemaVerdict is the plugin_schemas row. Pure, for the tests.
func pluginSchemaVerdict(all map[string]PluginHealth) (string, string) {
	var bad []string
	for slug, h := range all {
		if !h.Healthy {
			bad = append(bad, slug)
		}
	}
	sort.Strings(bad)
	if len(bad) == 0 {
		return "pass", fmt.Sprintf("all %d features with their own tables set up", len(all))
	}
	return "warn", fmt.Sprintf("%d feature(s) switched off because their database setup failed: %s — the Migrations tab shows each error; restarting Chronicle retries them",
		len(bad), strings.Join(bad, ", "))
}

// --- Helpers ---

func add(r *HealthCheckResult, status, name, msg string) {
	switch status {
	case "warn":
		addWarn(r, name, msg)
	case "fail":
		addFail(r, name, msg)
	default:
		addPass(r, name, msg)
	}
}

// humanBytes is a size in binary units, e.g. "1.5 GB".
func humanBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit && exp < 4; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTP"[exp])
}
