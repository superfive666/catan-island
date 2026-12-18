#!/usr/bin/env bash
# Builds and starts one docker compose variant (sqlite | postgres) of deploy/compose under a throwaway project,
# waits for the healthchecks, runs the e2e suite against it, then removes containers, volumes and secrets.
# Usage: e2e/scripts/compose-e2e.sh sqlite|postgres
set -euo pipefail

variant=${1:?usage: compose-e2e.sh sqlite|postgres}
case $variant in sqlite | postgres) ;; *) echo "unknown variant: $variant" >&2; exit 2 ;; esac

root=$(cd "$(dirname "$0")/../.." && pwd)
project=catan-e2e-$variant
# An explicit template: GNU mktemp (CI) rejects `-t prefix` without XXX, where BSD/macOS takes it as a prefix.
secrets=$(mktemp -d "${TMPDIR:-/tmp}/catan-e2e-secrets.XXXXXX")
port=${E2E_PORT:-$(python3 -c 'import socket; s=socket.socket(); s.bind(("127.0.0.1", 0)); print(s.getsockname()[1])')}

# Behind a TLS-intercepting proxy the image build needs its CA (E2E_BUILD_CA, else the host's SSL_CERT_FILE). It goes
# to the build as an environment secret: compose builds through bake, which refuses to read a secret file outside
# the build context without an extra fs entitlement. Empty (CI) means no CA, which the Dockerfile skips.
ca_file=${E2E_BUILD_CA:-${SSL_CERT_FILE:-}}
E2E_BUILD_CA_PEM=""
if [ -n "$ca_file" ]; then E2E_BUILD_CA_PEM=$(cat "$ca_file"); fi
export E2E_BUILD_CA_PEM

# Shell env wins over any deploy/compose/.env a developer may have, so the run is reproducible.
export COMPOSE_PROFILES=$variant CATAN_PORT=$port E2E_SECRETS_DIR=$secrets
compose=(docker compose -p "$project" -f "$root/deploy/compose/docker-compose.yml"
  -f "$root/deploy/compose/docker-compose.e2e.yml")

# Same procedure as docs/DEPLOYMENT.md (file secrets readable by the container users, private directory).
chmod 700 "$secrets"
pw=$(openssl rand -hex 24)
printf '%s' "$pw" >"$secrets/pg_password"
printf 'postgres://catan:%s@postgres:5432/catan?sslmode=disable' "$pw" >"$secrets/db_dsn"
chmod 644 "$secrets/pg_password" "$secrets/db_dsn"
unset pw

status=0
cleanup() {
  if [ "$status" -ne 0 ]; then "${compose[@]}" logs --no-color --tail=200 || true; fi
  "${compose[@]}" down -v --remove-orphans >/dev/null 2>&1 || true
  rm -rf "$secrets"
}
trap cleanup EXIT

echo "== compose $variant: build + up (port $port)"
"${compose[@]}" up -d --build --wait --wait-timeout 240 || status=$?
if [ "$status" -eq 0 ]; then
  echo "== compose $variant: e2e"
  # The crash test kills and restarts the server container; the full game is part of deploy verification.
  service=server
  if [ "$variant" = postgres ]; then service=server-pg; fi
  printf -v kill_cmd '%q ' "${compose[@]}" kill -s SIGKILL "$service"
  printf -v start_cmd '%q ' "${compose[@]}" up -d --wait --wait-timeout 120 "$service"
  (cd "$root/e2e" && CATAN_E2E_URL="http://127.0.0.1:$port" CATAN_E2E_FULL=1 CATAN_E2E_KILL_CMD="$kill_cmd" \
    CATAN_E2E_START_CMD="$start_cmd" go test -count=1 -timeout 10m ./...) || status=$?
fi
exit "$status"
