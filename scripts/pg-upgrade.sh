#!/usr/bin/env bash
# Automates a major-version PostgreSQL upgrade for a Docker Compose WaMux stack.
#
# What it does:
#   1. stops the app service and dumps roles + every database (gzip) to a backup dir;
#   2. copies the old data volume to a timestamped backup volume (rollback point);
#   3. removes the old DB container + volume, points the stack at the new image and
#      the new Postgres 18+ volume mount path (persisted in the compose env file);
#   4. starts a fresh cluster on the new image, recreates databases/owners, restores
#      globals + each database, and verifies table counts;
#   5. brings the app back up.
#
# On any failure after the destructive step it rolls back automatically to the
# old volume, old env/image and restarts the old database + app.
#
# Usage: wamux/scripts/pg-upgrade.sh [options]   (see --help)
set -Eeuo pipefail

log() { printf '[pg-upgrade] %s\n' "$*" >&2; }
die() {
  printf '[pg-upgrade] ERROR: %s\n' "$*" >&2
  if [[ "${ROLLBACK_ENABLED:-0}" == "1" ]]; then rollback; fi
  exit 1
}

usage() {
  cat <<'EOF'
Usage: pg-upgrade.sh [options]

Automates a major PostgreSQL upgrade for a Docker Compose WaMux deployment.
It dumps all databases/roles, backs up the old data volume to a separate
volume, creates a fresh cluster on the new image, restores everything, verifies
table counts and rolls back automatically on failure.

Options:
  -f, --compose-file FILE   Compose file (default: ./docker-compose.yml,
                            ./docker/examples/docker-compose.yml or
                            ./wamux/docker/examples/docker-compose.yml)
      --env-file FILE       Compose env file to update
                            (default: .env next to the compose file)
      --db-service NAME     Compose database service (default: wamux-database)
      --app-service NAME    Compose app service to stop/start (default: wamux)
      --new-image IMAGE     Target Postgres image (default: postgres:18-alpine)
      --new-major N         Target major version (default: parsed from image tag)
      --new-volume-path P   Container data mount path (default: /var/lib/postgresql
                            for major >= 18, /var/lib/postgresql/data otherwise)
      --backup-dir DIR      Dump/backup directory (default:
                            ./pg-upgrade-backup-<UTC timestamp>)
      --copy-image IMAGE    Image used to copy volumes (default: the new image)
      -y, --yes             Do not ask for confirmation
      --dry-run             Print the resolved plan and exit without changes
  -h, --help                Show this help

The compose file must interpolate the database image and data mount, e.g.:
  image: ${POSTGRES_IMAGE:-postgres:18-alpine}
  volumes: [ "wamux_database:${POSTGRES_VOLUME_PATH:-/var/lib/postgresql}" ]
The script writes POSTGRES_IMAGE/POSTGRES_VOLUME_PATH to the env file.
EOF
}

SCRIPT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
ROOT_GUESS="$(cd "$SCRIPT_DIR/.." && pwd)"

COMPOSE_FILE=""
ENV_FILE=""
DB_SERVICE="wamux-database"
APP_SERVICE="wamux"
NEW_IMAGE="postgres:18-alpine"
NEW_MAJOR=""
NEW_VOLUME_PATH=""
BACKUP_DIR=""
COPY_IMAGE=""
ASSUME_YES=0
DRY_RUN=0

while [[ $# -gt 0 ]]; do
  case "$1" in
    -f|--compose-file) COMPOSE_FILE="${2:?}"; shift 2 ;;
    --env-file) ENV_FILE="${2:?}"; shift 2 ;;
    --db-service) DB_SERVICE="${2:?}"; shift 2 ;;
    --app-service) APP_SERVICE="${2:?}"; shift 2 ;;
    --new-image) NEW_IMAGE="${2:?}"; shift 2 ;;
    --new-major) NEW_MAJOR="${2:?}"; shift 2 ;;
    --new-volume-path) NEW_VOLUME_PATH="${2:?}"; shift 2 ;;
    --backup-dir) BACKUP_DIR="${2:?}"; shift 2 ;;
    --copy-image) COPY_IMAGE="${2:?}"; shift 2 ;;
    -y|--yes) ASSUME_YES=1; shift ;;
    --dry-run) DRY_RUN=1; shift ;;
    -h|--help) usage; exit 0 ;;
    *) die "unknown option: $1 (try --help)" ;;
  esac
