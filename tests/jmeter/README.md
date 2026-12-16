# JMeter on-sale overload test (Performance Test)

`EventFlow-OnSale.jmx` is the JMeter version of the k6 suite in [`tests/load`](../load/README.md). It proves three things
during an on-sale spike: the waiting room absorbs the opening spike, the sale never oversells, and the AI assistant
never answers HTTP 429. It reuses the k6 approach unchanged: the same seeded identities, HS256 access tokens minted
from `JWT_SECRET` (no login call), the same seed script and the same SQL oversell check.

Deliverables after a run (both folders are wiped at the start of every run):

- `tests/jmeter/EventFlow-OnSale.jmx`: the test plan. View Results Tree is present but **disabled**, and there are no
  other listeners. Results go only to the `.jtl` file.
- `tests/jmeter/results/results.jtl` (plus `results/jmeter.log`)
- `tests/jmeter/report/`: the HTML dashboard (`report/index.html`)

## Prerequisites

- The compose stack, up and migrated, with **anti-bot in shadow mode** (see below):
  `ANTIBOT_MODE=shadow make up && make migrate`
- Apache JMeter 5.5 or later on Java 11 or later, **or** Docker. If `jmeter` is not on PATH,
  the run scripts fall back to `justb4/jmeter:5.5`.
- Bash (Git Bash on Windows) for `tests/load/seed-load.sh`.
- Memory: the scripts set `HEAP="-Xms512m -Xmx1g"` (the container is capped at `--memory 1536m`), so JMeter fits next
  to the compose stack on a machine with 5 to 6 GB of RAM. Do not raise the thread counts much above the `spike`
  profile on a laptop.

## Anti-bot must be in shadow mode

On `develop`, `POST /queue/join` in waitingroom calls antibot-svc (`ANTIBOT_URL`, set in compose) with the join
signals, the IP, the User-Agent and the device id (`services/waitingroom/internal/adapter/http/handler.go`). Compose
starts antibot with `ANTIBOT_MODE=${ANTIBOT_MODE:-enforce}`. Under `enforce`, a block or challenge decision makes join
answer **403**. All JMeter traffic comes from one IP with hundreds of identities, and rule R4-network reads that as an
account farm. The run would then measure the bot filter instead of the sale.

- `ANTIBOT_MODE=shadow`: decisions are computed and recorded, but block and challenge become slow-lane, so join is
  never refused. Use this for load tests.
- `ANTIBOT_MODE=off`: everything is allowed.
- If antibot is down or times out (100 ms), waitingroom fails open. That is not a supported test setting.

```bash
ANTIBOT_MODE=shadow make up            # or: ANTIBOT_MODE=shadow docker compose -f deploy/compose/docker-compose.yml up -d antibot
```

The plan still sends realistic v1 signals (the same shape as `tests/load/lib/signals.js`, deterministic per identity),
so the shadow decisions stay meaningful.

## Seed

The identities are `00000000-0000-4000-9000-{n}` with n = 1..N, as for k6 (device ids `00000000-0000-4000-a000-{n}`). The run scripts write `data/users.csv`
(one `n` per line, read by a CSV Data Set that all thread groups share), so every thread is a distinct, seeded buyer.
Seed **at least** the number of identities the profile uses. Re-seed before every run: `RESET=1` (the default) gives
back the full quota and removes the previous run's holds and queue.

| Profile | spike | wait | checkout | AI | identities | seed with |
|---|---|---|---|---|---|---|
| `smoke` (default) | 20 joins / 5 s | 10 for 60 s | 5 | 5 x 12 questions | 40 | `USERS=50 QUOTA=200 bash tests/load/seed-load.sh` |
| `spike` | 150 joins / 10 s | 30 for 120 s | 10 | 10 x 12 questions | 200 | `USERS=250 QUOTA=200 bash tests/load/seed-load.sh` |

The seed prints `EVENT=... TICKET_TYPE=... QUOTA=...`. The plan finds the ticket type itself (the first tier of
`GET /v1/events/{event}/availability`). Pass `-Jquota=` with the same `QUOTA` you seeded.

## Run

```bash
bash tests/jmeter/run.sh                          # smoke
PROFILE=spike bash tests/jmeter/run.sh            # spike
bash tests/jmeter/run.sh -Jquota=200 -Jduration=90   # extra -J properties are passed through
USE_DOCKER=1 bash tests/jmeter/run.sh             # force the container
```

