#!/bin/sh
# Runs the demo: statio, built from this checkout, over an invented past, and the sample site
# sending it events while a stand-in for visitors browses it. The past and the sign-in are kept
# from one run to the next, so a browser signed in stays signed in. Ctrl-C stops it. See
# docs/demo.md.
#
#   ./scripts/run_demo.sh            statio on http://statio.localhost:8080, the site on :8081
#   ./scripts/run_demo.sh --fresh    a new past, signed out
#   STATIO_DEMO_AT=2026-03-14T15:00:00Z ./scripts/run_demo.sh    stilled at that moment
#   DEMO_PORT=9090 DEMO_SITE_PORT=9091 ./scripts/run_demo.sh
set -eu

cd "$(dirname "$0")/.."
port="${DEMO_PORT:-8080}"
site_port="${DEMO_SITE_PORT:-8081}"
compose() { docker compose -f demo/compose.yml "$@"; }

logs=""
stop() {
  trap - EXIT INT TERM
  [ -n "$logs" ] && kill "$logs" 2>/dev/null
  echo
  echo "Stopping the demo…"
  compose down --remove-orphans >/dev/null 2>&1 || true
}
trap stop EXIT INT TERM

# Anything left from a run that was not stopped goes first, and with --fresh the past too. A
# stilled demo always starts afresh: a past kept from another run ends at another moment.
if [ "${1:-}" = "--fresh" ] || [ -n "${STATIO_DEMO_AT:-}" ]; then
  compose down --volumes --remove-orphans >/dev/null 2>&1 || true
else
  compose down --remove-orphans >/dev/null 2>&1 || true
fi
# Asked before starting, which makes the volume: one there already holds the past.
if docker volume inspect statio-demo_data >/dev/null 2>&1; then
  echo "Starting the demo…"
else
  echo "Inventing 90 days of events for the first time: about half a minute once built…"
fi
if ! compose up --build --detach --wait --wait-timeout 300; then
  compose logs statio
  echo "The demo could not be started." >&2
  exit 1
fi

echo
echo "Ready: http://statio.localhost:$port, and the sample site at http://site.localhost:$site_port"
echo "Sign in as demo, password demodemo. Ctrl-C stops the demo."
echo
# In the background and waited for, so a signal ends the wait at once and the demo goes down.
compose logs --follow --no-log-prefix statio &
logs=$!
wait "$logs"