done

command -v docker >/dev/null 2>&1 || die "docker is required"
docker compose version >/dev/null 2>&1 || die "docker compose v2 is required"
command -v gzip >/dev/null 2>&1 || die "gzip is required"
command -v awk >/dev/null 2>&1 || die "awk is required"

if [[ -z "$COMPOSE_FILE" ]]; then
  for candidate in ./docker-compose.yml ./docker/examples/docker-compose.yml ./wamux/docker/examples/docker-compose.yml; do
    if [[ -f "$candidate" ]]; then COMPOSE_FILE="$candidate"; break; fi
  done
fi
[[ -n "$COMPOSE_FILE" && -f "$COMPOSE_FILE" ]] || die "compose file not found (pass -f FILE)"
COMPOSE_FILE="$(cd "$(dirname "$COMPOSE_FILE")" && pwd)/$(basename "$COMPOSE_FILE")"
COMPOSE_DIR="$(dirname "$COMPOSE_FILE")"
if [[ -z "$ENV_FILE" ]]; then ENV_FILE="$COMPOSE_DIR/.env"; fi
mkdir -p "$(dirname "$ENV_FILE")" || true

compose() {
  local cmd=(docker compose -f "$COMPOSE_FILE")
  if [[ -f "$ENV_FILE" ]]; then cmd+=(--env-file "$ENV_FILE"); fi
  "${cmd[@]}" "$@"
}

ENV_EXISTED=0
if [[ -f "$ENV_FILE" ]]; then ENV_EXISTED=1; fi

# Resolve the running database container via Compose (no hard-coded names).
OLD_CID="$(compose ps -q "$DB_SERVICE" 2>/dev/null | head -n1 || true)"
[[ -n "$OLD_CID" ]] || die "database service '$DB_SERVICE' is not running (compose file: $COMPOSE_FILE)"
[[ "$(docker inspect -f '{{.State.Running}}' "$OLD_CID" 2>/dev/null)" == "true" ]] || die "database container $OLD_CID is not running"

OLD_USER="$(docker exec "$OLD_CID" printenv POSTGRES_USER 2>/dev/null || true)"
[[ -n "$OLD_USER" ]] || OLD_USER="wamux_user"
[[ "$OLD_USER" =~ ^[A-Za-z_][A-Za-z0-9_.-]*$ ]] || die "unexpected POSTGRES_USER: $OLD_USER"

OLD_VER_NUM="$(docker exec "$OLD_CID" psql -U "$OLD_USER" -d postgres -Atqc 'SHOW server_version_num' 2>/dev/null | tr -d '[:space:]' || true)"
[[ "$OLD_VER_NUM" =~ ^[0-9]+$ ]] || die "could not read PostgreSQL server_version_num from $OLD_CID"
OLD_MAJOR=$((OLD_VER_NUM / 10000))
log "current PostgreSQL major: $OLD_MAJOR (server_version_num=$OLD_VER_NUM)"

if [[ -z "$NEW_MAJOR" ]]; then
  if [[ "$NEW_IMAGE" == *@* ]]; then die "--new-major is required when --new-image is pinned by digest"; fi
  if [[ "$NEW_IMAGE" != *:* ]]; then die "--new-major is required when --new-image has no tag"; fi
  TAG="${NEW_IMAGE##*:}"
  if [[ "$TAG" =~ ^([0-9]+) ]]; then NEW_MAJOR="${BASH_REMATCH[1]}"; else die "cannot parse major from image tag '$TAG'; pass --new-major"; fi
