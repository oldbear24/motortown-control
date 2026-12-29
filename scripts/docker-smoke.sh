#!/usr/bin/env bash
# Builds the image from the working copy, starts it with the published Compose file and
# checks that it is healthy, not root, keeps its data and accepts a login.
set -euo pipefail
cd "$(dirname "$0")/../deploy"
export FLEET_SOURCE=.. FLEET_VERSION=smoke FLEET_PORT=18090 COMPOSE_PROJECT_NAME=motortown-smoke
base=http://127.0.0.1:$FLEET_PORT
compose() { docker compose -f compose.yaml "$@"; }
trap 'compose logs --tail 40; compose down -v --rmi local' EXIT

FLEET_DOMAIN=example.com docker compose -f compose.yaml -f compose.https.yaml config --quiet
[ "${1:-}" = "--no-build" ] || compose build
compose up -d --wait --wait-timeout 90 --no-build

echo '--- pages and security headers'
curl -fsS "$base/api/fleet/v1/health" | grep -q '"ok"'
curl -fsS "$base/map" | grep -q '<div id="root">'
curl -fsSI "$base/" | tr -d '\r' | grep -i '^content-security-policy: default-src'
curl -fsS "$base/api/fleet/v1/config" | grep -q '"agentDownload":true'
curl -fsS "$base/download/MotorTownFleet.exe" -o /tmp/smoke-app.exe
[ "$(head -c 2 /tmp/smoke-app.exe)" = MZ ]
[ "$(curl -s -o /dev/null -w '%{http_code}' "$base/download/missing.exe")" = 404 ]
[ "$(docker inspect -f '{{.Config.User}}' "$(compose ps -q fleet)")" = nonroot ] || [ "$(docker inspect -f '{{.Config.User}}' "$(compose ps -q fleet)")" = 65532 ]

echo '--- account survives a restart'
printf 'smoke test password\n' | compose exec -T fleet /app/server create-user smoke@example.test Smoke
compose restart fleet
compose up -d --wait --wait-timeout 90 --no-build
curl -fsS -H 'Content-Type: application/json' -d '{"identity":"smoke@example.test","password":"smoke test password"}' \
  "$base/api/collections/users/auth-with-password" | grep -q '"token"'
logs=$(compose logs) # read completely: "grep -q" on a pipe would sometimes make Compose fail
grep -qi 'pbinstal' <<<"$logs" && { echo 'the installer of PocketBase is active'; exit 1; }
grep -qE '/setup#[0-9A-Z]{20}' <<<"$logs"
docker images --format '{{.Repository}}:{{.Tag}} {{.Size}}' | grep smoke
echo 'container smoke test passed'
