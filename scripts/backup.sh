#!/bin/sh
# scripts/backup.sh -- One-shot complete backup of a Chronicle deployment.
#
# Snapshots the MariaDB schema+data (mysqldump|gzip), the media directory
# (tar|gzip), the media signing secret with the installed extensions (one
# small tar|gzip), and optionally Redis (best-effort, sessions only). Each
# artifact gets a sibling chronicle_manifest_<TS>.txt with SHA-256 sums plus
# the migration/build version, so restore.sh can validate a consistent set.
#
# Distinct from the in-process PreMigrationBackup (internal/database/
# pre_migration_backup.go), which fires automatically on a boot with a
# pending migration and can abort boot via BACKUP_REQUIRED=1. This script is
# the operator-driven full snapshot for cron/pre-upgrade use; both write into
# $BACKUP_DIR but this script never touches chronicle_pre_migrate_* files.
#
# Usage: docker compose exec -T chronicle /app/scripts/backup.sh
#   [--check] [--out DIR] [--no-media] [--no-redis] [--retention N]
# Env: BACKUP_DIR, BACKUP_RETENTION_DAYS, DB_HOST, DB_USER, DB_PASSWORD,
#   DB_NAME, MEDIA_PATH, MEDIA_SIGNING_SECRET_FILE, EXTENSIONS_PATH, REDIS_URL
#   (see Env section below for defaults).
#
# Exit codes: 0 success / 1 operator error / 2 precondition / 3 tool failure.
# Output: line-oriented KEY=value to stdout; final line is BACKUP=ok or
# BACKUP=failed reason=<short>.

set -eu

# ---- Args ----
CHECK_ONLY=0
OUT_OVERRIDE=""
SKIP_MEDIA=0
SKIP_REDIS=0
RETENTION_OVERRIDE=""

while [ "$#" -gt 0 ]; do
    case "$1" in
        --check) CHECK_ONLY=1 ;;
        --out) OUT_OVERRIDE="${2:-}"; shift ;;
        --no-media) SKIP_MEDIA=1 ;;
        --no-redis) SKIP_REDIS=1 ;;
        --retention) RETENTION_OVERRIDE="${2:-}"; shift ;;
        -h|--help)
            sed -n '1,/^set -eu/p' "$0" | sed 's/^# \{0,1\}//'
            exit 0 ;;
        *)
            printf 'BACKUP=failed reason=unknown_arg arg=%s\n' "$1" >&2
            exit 1 ;;
    esac
    shift
done

# ---- Env ----
BACKUP_DIR="${OUT_OVERRIDE:-${BACKUP_DIR:-/app/data/backups}}"
BACKUP_RETENTION_DAYS="${RETENTION_OVERRIDE:-${BACKUP_RETENTION_DAYS:-7}}"
DB_HOST_RAW="${DB_HOST:-localhost:3306}"
DB_USER="${DB_USER:-}"
DB_PASSWORD="${DB_PASSWORD:-}"
DB_NAME="${DB_NAME:-chronicle}"
MEDIA_PATH="${MEDIA_PATH:-/app/data/media}"
SECRET_FILE="${MEDIA_SIGNING_SECRET_FILE:-$(dirname "$MEDIA_PATH")/.signing-secret}"
EXTENSIONS_PATH="${EXTENSIONS_PATH:-/app/data/extensions}"
REDIS_URL="${REDIS_URL:-redis://localhost:6379}"

# Split DB_HOST into host + port (default 3306).
case "$DB_HOST_RAW" in
    *:*) DB_HOST="${DB_HOST_RAW%:*}"; DB_PORT="${DB_HOST_RAW##*:}" ;;
    *)   DB_HOST="$DB_HOST_RAW"; DB_PORT="3306" ;;
esac

# ---- Pre-flight ----
fail_pre() {
    printf 'BACKUP=failed reason=%s detail=%s\n' "$1" "$2" >&2
    exit 2
}
fail_op() {
    printf 'BACKUP=failed reason=%s detail=%s\n' "$1" "$2" >&2
    exit 1
}
fail_tool() {
    printf 'BACKUP=failed reason=%s detail=%s\n' "$1" "$2" >&2
    exit 3
}

[ -n "$DB_USER" ] || fail_op env_missing "DB_USER not set"
[ -n "$DB_PASSWORD" ] || fail_op env_missing "DB_PASSWORD not set"