fi
[[ "$NEW_MAJOR" =~ ^[0-9]+$ ]] || die "invalid --new-major: $NEW_MAJOR"
(( NEW_MAJOR > OLD_MAJOR )) || die "target major $NEW_MAJOR must be greater than current major $OLD_MAJOR"
if [[ -z "$NEW_VOLUME_PATH" ]]; then
  if (( NEW_MAJOR >= 18 )); then NEW_VOLUME_PATH="/var/lib/postgresql"; else NEW_VOLUME_PATH="/var/lib/postgresql/data"; fi
fi

OLD_VOLUME="$(docker inspect -f '{{range .Mounts}}{{if or (eq .Destination "/var/lib/postgresql") (eq .Destination "/var/lib/postgresql/data")}}{{if .Name}}{{.Name}}{{end}}{{end}}{{end}}' "$OLD_CID" 2>/dev/null || true)"
[[ -n "$OLD_VOLUME" ]] || die "no named data volume mounted at /var/lib/postgresql[/data] on $OLD_CID (bind mounts are not supported)"
[[ "$OLD_VOLUME" =~ ^[A-Za-z0-9_.-]+$ ]] || die "unexpected volume name: $OLD_VOLUME"

# Verify the compose file can render the new image/mount before touching anything.
render_cmd=(docker compose -f "$COMPOSE_FILE")
if [[ -f "$ENV_FILE" ]]; then render_cmd+=(--env-file "$ENV_FILE"); fi
RENDERED="$(POSTGRES_IMAGE="$NEW_IMAGE" POSTGRES_VOLUME_PATH="$NEW_VOLUME_PATH" "${render_cmd[@]}" config 2>/dev/null || true)"
[[ -n "$RENDERED" ]] || die "docker compose config failed"
if ! grep -qE "^[[:space:]]*image:[[:space:]]*['\"]?${NEW_IMAGE}['\"]?[[:space:]]*$" <<<"$RENDERED"; then
  die "compose file does not use \${POSTGRES_IMAGE:-...} for the database image; update it (see --help)"
fi
if ! grep -qE "^[[:space:]]*target:[[:space:]]*['\"]?${NEW_VOLUME_PATH}['\"]?[[:space:]]*$" <<<"$RENDERED"; then
  die "compose file does not use \${POSTGRES_VOLUME_PATH:-...} for the database data mount; update it (see --help)"
fi