```powershell
.\tests\jmeter\run.ps1                            # smoke
.\tests\jmeter\run.ps1 -Mode spike
.\tests\jmeter\run.ps1 -Docker
```

Both scripts do the same as this command, after they clean `results/` and `report/`:

```bash
cd tests/jmeter
HEAP="-Xms512m -Xmx1g" jmeter -n -t EventFlow-OnSale.jmx -l results/results.jtl -j results/jmeter.log -e -o report/ \
  -Jbase=http://localhost:8080 -Jevent=22222222-2222-4222-8222-000000000194 -Jusers=20 -Jramp=5 -Jduration=60
```

The Docker alternative (gateway on the host, so `base` is `host.docker.internal`):

```bash
docker run --rm --memory 1536m -e HEAP="-Xms512m -Xmx1g" --add-host=host.docker.internal:host-gateway \
  -v "$PWD/tests/jmeter:/w" -w /w --entrypoint /opt/apache-jmeter-5.5/bin/jmeter justb4/jmeter:5.5 \
  -n -t EventFlow-OnSale.jmx -l results/results.jtl -e -o report -Jbase=http://host.docker.internal:8080
```

`--entrypoint` is needed because the image's own entrypoint sizes the heap from free memory (about 80%).

## Properties (`-J...`)

| Property | Default | Meaning |
|---|---|---|
| `base` | `http://localhost:8080` | gateway. Only localhost, 127.0.0.1, [::1] and host.docker.internal are allowed unless `-Jallow_remote=1` |
| `event` | `22222222-2222-4222-8222-000000000194` | load event created by `seed-load.sh` |
| `ticket_type` | first tier of `/availability` | ticket type to hold |
| `users`, `ramp` | 20, 5 | spike: joins and ramp-up in seconds (also the ramp of the other groups) |
| `duration` | 60 | how long the waiting group polls (seconds) |
| `wait_users`, `checkout_users`, `ai_users` | 10, 5, 5 | thread counts of groups 2 to 4 |
| `ai_questions` | 12 | questions per AI user. More than 10 on purpose, to reach the per-user quota |
| `queue_deadline` | 120 | how long a buyer waits for `ADMITTED` (seconds) |
| `quota` | 200 | seeded quota, used by the tearDown check |
| `jwt_secret` | compose dev secret | must equal the gateway `JWT_SECRET` |
| `users_csv` | `data/users.csv` | identity list |
| `slo_join_ms`, `slo_status_ms`, `slo_checkout_ms` | 300, 150, 800 | Duration Assertions |
| `ai_shed_ok` | `true` | count a gateway 503 shed of the AI route (Low priority) as expected |
| `run_id` | `jm<timestamp>` | part of every Idempotency-Key |

## What the plan does

| Thread group | Flow | Assertions |
|---|---|---|
| 0. setUp | checks the target (refuses non-local targets), runs a **JWT self-test** (the Groovy encoder must reproduce the Go-signed `tests/load/lib/fixtures/access-token.json` byte for byte, otherwise the test stops), `GET /healthz`, finds the ticket type | code 200 |
| 1. Opening spike | `users` threads within `ramp` s: `POST /v1/events/{event}/queue/join` with signals | 200, `queue_token` or `SOLD_OUT`, Duration 300 ms |
| 2. Waiting room | join, then `GET /queue/status` with `X-Queue-Token` and `If-None-Match: <ETag>`. A JSR223 Timer waits what the server asked for (`poll_after_ms` on 200, `X-Poll-After-Ms` on 304, `Retry-After` on 429). Keeps polling after `ADMITTED` (a small queue is admitted within seconds) and stops on EXPIRED or SOLD_OUT, or after `duration`, so the run measures the status endpoint and its `304` path | 200 or 304 (a 429 means the client polled faster than asked and counts as an error), Duration 150 ms |
| 3. Admitted checkout | join, poll until `ADMITTED`, `POST /holds` (`Idempotency-Key: lt-<run>-<sub>-hold`), replay with the same key, `GET /v1/orders/{id}`, `POST /payments` (sandbox, own key) plus replay, `POST /v1/payments/webhook/sandbox?...status=SUCCESS` (a 429 from the per-IP limit is retried after `Retry-After`, up to 5 times), poll the order until `ISSUED` (20 x 1 s) | hold 200 with `hold_id` (409 sold out is relabelled as expected), replay returns the same `hold_id` / `payment_id`, payment 200, Duration 800 ms, a `3.8 checkout verdict: ISSUED` sample per paid buyer |
| 4. AI assistant burst | `ai_questions` x `POST /v1/events/{event}/assistant/messages`, then `GET /v1/assistant/messages/{job_id}` once | **never HTTP 429** (the failure message says whether a gateway limit or something upstream answered it). `202 queued` passes. The per-user quota (10 questions per 15 minutes) is **not** a 429: ai-worker answers `200 {"status":"quota_exceeded"}` with FAQ and CSKH, so that row is labelled `4.1 AI ask (quota_exceeded 200 - expected per-user limit)` in the report. `200 unavailable` (assistant OFF) and a `503 /problems/overloaded` shed are separate rows too |
| 5. tearDown | `holds_ok <= quota`, `idem_mismatch == 0`, `ai_429 == 0` (counters gathered over HTTP) | one sample, failed if an invariant breaks |

