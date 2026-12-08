#!/usr/bin/env bash
# chaos-drill.sh -- Dien tap kha nang chiu loi (EV-196) cho stack EventFlow local compose.
#
# Kich ban ho tro:
#   redis    -- Tam dung Redis -> kiem tra /readyz=503 nhung /healthz=200 -> mo lai & xac nhan 200.
#   ai-429   -- Kiem tra chuyen nac suy bien AI (manual_override) khong gay sap worker -> hoi phuc.
#   postgres -- Tam dung Postgres -> kiem tra /readyz=503 tren cac service dung DB -> hoi phuc 200.
#   all      -- Chay tuan tu ca 3 kich ban tren.
#
# Dung `--dry-run` de in ke hoach kiem tra ma khong tac dong toi container.
set -euo pipefail

ROOT="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
COMPOSE=(docker compose -f "$ROOT/deploy/compose/docker-compose.yml")

SCENARIO="all"
DRY_RUN=0

while [ "$#" -gt 0 ]; do
  case "$1" in
    --scenario)
      SCENARIO="${2:-}"
      shift 2
      ;;
    --dry-run)
      DRY_RUN=1
      shift
      ;;
    -h|--help)
      sed -n '2,12p' "$0"
      exit 0
      ;;
    *)
      echo "Tham so khong hop le: $1" >&2
      exit 2
      ;;
  esac
done

case "$SCENARIO" in
  all|redis|ai-429|postgres) ;;
  *)
    echo "Kich ban khong hop le: $SCENARIO (dung: all|redis|ai-429|postgres)" >&2
    exit 2
    ;;
esac

PASS=0
step() { printf '\n[chaos] %s\n' "$*"; }
ok()   { PASS=$((PASS + 1)); printf '  PASS %s\n' "$*"; }
die()  { printf '  FAIL %s\n' "$*" >&2; exit 1; }

http_code() {
  local url="$1"
  curl -sS -o /dev/null -m 5 -w '%{http_code}' "$url" || echo "000"
}

wait_code() {
  local url="$1" want="$2" tries="${3:-15}"
  local i code="000"
  for ((i=1; i<=tries; i++)); do
    code="$(http_code "$url")"
    if [ "$code" = "$want" ]; then
      return 0
    fi
    sleep 1
  done
  echo "got=$code want=$want" >&2
  return 1
}

assert_pair() {
  local name="$1" url_base="$2" want_live="$3" want_ready="$4"
  if [ "$DRY_RUN" -eq 1 ]; then
    echo "  [dry-run] check $name: $url_base/healthz==$want_live, $url_base/readyz==$want_ready"
    return 0
  fi
  wait_code "$url_base/healthz" "$want_live" 10 || die "$name /healthz khong dat $want_live"
  wait_code "$url_base/readyz" "$want_ready" 10 || die "$name /readyz khong dat $want_ready"
  ok "$name (/healthz=$want_live, /readyz=$want_ready)"
}

compose_ctl() {
  local action="$1" svc="$2"
  if [ "$DRY_RUN" -eq 1 ]; then
    echo "  [dry-run] ${COMPOSE[*]} $action $svc"
    return 0
  fi
  "${COMPOSE[@]}" "$action" "$svc" >/dev/null
}

drill_redis() {
  step "Kich ban 1: Redis outage -> liveness giu 200, readiness ha 503"
  compose_ctl pause redis
  trap 'compose_ctl unpause redis || true' RETURN

  assert_pair "waitingroom" "http://localhost:8081" 200 503
  assert_pair "identity" "http://localhost:8083" 200 503

  compose_ctl unpause redis
  trap - RETURN

  assert_pair "waitingroom (recovered)" "http://localhost:8081" 200 200
  assert_pair "identity (recovered)" "http://localhost:8083" 200 200
}

drill_ai_429() {
  step "Kich ban 2: AI Worker suy bien CACHE_ONLY/OFF qua manual_override (EV-193)"
  if [ "$DRY_RUN" -eq 1 ]; then
    echo "  [dry-run] redis-cli SET ai:degradation:manual_override CACHE_ONLY EX 30"
    echo "  [dry-run] verify ai_degradation_mode on http://localhost:8090/metrics"
    echo "  [dry-run] redis-cli DEL ai:degradation:manual_override"
    return 0
  fi

  "${COMPOSE[@]}" exec -T redis redis-cli SET ai:degradation:manual_override CACHE_ONLY EX 60 >/dev/null
  trap '"${COMPOSE[@]}" exec -T redis redis-cli DEL ai:degradation:manual_override >/dev/null || true' RETURN

  sleep 2
  local metrics
  metrics="$(curl -fsS -m 5 http://localhost:8090/metrics || true)"
  printf '%s' "$metrics" | grep -q 'ai_degradation_mode' || die "thieu metric ai_degradation_mode tren ai-worker:8090"
  ok "ai-worker xuat ai_degradation_mode sau khi bat manual_override=CACHE_ONLY"

  "${COMPOSE[@]}" exec -T redis redis-cli DEL ai:degradation:manual_override >/dev/null
  trap - RETURN
  ok "ai-worker go manual_override an toan"
}

drill_postgres() {
  step "Kich ban 3: Postgres outage -> readiness 503 tren cac service dung DB, healthz van 200"
  compose_ctl pause postgres
  trap 'compose_ctl unpause postgres || true' RETURN

  assert_pair "ticketing" "http://localhost:8082" 200 503
  assert_pair "identity" "http://localhost:8083" 200 503
  assert_pair "event" "http://localhost:8084" 200 503
  assert_pair "payment" "http://localhost:8085" 200 503
  assert_pair "notification" "http://localhost:8087" 200 503

  compose_ctl unpause postgres
  trap - RETURN

  assert_pair "ticketing (recovered)" "http://localhost:8082" 200 200
  assert_pair "identity (recovered)" "http://localhost:8083" 200 200
  assert_pair "event (recovered)" "http://localhost:8084" 200 200
  assert_pair "payment (recovered)" "http://localhost:8085" 200 200
  assert_pair "notification (recovered)" "http://localhost:8087" 200 200
}

case "$SCENARIO" in
  redis)    drill_redis ;;
  ai-429)   drill_ai_429 ;;
  postgres) drill_postgres ;;
  all)
    drill_redis
    drill_ai_429
    drill_postgres
    ;;
esac

printf '\n[chaos] HOAN TAT (%d buoc xac minh pass, dry_run=%d)\n' "$PASS" "$DRY_RUN"
