# EventFlow Operations Runbook (EV-197)

Tai lieu truc chien cho War Room va doi van hanh EventFlow trong giai doan chuan bi, mo ban (flash sale), hau mo ban va xu ly su co tu cac canh bao Prometheus ([alerts.yml](../deploy/observability/alerts.yml)) tren [Grafana Tong quan](../deploy/observability/grafana/dashboards/eventflow-overview.json).

---

## Muc luc nhanh

- [1. Quy trinh Dong bang Trien khai (Deploy Freeze: T0 - 2h den T0 + 2h)](#deploy-freeze)
- [2. Checklist Truc chien Pre / During / Post-Sale](#sale-checklist)
- [3. Huong dan Xu ly Canh bao (Alert Playbooks)](#alert-playbooks)
  - [`OversellGuardTriggered`](#oversell)
  - [`AdmitRateStalled`](#admit-stalled)
  - [`AdmitLeaderSplit` / `AdmitNoLeader`](#admit-leader)
  - [`InventoryDrift`](#inventory-drift)
  - [`GeminiRateLimited`](#gemini-429)
  - [`AiDeadLetterQueueNotEmpty` / `AiDeadLetterSpike`](#ai-dlq)
  - [`AiQueueLag`](#ai-lag)
  - [`SemanticCacheDegraded`](#semantic-cache)
  - [`PaymentWebhookLagHigh`](#payment-webhook-lag)
  - [`CircuitBreakerOpen` / `HighLoadShedding`](#load-shedding-circuit)
- [4. Dien tap Chaos Engineering (EV-196)](#chaos-drill)

---

<a id="deploy-freeze"></a>
## 1. Quy trinh Dong bang Trien khai (Deploy Freeze: T0 - 2h den T0 + 2h)

Muc tieu: khong thay doi cau hinh, code, hoac schema DB trong cua so luu luong dinh de tranh pod restart, mat cache/leader lease hoac khoa bang Postgres.

| Moc thoi gian | Trang thai | Hanh dong bat buoc |
|---|---|---|
| **T0 - 24h** | Pre-flight | Chay full CI gate & load test (`make test-load-lib`), pre-warm su kien (`cmd/prewarm`), kiem tra dung luong Postgres/PgBouncer, Redis memory va RabbitMQ disk watermark. |
| **T0 - 2h** | **BAT DAU FREEZE** | Khoa merge PR vao `develop`/`main` va khoa rollout K8s/Docker (chi ngoai le hotfix P0 co Tech Lead + Ops ky duyet). Khoa DDL migration. Xac nhan toan bo `/readyz` deu `200`, `ai_dlq_depth == 0`, `ticketing_inventory_drift == 0`. |
| **T0 - 30m** | War Room | Mo Grafana dashboard `eventflow-overview`, kiem tra `waitingroom_admit_leader == 1` cho tung `event_id` trong `ACTIVE_EVENT_IDS`, kiem tra `ai_degradation_mode == 0`. |
| **T0 .. T0 + 2h** | **TRUC CHIEN (DURING SALE)** | Giu nguyen phien ban dang chay. Chi dung bien phap van hanh an toan: dieu chinh rate/mode bang runtime config/override neu can, hoac theo playbook muc 3. |
| **T0 + 2h** | **GO FREEZE (THAW)** | Chi go freeze khi `waitingroom_queue_depth == 0`, p99 latency quay ve muc nen trong 15 phut lien tuc, va `payment_reconciliation_total{outcome="error"}` bang 0. |

---

<a id="sale-checklist"></a>
## 2. Checklist Truc chien Pre / During / Post-Sale

### Pre-Sale (T0 - 2h -> T0)
- [ ] Tat ca service (`gateway`, `identity`, `event`, `waitingroom`, `ticketing`, `payment`, `notification`, `ai-worker`) tra HTTP 200 cho `/healthz` va `/readyz`.
- [ ] Su kien da duoc duyet (`PUBLISHED` -> `SCHEDULED`), lich mo ban `SaleOpener` da san sang (`event` service log khong bao loi DB).
- [ ] Ton kho Redis va Postgres khop nhau (`abs(ticketing_inventory_drift) == 0`).
- [ ] `ai.dlq` trong (`ai_dlq_depth == 0`) va semantic cache hit ratio >= 0.7 khi da warm FAQ.
- [ ] Khong con deployment nao dang rolling update (`kubectl -n eventflow rollout status deploy --all` hoac `docker compose ps` deu healthy).

### During Sale (T0 -> T0 + 2h)
- [ ] Theo doi `waitingroom_admit_rate` va `waitingroom_queue_depth`: hang cho giam deu, khong dung ve 0 khi con khach.
- [ ] Theo doi `ticketing_hold_duration_seconds` p99 (< 500ms) va `ticketing_db_pool_usage` (< 0.85).
- [ ] Theo doi `ticketing_oversell_guard_rejections_total`: bat buoc bang **0**.
- [ ] Theo doi `http_load_shed_total` va `http_circuit_breaker_state`: neu CB chuyen sang `1 (open)` hoac `http_load_shed_total` tang cao, kiem tra bottleneck o upstream.
- [ ] Theo doi `payment_webhook_lag_seconds`: p99 <= 120s.

### Post-Sale (T0 + 2h+)
- [ ] Xac nhan worker doi soat don treo (`ReconcileStaleOrders`) da quet het cac don `PAYMENT_PENDING` qua 15 phut.
- [ ] Kiem tra `ai.dlq` va replay message hop le neu co job kiem duyet/chat bi tam hoan.
- [ ] Xuat bao cao hau mo ban (`EV-168`): `GET /api/v1/events/{id}/sale-report` (JSON hoac `Accept: text/csv`) de doi chieu doanh thu, so ve ban va luong refund.
- [ ] Ghi lai incident timeline (neu co alert keu) va go Deploy Freeze.

---

<a id="alert-playbooks"></a>
## 3. Huong dan Xu ly Canh bao (Alert Playbooks)

<a id="oversell"></a>
### `OversellGuardTriggered` (Critical)
- **Metric / Nguong:** `increase(ticketing_oversell_guard_rejections_total[1m]) > 0`
- **Y nghia:** Chot chan an toan o tang Postgres da chan mot lenh hold/dat ve vi het ton kho that, nghia la Redis lua script da de lot request do lech ton kho hoac double-decrement.
- **Kiem tra ngay:**
  1. Xem su kien va loai ve nao dang lech trong `ticketing` log (`level=WARN/ERROR`, tim `oversell` hoac `inventory_drift`).
  2. So sanh Postgres vs Redis:
     ```sql
     SELECT ticket_type_id, total_quota, available, reserved FROM ticket_inventory WHERE available < 0 OR reserved < 0;
     ```
- **Xu ly:**
  - Chay lai dong bo ton kho tu Postgres (nguon su that) sang Redis hoac restart `ticketing-worker` reconciliation.
  - Giam tam thoi `admit_rate` neu DB dang tranh chap cao.
- **Xac nhan:** `abs(ticketing_inventory_drift) == 0` va `increase(ticketing_oversell_guard_rejections_total[5m]) == 0`.

<a id="admit-stalled"></a>
### `AdmitRateStalled` (Critical)
- **Metric / Nguong:** `waitingroom_admit_rate == 0 and waitingroom_queue_depth > 0` trong 60s
- **Y nghia:** Van con khach dang xep hang nhung khong ai duoc tha vao mua ve.
- **Kiem tra ngay:**
  1. Kiem tra pod/container `waitingroom-controller` co song va ket noi duoc Redis/ticketing metrics khong.
  2. Kiem tra `waitingroom_admit_leader` va `ticketing_db_pool_usage`.
- **Xu ly:**
  - Neu `waitingroom-controller` bi treo hoac chet: khoi dong lai `waitingroom-controller` (`kubectl -n eventflow rollout restart deploy/eventflow-waitingroom-controller` hoac `docker compose restart waitingroom-controller`).
  - Neu `ticketing_db_pool_usage` >= 0.95 khien controller ha rate ve 0: kiem tra slow query / lock tren Postgres (`pg_stat_activity`), khong tu y tang `ADMIT_MIN_RATE` truoc khi giam tai DB.
- **Xac nhan:** `waitingroom_admit_rate > 0` va `waitingroom_queue_depth` giam dan.

<a id="admit-leader"></a>
### `AdmitLeaderSplit` / `AdmitNoLeader` (Critical)
- **Metric / Nguong:** `sum by (event) (waitingroom_admit_leader) > 1` (Split) hoac `max by (event) (waitingroom_admit_leader) == 0` (No Leader)
- **Kiem tra ngay:**
  1. Kiem tra suc khoe Redis cluster / latency va dong ho he thong.
  2. Kiem tra log cua `waitingroom-controller` ve loi gia han lease (`leader` election) va fencing epoch (`waitingroom_admit_leader_epoch`).
- **Xu ly:**
  - **No Leader:** Restart `waitingroom-controller` neu ket noi Redis bi treo; kiem tra key lease trong Redis TTL co bi ke thu cu giu sau crash khong (doi TTL het han hoac xac minh instance cu da tat truoc khi xoa lock).
  - **Leader Split:** Kiem tra Redis failover / network partition; fencing token ngan duoc ghi de ban ghi cu, nhung can restart instance bi split-brain ngay.
- **Xac nhan:** `sum by (event) (waitingroom_admit_leader) == 1` cho moi su kien dang mo ban.

<a id="inventory-drift"></a>
### `InventoryDrift` (Warning)
- **Metric / Nguong:** `abs(ticketing_inventory_drift) > 0` trong 30s
- **Kiem tra ngay:** Xem log `ticketing-worker` ve chu ky kiem tra drift va `ticketing_inventory_drift_corrected_total`.
- **Xu ly:** Worker co che do tu sua lech; neu drift van giu > 2 phut, kiem tra Redis AOF/RDB hoac ket noi Redis <-> `ticketing-worker`, va xac minh so lieu chuan trong bang `ticket_inventory` Postgres.
- **Xac nhan:** `abs(ticketing_inventory_drift) == 0`.

<a id="gemini-429"></a>
### `GeminiRateLimited` (Warning)
- **Metric / Nguong:** `increase(ai_gemini_429_total[5m]) > 0`
- **Y nghia:** Gemini API tra ma 429; token bucket limiter da bi vuot hoac quota Upstream bi giam dot ngot.
- **Kiem tra ngay:** Xem `ai_degradation_mode` va `ai_permit_denied_total` tren Grafana.
- **Xu ly:**
  - Ha tam thoi nac suy bien AI bang Redis key `ai:degradation:manual_override` ve `CACHE_ONLY` (chi tra cache) hoac `TEMPLATE` (khong goi Gemini) de bao ve luong chinh:
    ```bash
    redis-cli SET ai:degradation:manual_override "CACHE_ONLY" EX 900
    ```
  - Khi quota on dinh tro lai, xoa key `DEL ai:degradation:manual_override`.
- **Xac nhan:** `rate(ai_gemini_429_total[5m]) == 0` va `ai_degradation_mode == 0`.

<a id="ai-dlq"></a>
### `AiDeadLetterQueueNotEmpty` / `AiDeadLetterSpike` (Warning / Critical)
- **Metric / Nguong:** `ai_dlq_depth > 0` (1m) hoac `sum(rate(ai_dead_lettered_total[5m])) * 60 > 10` (5m)
- **Y nghia:** Job AI kiem duyet hoac chatbot bi day vao `ai.dlq` (su kien co the bi ket o `PENDING_REVIEW`).
- **Kiem tra ngay:**
  1. Kiem tra dashboard `DLQ {{queue}}/{{reason}}` (`permanent` vs `exhausted`).
  2. Xem queue `ai.dlq` trong RabbitMQ Management UI hoac `rabbitmqctl list_queues name messages`.
  3. Xem log `ai-worker` va `event` service xem loi schema/4xx hay timeout goi Gemini.
- **Xu ly:**
  - Neu loi `exhausted` do `event` service hoac Gemini gian doan tam thoi: cho `event`/`ai-worker` phuc hoi, sau do replay message tu `ai.dlq` sang queue goc qua RabbitMQ shovel / admin script.
  - Neu loi `permanent` do ban deploy moi: rollback `ai-worker` theo quy trinh P0.
- **Xac nhan:** `ai_dlq_depth == 0` va khong con su kien hop le bi ket o `PENDING_REVIEW`.

<a id="ai-lag"></a>
### `AiQueueLag` (Warning)
- **Metric / Nguong:** `ai_queue_lag_seconds{queue="ai.chat.q"} > 30` trong 2m
- **Kiem tra ngay:** Kiem tra `ai_queue_depth`, `ai_job_duration_seconds`, va `ai_gemini_429_total`.
- **Xu ly:**
  - Tang replica `ai-worker` (neu CPU/quota cho phep) hoac chuyen tam thoi `ai:degradation:manual_override=CACHE_ONLY` de giai toa hang doi.
- **Xac nhan:** `ai_queue_lag_seconds{queue="ai.chat.q"} < 5`.

<a id="semantic-cache"></a>
### `SemanticCacheDegraded` (Warning)
- **Metric / Nguong:** `ai_semantic_cache_hit_ratio < 0.7` trong 5m
- **Kiem tra ngay:** Kiem tra ket noi Redis / Qdrant va ti le cau hoi moi la chua duoc warm.
- **Xu ly:** Chay lai pre-warm FAQ cho su kien sap mo ban va kiem tra nguong similarity cua semantic cache.
- **Xac nhan:** `ai_semantic_cache_hit_ratio >= 0.7`.

<a id="payment-webhook-lag"></a>
### `PaymentWebhookLagHigh` (Warning)
- **Metric / Nguong:** `histogram_quantile(0.99, sum by (le) (rate(payment_webhook_lag_seconds_bucket[5m]))) > 120` trong 2m
- **Y nghia:** Webhook tu VNPay/MoMo/Stripe ve cham hoac bi rot, khien worker doi soat don treo (`EV-153`) phai tu chua tre.
- **Kiem tra ngay:**
  1. Kiem tra `payment_reconciliation_total{outcome}` tren Grafana va log `payment-svc` (`webhook` handler va `reconcileOrdersUC`).
  2. Kiem tra inbox `payment_inbox` co ban ghi bi treo khong:
     ```bash
     curl -sS http://localhost:8085/v1/payments/inbox/stale
     ```
- **Xu ly:**
  - Kich hoat doi soat va replay inbox chu dong neu can:
    ```bash
    curl -sS -X POST http://localhost:8085/internal/reconcile
    curl -sS -X POST http://localhost:8085/v1/payments/inbox/replay
    ```
  - Kiem tra gateway/network ingress chan IP callback tu nha cung cap thanh toan hay khong.
- **Xac nhan:** `payment_webhook_lag_seconds` p99 giam xuong <= 120s va `payment_reconciliation_total{outcome="error"}` khong tang.

<a id="load-shedding-circuit"></a>
### `CircuitBreakerOpen` / `HighLoadShedding` (Critical / Warning)
- **Metric / Nguong:** `max by (service, upstream) (http_circuit_breaker_state) >= 1` (30s) hoac `sum by (service) (rate(http_load_shed_total[1m])) > 5` (1m)
- **Y nghia:** Gateway/service dang mo circuit breaker ngat mach toi upstream loi hoac dang cat bot luu luong `best_effort` de bao ve tinh nang loi (`critical`: checkout, hold, webhook).
- **Kiem tra ngay:**
  1. Xac dinh cap `{{ $labels.service }} -> {{ $labels.upstream }}` dang open hoac `{{ $labels.service }}` dang shed theo `priority` (`best_effort` vs `critical`).
  2. Kiem tra `/readyz`, HTTP 5xx, va p99 latency cua upstream service do.
- **Xu ly:**
  - Giu nguyen co che load shedding de khong sap dây chuyen; tap trung giai quyet bottleneck o upstream (`DB pool`, `Redis`, `admit_rate`).
  - Neu upstream bi overload do burst tu client khong hop le, kiem tra rate limit tai gateway va waitingroom.
- **Xac nhan:** `max(http_circuit_breaker_state) == 0` va `rate(http_load_shed_total[5m]) == 0`.

---

<a id="chaos-drill"></a>
## 4. Dien tap Chaos Engineering (EV-196)

Kiem tra dinh ky kha nang chiu loi cua he thong bang script tu dong [chaos-drill.sh](../deploy/scripts/chaos-drill.sh):

```bash
# Kiem tra nhanh ke hoach dien tap (khong tac dong container)
bash deploy/scripts/chaos-drill.sh --dry-run

# Chay toan bo 3 kich ban tren docker-compose local:
# 1) Redis mat ket noi -> /readyz tra 503, /healthz van 200 -> khoi phuc 200
# 2) AI degradation manual_override=OFF/CACHE_ONLY -> metric cap nhat khong loi
# 3) Postgres tam dung -> /readyz tra 503 tren cac service dung DB, /healthz van 200 -> khoi phuc 200
bash deploy/scripts/chaos-drill.sh --scenario all
```

Tieu chi dat sau moi lan dien tap:
1. Pod/container **khong** bi crash hay kill khi phu thuoc tam mat (`/healthz` giu `200`).
2. Load balancer/K8s duoc bao hieu chinh xac de rut pod mat ket noi khoi traffic (`/readyz` tra `503`).
3. Tat ca service tu phuc hoi `/readyz == 200` trong vong <= 15s sau khi phu thuoc song lai ma khong can khoi dong lai service thu cong.