All calls go through the gateway with `Authorization: Bearer <token>`, except the sandbox webhook, which is public as
it is for the real provider. Each thread mints its token once with a JSR223 (Groovy) PreProcessor: HMAC-SHA256 over the
same claims, in the same order, as `tests/load/lib/jwt.js` (`role, typ, ver, did, iss, sub, aud, exp, iat, jti`;
`did = 00000000-0000-4000-a000-{n}`: the gateway forwards it as `X-Device-Id`, which must be a UUID (`libs/go/authx/principal.go`). The k6 suite's `ltd-{n}` device id is rejected with 401 on join, so this plan does not copy it; `iss = eventflow-identity`; `aud = [eventflow-api]`).

## Reading the report (`report/index.html`)

Open **Statistics** (on the Dashboard page, the *Statistics* table). There is one row per sample label and a **Total**
row:

- **p95**: the column `95th pct` (ms). `90th pct` and `99th pct` are next to it. Compare `1.1 / 2.1 / 3.0 queue join`
  99th pct with 300 ms and `2.2 / 3.0 queue status` 99th pct with 150 ms.
- **Throughput**: the column `Transactions/s` (per row and in Total). *Charts > Throughput > Transactions Per Second*
  shows it over time. The spike is visible there.
- **Error %**: the column `Error %`. The *Errors* and *Top 5 Errors by sampler* tables give the reasons (assertion
  messages such as `AI path returned HTTP 429 ...`).
- The *APDEX* table and *Charts > Response Times* help when you explain the numbers.

Expected outcome: the `4.1 AI ask (HTTP 429 - SLO BREACH)` row does not exist, `5.1 invariants` has 0% errors,
`3.8 checkout verdict: ISSUED` has 0% errors, and the queue status row shows many `304` answers (cheap polling).

## Verify: no oversell

JMeter sees only HTTP, so the tearDown check is a guard, not proof. The authoritative check is in Postgres. Run it after
the test:

```bash
bash tests/load/seed-load.sh verify      # or: make load-verify
#   PASS <ticket type>: issued=5 open_holds=0 quota=200
```

It fails (exit 1, `OVERSELL`) if `issued + open holds > quota` for any ticket type of the load event. To test the
oversell protection itself, seed a quota smaller than the number of buyers (for example `QUOTA=3` with the smoke
profile and `-Jquota=3`). The extra buyers must get `409 sold out` or `SOLD_OUT`, and `verify` must still PASS.

## Recorded run

`results/` and `report/` hold the smoke run of 2026-12-16 on the local JMeter 5.6.3 (`D:\Tools\apache-jmeter-5.6.3`,
heap 1 GB, compose stack with `ANTIBOT_MODE=shadow`, reseeded with `USERS=50`): 394 samples, 0% errors, overall p95 19 ms /
p99 50 ms. Files: `results/results.jtl`, `results/jmeter.log`,
`results/stats-summary.txt` (per-label n, error %, p95, p99, throughput) and `results/verify.txt` (oversell check).

## Files

- `EventFlow-OnSale.jmx`: test plan (JMeter 5.5+, Groovy JSR223 elements, no listeners enabled)
- `run.sh`, `run.ps1`: clean, write `data/users.csv`, run CLI mode with `-e -o report`, using a local `jmeter` or Docker
- `data/users.csv`: identity numbers (rewritten by the run scripts)