command -v mysqldump >/dev/null 2>&1 || \
    fail_tool tool_missing "mysqldump not on PATH (install mariadb-client)"
command -v gzip >/dev/null 2>&1 || \
    fail_tool tool_missing "gzip not on PATH"
command -v tar >/dev/null 2>&1 || \
    fail_tool tool_missing "tar not on PATH"
command -v sha256sum >/dev/null 2>&1 || \
    fail_tool tool_missing "sha256sum not on PATH (install coreutils)"

# Probe DB connectivity (a cheap query that doesn't dump). Stdout is
# discarded but stderr flows up to the parent so an operator who hits
# this can see the actual mysql error (auth, TLS, host unreachable)
# in the admin UI's "Show stderr" panel rather than only the generic
# "cannot connect to ..." line below.
if ! MYSQL_PWD="$DB_PASSWORD" mysql \
        -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" \
        -e "SELECT 1" "$DB_NAME" >/dev/null; then
    fail_pre db_unreachable "cannot connect to $DB_HOST:$DB_PORT/$DB_NAME as $DB_USER"
fi

# Ensure backup dir exists and is writable.
if ! mkdir -p "$BACKUP_DIR" 2>/dev/null; then
    fail_pre backup_dir_unwritable "cannot create $BACKUP_DIR"
fi
if [ ! -w "$BACKUP_DIR" ]; then
    fail_pre backup_dir_unwritable "$BACKUP_DIR not writable"
fi

if [ "$CHECK_ONLY" = "1" ]; then
    printf 'BACKUP=check_ok backup_dir=%s db=%s:%s/%s\n' \
        "$BACKUP_DIR" "$DB_HOST" "$DB_PORT" "$DB_NAME"
    exit 0
fi

# ---- Snapshot ----
TS="$(date -u +'%Y%m%dT%H%M%SZ')"
DB_OUT="$BACKUP_DIR/chronicle_db_${TS}.sql.gz"
DB_TMP="$DB_OUT.partial"
MEDIA_OUT="$BACKUP_DIR/chronicle_media_${TS}.tar.gz"
MEDIA_TMP="$MEDIA_OUT.partial"
EXTRAS_OUT="$BACKUP_DIR/chronicle_extras_${TS}.tar.gz"
EXTRAS_TMP="$EXTRAS_OUT.partial"
EXTRAS_STAGE="$BACKUP_DIR/.chronicle_extras_${TS}"
REDIS_OUT="$BACKUP_DIR/chronicle_redis_${TS}.rdb"
REDIS_TMP="$REDIS_OUT.partial"
MANIFEST="$BACKUP_DIR/chronicle_manifest_${TS}.txt"
MIGRATION_VER=""
ARTIFACTS=""

cleanup_partials() {
    rm -f "$DB_TMP" "$MEDIA_TMP" "$EXTRAS_TMP" "$REDIS_TMP" "$MANIFEST.partial" 2>/dev/null || true
    rm -rf "$EXTRAS_STAGE" 2>/dev/null || true
}
trap cleanup_partials EXIT

# 1) DB dump.
# Two-step (dump → gzip) so we can read mysqldump's exit status
# without relying on PIPESTATUS (not POSIX). Trade some IO for
# correctness; gzip -9 is fast on a uncompressed dump.
DB_SQL_TMP="$BACKUP_DIR/chronicle_db_${TS}.sql.partial"
# Stderr intentionally NOT redirected to /dev/null: the admin UI captures
# the script's stderr and surfaces it in the "Show stderr" disclosure.
# Without the actual mysqldump error (privilege denied, server has gone
# away, version mismatch, etc.), an operator has no way to diagnose the
# generic "exited non-zero" message below.
# Only flags MariaDB's dump client knows: the image ships mariadb-client,
# which rejects MySQL-only options such as --set-gtid-purged outright.
if ! MYSQL_PWD="$DB_PASSWORD" mysqldump \
        -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" \
        --single-transaction --routines --triggers \
        "$DB_NAME" > "$DB_SQL_TMP"; then
    rm -f "$DB_SQL_TMP"
    fail_tool mysqldump_failed "mysqldump exited non-zero (see stderr above for the real reason)"
fi
if ! gzip -9 -c "$DB_SQL_TMP" > "$DB_TMP"; then
    rm -f "$DB_SQL_TMP" "$DB_TMP"
    fail_tool gzip_failed "gzip of db dump exited non-zero"
