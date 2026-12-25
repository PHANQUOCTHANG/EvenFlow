#!/usr/bin/env bash
# run.sh -- JMeter on-sale overload test, CLI (non-GUI) mode, with the HTML dashboard.
#
#   tests/jmeter/run.sh                    smoke profile (40 identities, < 3 min)
#   PROFILE=spike tests/jmeter/run.sh      bigger spike (200 threads total, seed USERS=250 first)
#   tests/jmeter/run.sh -Jduration=300     any extra -J property is passed through to JMeter
#
# Output (wiped at every run): tests/jmeter/results/results.jtl, results/jmeter.log, tests/jmeter/report/index.html
# Env: PROFILE, BASE, EVENT, HEAP, JMETER (binary), JMETER_IMAGE, USE_DOCKER=1 (force the container).
set -euo pipefail

HERE="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$HERE"

PROFILE="${PROFILE:-smoke}"
EVENT="${EVENT:-22222222-2222-4222-8222-000000000194}"
# Small heap on purpose: the whole compose stack runs on the same machine.
export HEAP="${HEAP:--Xms512m -Xmx1g}"
JMETER_IMAGE="${JMETER_IMAGE:-justb4/jmeter:5.5}"

case "$PROFILE" in
  smoke) USERS=20;  RAMP=5;  DURATION=60;  WAIT_USERS=10; CHECKOUT_USERS=5;  AI_USERS=5  ;;
  spike) USERS=150; RAMP=10; DURATION=120; WAIT_USERS=30; CHECKOUT_USERS=10; AI_USERS=10 ;;
  *) echo "PROFILE must be smoke or spike: $PROFILE" >&2; exit 2 ;;
esac
NEED=$((USERS + WAIT_USERS + CHECKOUT_USERS + AI_USERS))

# One CSV line per identity; every thread takes the next line (shared by all thread groups), so the
# identities 1..NEED must be seeded: USERS=$NEED (or more) tests/load/seed-load.sh
{ echo n; seq 1 "$NEED"; } > data/users.csv

rm -rf results report
mkdir -p results

# JMETER may be a plain path (e.g. D:/Tools/apache-jmeter-5.6.3/bin/jmeter.bat), which `command -v` does not resolve.
if [[ "${USE_DOCKER:-0}" != "1" ]] && { [[ -n "${JMETER:-}" && -f "$JMETER" ]] || command -v "${JMETER:-jmeter}" >/dev/null 2>&1; }; then
  BASE="${BASE:-http://localhost:8080}"
  RUNNER=("${JMETER:-jmeter}")
elif command -v docker >/dev/null 2>&1; then
  # Inside the container localhost is the container: reach the gateway published on the host.
  BASE="${BASE:-http://host.docker.internal:8080}"
  HOST_DIR="$HERE"
  command -v cygpath >/dev/null 2>&1 && HOST_DIR="$(cygpath -w "$HERE")"
  # --entrypoint: the image's own entrypoint sizes the heap from free memory (up to ~80%); we want HEAP.
  RUNNER=(env MSYS_NO_PATHCONV=1 docker run --rm --memory 1536m -e HEAP="$HEAP"
          --add-host=host.docker.internal:host-gateway
          -v "$HOST_DIR:/w" -w /w --entrypoint /opt/apache-jmeter-5.5/bin/jmeter "$JMETER_IMAGE")
else
  echo "Neither jmeter nor docker found. Install Apache JMeter 5.5+ (needs Java 8+/11+) or Docker." >&2
  exit 1
fi

echo "[jmeter] profile=$PROFILE base=$BASE event=$EVENT identities=1..$NEED heap='$HEAP'"
"${RUNNER[@]}" -n -t EventFlow-OnSale.jmx \
  -l results/results.jtl -j results/jmeter.log -e -o report \
  -Jbase="$BASE" -Jevent="$EVENT" \
  -Jusers="$USERS" -Jramp="$RAMP" -Jduration="$DURATION" \
  -Jwait_users="$WAIT_USERS" -Jcheckout_users="$CHECKOUT_USERS" -Jai_users="$AI_USERS" \
  "$@"

echo "[jmeter] done: results/results.jtl, report/index.html (Statistics: 95th pct, Throughput, Error %)"
echo "[jmeter] oversell check (authoritative): bash tests/load/seed-load.sh verify"
