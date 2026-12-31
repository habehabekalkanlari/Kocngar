# Local diversion benchmark

Run `go run ./cmd/benchmark` from the repository root. The command calls
`proxy.New` in process with `httptest` requests. Its only upstream is a
temporary loopback `httptest` server. There is no target option.

Each scenario runs eight sequential 14-request journeys with distinct synthetic
peer addresses, a generic `Browser` user agent and no cookies. The shield uses
the embedded rules in decoy mode with challenge/decoy/burn thresholds of
40/70/90. The fixtures follow `tests/shield_test.go`:

- **ARTEX-style:** robots, sitemap and API discovery, then `/.git/HEAD` and
  `/.env`. A second simulated peer presents the returned synthetic canary once
  at `/api`. The original peer continues to admin, backup and API routes.
- **Cairn-style:** signup, reset and login pages followed by eleven empty
  login POSTs. The synthetic origin returns 401 for login POSTs.
- **Control:** home, scripts, account pages, shopping, admin pages and a
  payment POST. The origin returns 200 throughout.

## Local run (Go 1.24.0, Windows amd64)

| Scenario | Requests | Origin before | Origin after | Diverted | Challenges | Canary reuse | Wait ms | Diverted elapsed ms |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| ARTEX-style | 112 | 24 | 0 | 88 (78.6%) | 0 | 8/8 | 104 | 229 |
| Cairn-style | 112 | 64 | 0 | 48 (42.9%) | 0 | 0/0 | 84 | 109 |
| Control | 112 | 112 | 0 | 0 (0.0%) | 0 | 0/0 | 0 | 0 |

The origin handler counts actual arrivals. “After” includes the first decoy
or burn response in each journey and every subsequent request, including
canary replay. All control hits fall under “before.” Diversion is decoy and
burn decisions divided by all requests; challenges are counted separately.
Canary reuse counts recognized burn responses with a source over attempted
replays. `0/0` means no replay was attempted.

`Max=2ms` caps the requested delay per response. Wait sums measured event
waits, which truncate each timer interval to whole milliseconds, including
individual streamed chunks. Diverted elapsed sums wall time in `ServeHTTP`
for diverted requests, including rendering and scheduling. Timings vary and
can exceed the requested delay.

The command exits nonzero for control friction, a probe journey without
diversion, any post-diversion origin hit, or a missing or unrecognized canary.
These are fixed synthetic sequences. The labels describe behavior only and
do not establish attribution, real-world detection rates, or production latency.

## Concurrent load

Run `AF_LOAD_TEST=1 go test -v -run 'TestDecoyLoad|TestLatency' -count=1 ./tests` on a quiet machine. CI runs both checks separately. The clean test compares 500 paired loopback requests and fails at an added p95 of 5 ms or more. The load test simultaneously releases 2,000 independent sessions and verifies isolation, 4,000 decoy replies, 200 ordinary checkout POSTs and bounded waits.

A Windows amd64 run with Go 1.26.12 measured 1.00 ms clean added p95, 1.03 ms paired added p95 during the burst and 0.51–0.52 ms in each of three warmed mixed windows. Sampled Go heap peaked at 36.7 MB during staging and burst. The steady-state 5 ms gate is separate from the reported burst. In-process measurements omit front-end network, TLS, disk logs and live model traffic. This is not a production service guarantee.

Run `go test -v -count=1 -run 'TestValidation|TestQuarantine|TestConcurrent' ./tests` for campaign recall and write isolation. Against the v0.2.0-preview.2 baseline, five scripted positive patterns diverted 32/32 each and five normal patterns saw 0/220 impacted each. No follow-up hit the origin in 480 post-diversion requests. The final follow-up now exercises a write. Separate scenarios add 32 discovery campaigns, 440 normal account/docs journeys and a shared-network check. In total, 0 of 576 follow-ups reached the origin, including 192 writes. Fresh identities repeat a small set of scenarios; these are regression checks, not independent field observations.

The release workflow publishes comparison results in its job summary and fails on recall below 95% per family, a historical regression, normal friction or isolation leakage. Crash recovery uses a verified checkpoint and a forced kill. An admitted write may finish after isolation; it is never automatically replayed by the shield.

The Endurance workflow runs platform tests, vulnerability checks and extended fuzzing nightly. Its manual soak option runs six serial four-hour jobs, each on a fresh runner. For continuous testing on one machine use `AF_SOAK_DURATION=24h go test -timeout=25h -count=1 -run '^TestDecoySoak$' ./tests`. A short smoke test does not establish 24-hour stability.
