# Production rollout and rollback

## Prepare the reverse proxy

- Name an on-call owner who can change edge routing. Save the current edge configuration and rehearse routing directly to the private origin in staging. Keep origin authorization active and disable automatic retries of non-idempotent requests.
- Copy [config.example.yaml](../config.example.yaml) to `config.yaml`. Explicitly set `mode: observe` (the default is `decoy`). Verify `upstream`, including any `UPSTREAM` or `AF_UPSTREAM` override. Keep `dashboard` private. Only add controlled edges that overwrite client headers to `trusted_proxies`; never add the edge to `allowlist`. See [operations](operations.md).
- Record baseline p95 latency, 5xx rates and completion rates for critical workflows. Agree on rollback limits with the application owner before moving traffic.

## Roll out in stages

Use edge routing to send a stable cohort (for example, 5% of users) to a separate shield instance. Apply each mode change by restarting with `-config config.yaml` or recreating Compose with `AF_CONFIG=./config.yaml` in `.env` and `docker compose up -d --force-recreate`. Verify the mode on the private dashboard's `/settings` before routing traffic.

1. **`mode: observe`** — Scoring passes requests through. Sample `data/YYYY-MM-DD.jsonl` across a peak period. Check whether legitimate sessions, including shared-office traffic and automated integrations, reach `thresholds.challenge` (default 40). The dashboard campaign list omits ordinary pass-through sessions.
2. **`mode: challenge`** — Scores at or above the challenge threshold receive HTTP 429 with `Retry-After: 30`, even at higher scores. Check login, submissions and API clients for unexpected retries or failures.
3. **`mode: decoy`** — At the defaults, diversion starts at `thresholds.decoy` (70) and burn at `thresholds.burn` (90). Start with `decoy.tarpit_max_seconds: 0` to disable added delays. Review diverted sessions against application telemetry before enabling delays.

At each stage, compare the cohort with the control through a representative peak. Advance only within agreed limits and with no confirmed legitimate challenges or diversions. Expand the final cohort to 25%, 50%, then 100%, repeating the checks at each step.

## Roll back

1. On a confirmed false positive or breached limit, route affected traffic directly to the origin **before stopping the shield**. A stopped proxy cannot pass traffic through.
2. Verify critical workflows end to end and confirm latency and errors recover in edge and application metrics. Dashboard origin counts only show forwarding decisions.
3. Preserve the dated logs and `data/key`. Restore the last known-good build and configuration with `mode: observe`, verify `/settings`, and restart the small cohort after resolving the cause.
