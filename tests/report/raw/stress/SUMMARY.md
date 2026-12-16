# Stress test: k6 spike, stepwise (2026-12-16)

## Setup
- Machine: one Windows 11 laptop running both parts. The compose stack (`ANTIBOT_MODE=shadow`) and the load generator (k6 0.57.0 in Docker, 2 GB memory limit) share the same machine.
- Data: `USERS=6500 bash tests/load/seed-load.sh seed`.
- Command per step:
  `PROFILE=spike JOIN_TARGET=N JOIN_RAMP=5s` with `BASE=http://host.docker.internal:8080`.
- Each step asks for N queue joins in 5 seconds, followed by a 2% late tail for 25 s. Join SLO: p99 < 300 ms.

## Results

| N (requested in 5 s) | Requested rate (/s) | Join attempts made | Dropped by k6 | Join p99 (ms) | Errors | 429 | Thresholds |
|---|---|---|---|---|---|---|---|
| 500  | 100  | 494  | 104  | 31.5  | 0 | 0 | PASS |
| 1000 | 200  | 990  | 207  | 11.6  | 0 | 0 | PASS |
| 2000 | 400  | 1884 | 511  | 18.7  | 0 | 0 | PASS |
| 5000 | 1000 | 4139 | 1850 | 286.8 | 0 | 0 | PASS, p99 just under the 300 ms SLO |

## How to read it
- **"Dropped by k6"** counts arrivals that k6 could not start in time. This is a limit of the load generator: k6 runs in Docker on the same laptop and competes for CPU with the stack.
- **The server handled every join that k6 sent:** 0 errors and no 429.
- **The limit on this one laptop is about 5,000 joins in 5 s.** At that step, join p99 reached 287 ms, close to the 300 ms SLO. Reaching 100,000 joins in 5 s needs separate load-generator machines and a scaled stack (see the report).
- **Oversell check:** after all steps, `seed-load.sh verify` reported PASS. The spike profile only joins and does not buy, so 0 tickets were issued.