fi
rm -f "$DB_SQL_TMP"
mv "$DB_TMP" "$DB_OUT"
DB_SHA="$(sha256sum "$DB_OUT" | awk '{print $1}')"
DB_SIZE="$(wc -c < "$DB_OUT")"
ARTIFACTS="$ARTIFACTS db=$DB_OUT"
printf 'artifact=db file=%s size=%s sha256=%s\n' "$DB_OUT" "$DB_SIZE" "$DB_SHA"

# 1b) Capture migration version from the dump for the manifest.
MIGRATION_VER="$(MYSQL_PWD="$DB_PASSWORD" mysql \
    -h "$DB_HOST" -P "$DB_PORT" -u "$DB_USER" -N -B \
    -e "SELECT CONCAT(version, '/', dirty) FROM schema_migrations LIMIT 1" \
    "$DB_NAME" 2>/dev/null || echo "unknown")"

# 2) Media tarball.
MEDIA_SHA=""
MEDIA_SIZE=""
if [ "$SKIP_MEDIA" = "0" ] && [ -d "$MEDIA_PATH" ]; then
    MEDIA_PARENT="$(dirname "$MEDIA_PATH")"
    MEDIA_BASE="$(basename "$MEDIA_PATH")"
    # Stderr passes through so disk-full / permission errors are visible
    # in the admin UI rather than being lost.
    if ! tar -czf "$MEDIA_TMP" -C "$MEDIA_PARENT" "$MEDIA_BASE"; then
        rm -f "$MEDIA_TMP"
        fail_tool tar_failed "tar of $MEDIA_PATH exited non-zero (see stderr above)"
    fi
    mv "$MEDIA_TMP" "$MEDIA_OUT"
    MEDIA_SHA="$(sha256sum "$MEDIA_OUT" | awk '{print $1}')"
    MEDIA_SIZE="$(wc -c < "$MEDIA_OUT")"
    ARTIFACTS="$ARTIFACTS media=$MEDIA_OUT"
    printf 'artifact=media file=%s size=%s sha256=%s\n' \
        "$MEDIA_OUT" "$MEDIA_SIZE" "$MEDIA_SHA"
else
    printf 'artifact=media skipped reason=%s\n' \
        "$([ "$SKIP_MEDIA" = "1" ] && echo flag || echo no_media_dir)"
fi

# 2b) Signing secret and installed extensions. Without the secret every module
# link and media address handed out stops working after a restore. Fixed names
# inside the archive, so restore.sh works when the paths differ.
EXTRAS_SHA=""
EXTRAS_SIZE=""
mkdir -p "$EXTRAS_STAGE"
if [ -s "$SECRET_FILE" ]; then
    cp "$SECRET_FILE" "$EXTRAS_STAGE/signing-secret" || \
        fail_tool extras_failed "could not read $SECRET_FILE (see stderr above)"
fi
if [ -d "$EXTENSIONS_PATH" ] && [ -n "$(ls -A "$EXTENSIONS_PATH")" ]; then
    mkdir "$EXTRAS_STAGE/extensions"
    cp -R "$EXTENSIONS_PATH/." "$EXTRAS_STAGE/extensions/" || \
        fail_tool extras_failed "could not copy $EXTENSIONS_PATH (see stderr above)"
fi
if [ -n "$(ls -A "$EXTRAS_STAGE")" ]; then
    if ! tar -czf "$EXTRAS_TMP" -C "$EXTRAS_STAGE" .; then
        fail_tool tar_failed "tar of the signing secret and extensions exited non-zero (see stderr above)"
    fi
    mv "$EXTRAS_TMP" "$EXTRAS_OUT"
    EXTRAS_SHA="$(sha256sum "$EXTRAS_OUT" | awk '{print $1}')"
    EXTRAS_SIZE="$(wc -c < "$EXTRAS_OUT")"
    ARTIFACTS="$ARTIFACTS extras=$EXTRAS_OUT"
    printf 'artifact=extras file=%s size=%s sha256=%s\n' \
        "$EXTRAS_OUT" "$EXTRAS_SIZE" "$EXTRAS_SHA"
else
    printf 'artifact=extras skipped reason=no_secret_or_extensions\n'
fi
rm -rf "$EXTRAS_STAGE"

