# Production rollout and rollback

## Prepare the reverse proxy

- Name an on-call owner who can change edge routing. Save the current edge configuration and rehearse routing directly to the private origin in staging. Keep origin authorization active and disable automatic retries of non-idempotent requests.
- Copy [config.example.yaml](../config.example.yaml) to `config.yaml`. Keep the default `mode: observe` and check for an overriding `AF_MODE` environment variable. Verify `upstream`, including any `UPSTREAM` or `AF_UPSTREAM` override. Keep `dashboard` private. Only add controlled edges that overwrite client headers to `trusted_proxies`; never add the edge to `allowlist`. See [operations](operations.md).
- Record baseline p95 latency, 5xx rates and completion rates for critical workflows. Agree on rollback limits with the application owner before moving traffic.

## Roll out in stages

Use edge routing to send a stable cohort (for example, 5% of users) to a separate shield instance. Apply each mode change by restarting with `-config config.yaml` or recreating Compose with `AF_CONFIG=./config.yaml` in `.env` and `docker compose up -d --force-recreate`. Verify the mode on the private dashboard's `/settings` before routing traffic.

1. **`mode: observe`** — Scoring passes requests through. Sample `data/YYYY-MM-DD.jsonl` across a peak period. Check whether legitimate sessions, including shared-office traffic and automated integrations, reach `thresholds.challenge` (default 40). The dashboard campaign list omits ordinary pass-through sessions.
2. **`mode: challenge`** — Scores at or above the challenge threshold receive HTTP 429 with `Retry-After: 30`, even at higher scores. Check login, submissions and API clients for unexpected retries or failures.
3. **`mode: decoy`** — At the defaults, diversion starts at `thresholds.decoy` (70) and burn at `thresholds.burn` (90). Start with `decoy.tarpit_max_seconds: 0` to disable added delays. Review diverted sessions against application telemetry before enabling delays.

Suggested minimum waits: observe for 7 days, challenge for 48 hours and run the initial decoy cohort for 72 hours. Expand to 25%, 50%, then 100%, monitoring for at least 24 hours at each size. Extend each wait through a representative peak and a full run of critical scheduled jobs. Compare with the control before expanding. Advance only within agreed limits and with no confirmed legitimate challenges or diversions.

## Tune for your site

Run `go test ./tests -run TestSyntheticJourneys -count=1` before rollout. The [fixtures](../tests/fixtures/synthetic-journeys.json) are synthetic, not recorded traffic. They exercise the test shield at default thresholds. Verify your deployed configuration separately in staging.

| Site type | What to check in observe mode | First adjustment |
| --- | --- | --- |
| Storefront | Compare cart, payment and order completion during a promotion. | If legitimate checkout retries cross the challenge threshold, raise it above the observed retry scores. |
| Membership or SaaS | Replay signup, a mistyped password and reset links. Check failed-login signals against successful recoveries. | Review auth sequence weights if normal recovery repeatedly scores high. |
| Documentation or API | Include search indexing, SDK requests and scheduled imports without browser assets. | Review discovery and breadth weights against expected client navigation. |
| Staff portal | Exercise concurrent admin users behind office NAT, including identical browsers. | Verify trusted edge headers first; review sensitive-path weights for routine admin routes. Avoid allowlisting the entire office. |

Change one setting at a time, keep `challenge < decoy < burn`, and restart the observation period after each change. Check that previously confirmed unwanted traffic still reaches the intended threshold before promoting the new settings.

## Roll back

1. On a confirmed false positive or breached limit, route affected traffic directly to the origin **before stopping the shield**. A stopped proxy cannot pass traffic through.
2. Verify critical workflows end to end and confirm latency and errors recover in edge and application metrics. Dashboard origin counts only show forwarding decisions.
3. Preserve the dated logs and `data/key`. Restore the last known-good build and configuration with `mode: observe`, verify `/settings`, and restart the small cohort after resolving the cause.