mapfile -t DBS < <(docker exec "$OLD_CID" psql -U "$OLD_USER" -d postgres -Atqc "SELECT datname FROM pg_database WHERE datistemplate = false AND datname <> 'postgres' ORDER BY datname" 2>/dev/null)
[[ ${#DBS[@]} -gt 0 ]] || die "no user databases found in $OLD_CID"
declare -A DB_OWNER DB_TABLES
for db in "${DBS[@]}"; do
  [[ "$db" =~ ^[A-Za-z_][A-Za-z0-9_]*$ ]] || die "unexpected database name: $db"
  owner="$(docker exec "$OLD_CID" psql -U "$OLD_USER" -d postgres -Atqc "SELECT pg_get_userbyid(datdba) FROM pg_database WHERE datname = '$db'" 2>/dev/null | tr -d '[:space:]')"
  [[ "$owner" =~ ^[A-Za-z_][A-Za-z0-9_.-]*$ ]] || die "unexpected owner for $db: $owner"
  db_tables="$(docker exec "$OLD_CID" psql -U "$OLD_USER" -d "$db" -Atqc "SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema')" 2>/dev/null | tr -d '[:space:]')"
  [[ "$db_tables" =~ ^[0-9]+$ ]] || db_tables=0
  DB_OWNER["$db"]="$owner"
  DB_TABLES["$db"]="$db_tables"
done

if [[ -z "$BACKUP_DIR" ]]; then BACKUP_DIR="./pg-upgrade-backup-$(date -u +%Y%m%dT%H%M%SZ)"; fi
BACKUP_VOLUME="${OLD_VOLUME}_backup_$(date -u +%Y%m%dT%H%M%SZ)"
if [[ -z "$COPY_IMAGE" ]]; then COPY_IMAGE="$NEW_IMAGE"; fi

log "plan:"
log "  compose file : $COMPOSE_FILE"
log "  env file     : $ENV_FILE (exists=$ENV_EXISTED)"
log "  database     : service=$DB_SERVICE container=$OLD_CID user=$OLD_USER major=$OLD_MAJOR volume=$OLD_VOLUME"
log "  databases    : ${DBS[*]}"
log "  target       : image=$NEW_IMAGE major=$NEW_MAJOR mount=$NEW_VOLUME_PATH"
log "  backups      : $BACKUP_DIR + volume $BACKUP_VOLUME"

if (( DRY_RUN )); then log "dry-run: no changes made"; exit 0; fi

if (( ! ASSUME_YES )); then
  printf '[pg-upgrade] Type "yes" to upgrade PostgreSQL %s -> %s (replaces volume %s with a fresh cluster): ' "$OLD_MAJOR" "$NEW_MAJOR" "$OLD_VOLUME" >&2
  read -r ANSWER || true
  [[ "$ANSWER" == "yes" ]] || die "cancelled"
fi

APP_WAS_RUNNING=0
APP_CID="$(compose ps -q "$APP_SERVICE" 2>/dev/null | head -n1 || true)"
if [[ -n "$APP_CID" && "$(docker inspect -f '{{.State.Running}}' "$APP_CID" 2>/dev/null || true)" == "true" ]]; then
  APP_WAS_RUNNING=1
fi

mkdir -p "$BACKUP_DIR"
chmod 700 "$BACKUP_DIR" || true
if [[ "$ENV_EXISTED" == "1" ]]; then cp -a "$ENV_FILE" "$BACKUP_DIR/env.before"; fi
cp -a "$COMPOSE_FILE" "$BACKUP_DIR/compose.before" || true

restart_app_if_needed() {
  if (( APP_WAS_RUNNING )); then
    log "restarting app service $APP_SERVICE"
    compose up -d "$APP_SERVICE" >/dev/null 2>&1 || log "warning: could not restart $APP_SERVICE; run: docker compose -f $COMPOSE_FILE up -d $APP_SERVICE"
  fi
}

if (( APP_WAS_RUNNING )); then
  log "stopping app service $APP_SERVICE"
  compose stop "$APP_SERVICE" >/dev/null
fi

log "dumping roles and databases to $BACKUP_DIR"
if ! docker exec "$OLD_CID" pg_dumpall -U "$OLD_USER" --globals-only > "$BACKUP_DIR/globals.sql"; then
  restart_app_if_needed
  die "pg_dumpall --globals-only failed"
fi
for db in "${DBS[@]}"; do
  log "  dumping $db"
  if ! docker exec "$OLD_CID" pg_dump -U "$OLD_USER" -d "$db" | gzip -c > "$BACKUP_DIR/db_${db}.sql.gz"; then
    restart_app_if_needed
    die "pg_dump failed for database $db"
  fi
  if [[ ! -s "$BACKUP_DIR/db_${db}.sql.gz" ]] || ! gzip -t "$BACKUP_DIR/db_${db}.sql.gz"; then
    restart_app_if_needed
    die "dump for database $db is empty or corrupt"
  fi
done
log "dumps verified: $(du -sh "$BACKUP_DIR" | awk '{print $1}') in $BACKUP_DIR"

log "pulling target image $NEW_IMAGE"
if ! docker pull "$NEW_IMAGE" >/dev/null; then
  restart_app_if_needed
  die "docker pull $NEW_IMAGE failed"
fi

log "stopping database service $DB_SERVICE"
compose stop "$DB_SERVICE" >/dev/null

log "copying volume $OLD_VOLUME -> $BACKUP_VOLUME"
docker volume create "$BACKUP_VOLUME" >/dev/null
if ! docker run --rm --entrypoint sh -v "$OLD_VOLUME:/from:ro" -v "$BACKUP_VOLUME:/to" "$COPY_IMAGE" -c 'cp -a /from/. /to/ && test -n "$(ls -A /to)"'; then
  docker volume rm "$BACKUP_VOLUME" >/dev/null 2>&1 || true
  compose up -d "$DB_SERVICE" >/dev/null 2>&1 || true
  restart_app_if_needed
  die "volume backup copy failed; old volume untouched"
fi
log "volume backup complete: $BACKUP_VOLUME"

ROLLBACK_ENABLED=1
NEW_VOLUME_NAME=""
ROLLBACK_DONE=0

rollback() {
  if (( ROLLBACK_DONE )); then return 0; fi
  ROLLBACK_DONE=1
  trap - ERR
  log "!!! upgrade failed — rolling back to the original data volume"
  set +e
  compose stop "$DB_SERVICE" >/dev/null 2>&1
  compose rm -f "$DB_SERVICE" >/dev/null 2>&1
  if [[ -n "$NEW_VOLUME_NAME" && "$NEW_VOLUME_NAME" != "$BACKUP_VOLUME" && "$NEW_VOLUME_NAME" != "$OLD_VOLUME" ]]; then
    docker volume rm "$NEW_VOLUME_NAME" >/dev/null 2>&1
  fi
  docker volume rm "$OLD_VOLUME" >/dev/null 2>&1
  docker volume create "$OLD_VOLUME" >/dev/null 2>&1
  if ! docker run --rm --entrypoint sh -v "$BACKUP_VOLUME:/from:ro" -v "$OLD_VOLUME:/to" "$COPY_IMAGE" -c 'cp -a /from/. /to/'; then
    log "ERROR: could not restore $OLD_VOLUME from $BACKUP_VOLUME; restore it manually before restarting"
  fi
  if [[ "$ENV_EXISTED" == "1" && -f "$BACKUP_DIR/env.before" ]]; then
    cp -a "$BACKUP_DIR/env.before" "$ENV_FILE"
  else
    rm -f "$ENV_FILE"
  fi
  compose up -d "$DB_SERVICE" >/dev/null 2>&1
  if (( APP_WAS_RUNNING )); then compose up -d "$APP_SERVICE" >/dev/null 2>&1; fi
  log "rollback complete; old volume restored as $OLD_VOLUME (backup kept at $BACKUP_VOLUME; dumps in $BACKUP_DIR)"
}

on_error() {
  local rc=$?
  log "ERROR at line ${1:-?} (exit $rc)"
  if (( ROLLBACK_ENABLED )); then rollback; fi
  exit "$rc"
}
trap 'on_error $LINENO' ERR

set_env_var() {
  local file="$1" key="$2" val="$3"
  if grep -q "^${key}=" "$file" 2>/dev/null; then
    awk -v k="$key" -v v="$val" 'index($0, k"=")==1 && !done {print k"="v; done=1; next} {print}' "$file" > "$file.tmp"
    chmod --reference="$file" "$file.tmp" 2>/dev/null || true
    mv "$file.tmp" "$file"
  else
    printf '%s=%s\n' "$key" "$val" >> "$file"
  fi
}

log "removing old database container and volume $OLD_VOLUME"
compose rm -sf "$DB_SERVICE" >/dev/null
docker volume rm "$OLD_VOLUME" >/dev/null

if [[ ! -f "$ENV_FILE" ]]; then
  (umask 077; : > "$ENV_FILE")
fi
set_env_var "$ENV_FILE" "POSTGRES_IMAGE" "$NEW_IMAGE"
set_env_var "$ENV_FILE" "POSTGRES_VOLUME_PATH" "$NEW_VOLUME_PATH"
log "updated $ENV_FILE: POSTGRES_IMAGE=$NEW_IMAGE POSTGRES_VOLUME_PATH=$NEW_VOLUME_PATH"

log "starting fresh PostgreSQL $NEW_MAJOR cluster ($NEW_IMAGE)"
compose up -d "$DB_SERVICE" >/dev/null
NEW_CID="$(compose ps -q "$DB_SERVICE" | head -n1 || true)"
[[ -n "$NEW_CID" ]] || die "new database container did not start"
NEW_VOLUME_NAME="$(docker inspect -f '{{range .Mounts}}{{if or (eq .Destination "/var/lib/postgresql") (eq .Destination "/var/lib/postgresql/data")}}{{if .Name}}{{.Name}}{{end}}{{end}}{{end}}' "$NEW_CID" 2>/dev/null || true)"

ready=0
for _ in $(seq 1 60); do
  if docker exec "$NEW_CID" pg_isready -U "$OLD_USER" -d postgres >/dev/null 2>&1; then ready=1; break; fi
  sleep 2
done
if [[ "$ready" != "1" ]]; then
  log "new PostgreSQL did not become ready; logs:"
  compose logs --tail 40 "$DB_SERVICE" >&2 || true
  die "new database not ready"
fi

log "restoring roles/globals"
if ! docker exec -i "$NEW_CID" psql -U "$OLD_USER" -d postgres -v ON_ERROR_STOP=0 -q < "$BACKUP_DIR/globals.sql" > "$BACKUP_DIR/globals.restore.log" 2>&1; then
  log "warning: globals restore reported errors (see $BACKUP_DIR/globals.restore.log)"
fi

for db in "${DBS[@]}"; do
  owner="${DB_OWNER[$db]}"
  log "restoring database $db (owner $owner)"
  if (( NEW_MAJOR >= 13 )); then
    docker exec "$NEW_CID" psql -U "$OLD_USER" -d postgres -v ON_ERROR_STOP=1 -q -c "DROP DATABASE IF EXISTS \"$db\" WITH (FORCE)"
  else
    docker exec "$NEW_CID" psql -U "$OLD_USER" -d postgres -v ON_ERROR_STOP=1 -q -c "DROP DATABASE IF EXISTS \"$db\""
  fi
  docker exec "$NEW_CID" psql -U "$OLD_USER" -d postgres -v ON_ERROR_STOP=1 -q -c "CREATE DATABASE \"$db\" OWNER \"$owner\""
  if ! gunzip -c "$BACKUP_DIR/db_${db}.sql.gz" | docker exec -i "$NEW_CID" psql -U "$OLD_USER" -d "$db" -v ON_ERROR_STOP=1 -q > "$BACKUP_DIR/restore_${db}.log" 2>&1; then
    log "restore failed for $db; tail of $BACKUP_DIR/restore_${db}.log:"
    tail -30 "$BACKUP_DIR/restore_${db}.log" >&2 || true
    die "restore failed for database $db"
  fi
done

for db in "${DBS[@]}"; do
  got="$(docker exec "$NEW_CID" psql -U "$OLD_USER" -d "$db" -Atqc "SELECT count(*) FROM information_schema.tables WHERE table_schema NOT IN ('pg_catalog','information_schema')" | tr -d '[:space:]')"
  want="${DB_TABLES[$db]}"
  log "verifying $db: tables restored=$got expected>=$want"
  if [[ ! "$got" =~ ^[0-9]+$ ]] || (( got < want )); then
    die "verification failed for database $db: restored $got tables, expected at least $want"
  fi
done

ROLLBACK_ENABLED=0
trap - ERR

if (( APP_WAS_RUNNING )); then
  log "starting app service $APP_SERVICE"
  compose up -d "$APP_SERVICE" >/dev/null
fi

log "SUCCESS: PostgreSQL upgraded $OLD_MAJOR -> $NEW_MAJOR"
log "  backup volume (rollback point): $BACKUP_VOLUME"
log "  SQL dumps + logs: $BACKUP_DIR"
log "  image/mount persisted in $ENV_FILE (POSTGRES_IMAGE=$NEW_IMAGE, POSTGRES_VOLUME_PATH=$NEW_VOLUME_PATH)"
log "  once verified, remove the backup volume with: docker volume rm $BACKUP_VOLUME"