# 3) Redis dump (optional, best-effort).
REDIS_SHA=""
REDIS_SIZE=""
if [ "$SKIP_REDIS" = "0" ] && command -v redis-cli >/dev/null 2>&1; then
    if redis-cli -u "$REDIS_URL" --rdb "$REDIS_TMP" >/dev/null 2>&1; then
        mv "$REDIS_TMP" "$REDIS_OUT"
        REDIS_SHA="$(sha256sum "$REDIS_OUT" | awk '{print $1}')"
        REDIS_SIZE="$(wc -c < "$REDIS_OUT")"
        ARTIFACTS="$ARTIFACTS redis=$REDIS_OUT"
        printf 'artifact=redis file=%s size=%s sha256=%s\n' \
            "$REDIS_OUT" "$REDIS_SIZE" "$REDIS_SHA"
    else
        rm -f "$REDIS_TMP"
        printf 'artifact=redis skipped reason=cli_failed (sessions only; non-fatal)\n'
    fi
else
    printf 'artifact=redis skipped reason=%s\n' \
        "$([ "$SKIP_REDIS" = "1" ] && echo flag || echo cli_missing)"
fi

# 4) Manifest. Drives restore.sh — same TS pairs DB + media + redis.
{
    printf 'chronicle_manifest_version=1\n'
    printf 'timestamp=%s\n' "$TS"
    printf 'chronicle_version=%s\n' "${CHRONICLE_VERSION:-unknown}"
    printf 'migration_version=%s\n' "$MIGRATION_VER"
    printf 'db_file=%s sha256=%s size=%s\n' \
        "$(basename "$DB_OUT")" "$DB_SHA" "$DB_SIZE"
    if [ -n "$MEDIA_SHA" ]; then
        printf 'media_file=%s sha256=%s size=%s\n' \
            "$(basename "$MEDIA_OUT")" "$MEDIA_SHA" "$MEDIA_SIZE"
    fi
    if [ -n "$EXTRAS_SHA" ]; then
        printf 'extras_file=%s sha256=%s size=%s\n' \
            "$(basename "$EXTRAS_OUT")" "$EXTRAS_SHA" "$EXTRAS_SIZE"
    fi
    if [ -n "$REDIS_SHA" ]; then
        printf 'redis_file=%s sha256=%s size=%s\n' \
            "$(basename "$REDIS_OUT")" "$REDIS_SHA" "$REDIS_SIZE"
    fi
} > "$MANIFEST.partial"
mv "$MANIFEST.partial" "$MANIFEST"
printf 'artifact=manifest file=%s\n' "$MANIFEST"

# 5) Retention sweep: parse the timestamp out of the filename and compare
# against the cutoff. Glob across every operator-script artifact
# families; never touches chronicle_pre_migrate_* (managed by the Go
# in-process rotator).
# The cutoff is worked out in epoch seconds because the image's BusyBox date
# rejects "N days ago"; "@SECONDS" works in BusyBox and GNU date, -r in BSD.
CUTOFF=""
case "$BACKUP_RETENTION_DAYS" in
    ''|*[!0-9]*) ;;
    *)
        CUTOFF_EPOCH=$(( $(date -u +%s) - BACKUP_RETENTION_DAYS * 86400 ))
        CUTOFF="$(date -u -d "@$CUTOFF_EPOCH" +%Y%m%d 2>/dev/null \
            || date -u -r "$CUTOFF_EPOCH" +%Y%m%d 2>/dev/null \
            || echo "")"
        ;;
esac
if [ -n "$CUTOFF" ]; then
    REMOVED=0
    for f in "$BACKUP_DIR"/chronicle_db_*.sql.gz \
             "$BACKUP_DIR"/chronicle_media_*.tar.gz \
             "$BACKUP_DIR"/chronicle_extras_*.tar.gz \
             "$BACKUP_DIR"/chronicle_redis_*.rdb \
             "$BACKUP_DIR"/chronicle_manifest_*.txt; do
        [ -e "$f" ] || continue
        base="$(basename "$f")"
        # Extract the YYYYMMDD prefix from the timestamp portion.
        stamp="$(printf '%s' "$base" \
            | sed -n 's/.*_\([0-9]\{8\}\)T[0-9]\{6\}Z.*/\1/p')"
        [ -n "$stamp" ] || continue
        if [ "$stamp" -lt "$CUTOFF" ]; then
            rm -f "$f" && REMOVED=$((REMOVED + 1))
        fi
    done
    printf 'retention=ok pruned=%s cutoff_day=%s\n' "$REMOVED" "$CUTOFF"
else
    printf 'retention=skipped reason=no_date_arithmetic\n'
fi

trap - EXIT
printf 'BACKUP=ok\n'
