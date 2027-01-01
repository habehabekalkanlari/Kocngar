# Koçngar — developer specification

**They came to hunt. They got trapped.**

Repository: [habehabekalkanlari/Kocngar](https://github.com/habehabekalkanlari/Kocngar) · MIT

This is the product target. The [README](README.md) and [operator guide](docs/operations.md) describe the current preview. A requirement is not a verified result.

## 1. Mission and threat model

Give site owners a free defensive layer between the internet and an existing application. Autonomous clients such as ARTEX, Cairn and successors may coordinate workers, share findings, change fingerprints after friction and retry quickly. Detect suspicious sequences, divert high-risk traffic into isolated synthetic content, and preserve useful evidence. Protect the application, its data, credentials and operator time. Keep existing authentication, WAF and patching controls in place.

## 2. Boundaries

- Deploy only where authorized. No execution on visitors, outbound probing, retaliation, instructions to external agents, or links to third-party targets.
- No real secrets, user records, internal hostnames, request reflections or upstream content in synthetic responses. Keep template generation offline. External notifications require explicit owner configuration.
- Avoid legitimate-user disruption. Provide observation-only rollout, narrow allowlists and a temporary owner bypass. Treat incorrect diversion of a normal journey as a release blocker.
- Preserve traffic during failure. Recover before a forwarding side effect; never replay a possibly completed write. A process outage requires independent routing to a private origin or an application adapter that can continue without the shield. Test this at the deployment boundary.

## 3. Architecture and interfaces

```text
visitor → site edge → Go shield → engine → low risk → application
             │                    ├─ challenge → retry response
             │                    └─ high risk → synthetic world
             └─ shield unavailable → private origin
                    decisions → timeline → reports / alerts / local UI
```

| Component | Responsibility |
|---|---|
| `cmd/artexfight`, `internal/proxy` | HTTP forwarding, trusted edge configuration, routing and bounded delays |
| `internal/engine` | Pseudonymous identity, sequence scoring, response status feedback and expiry |
| `internal/intel`, `signatures/` | Versioned, reviewable rules distributed independently of binary builds |
| `internal/decoy` | Deterministic records, state transitions, canaries and response reconstruction |
| `internal/report`, `internal/dashboard` | Redacted evidence, alerts, seven-day summary and read-only local inspection |
| `adapters/`, `examples/` | Express, FastAPI and Flask integration through the same local engine; Nginx fallback |

Primary delivery is a single Docker container, then a standalone Go binary and framework adapters. See [configuration defaults](config.example.yaml). Support `UPSTREAM` for container setup. Retain `AF_UPSTREAM` for existing deployments. A local dashboard must not be published to the internet.

## 4. Detection

Combine peer IP, client characteristics, session continuity and recent behavior. Avoid attributing an attack from one name or address. A valid deployment-specific marker is a strong signal, not proof of identity. Correlate discovery bursts, sensitive paths, rapid authentication flows, repeated failures, changed parameters after errors, systematic numeric navigation, low asset/referrer diversity and fingerprint changes after friction. Support reviewed network ranges for hosting signals.

Weights live in the signature packs. At defaults, observe below 40, challenge at 40, divert at 70 and apply maximum bounded friction at 90. Modes cap enforcement at observe, challenge or decoy. See [signal definitions](docs/detection.md). Named packs contain self-identification hints and timed behavior hypotheses; stronger attribution requires independently validated, sanitized observations.

## 5. Adaptive world

Select content from the observed route family. Maintain a campaign-local project, synthetic revision history, configuration snapshots, denied admin workflow, tenants, users and orders. Cross-reference records through same-origin links. Model staging and release differences, rotating inert tokens, progress queues, maintenance windows and pagination. Keep a consistent identity within each world and different generated identifiers across campaigns.

Adjust the theme as requests change. Keep delays cancellable and concurrency, page size and streaming duration bounded. Do not run client scripts or contact visitors outside the inbound connection. Record sufficient inputs and a keyed digest to verify the rendered response. See [replay limits](docs/decoys.md).

### Optional Defender Brain

Templates remain the default and immediate fallback. Only after diversion may an explicitly configured provider process synthetic themes and anonymous signal totals. Jobs batch a restricted fictional note, a predicted topic and an owner advisory. The proxy only consumes cached validated output; the model never controls risk, routing, identity or policy. Follow the [provider and cost contract](docs/llm.md) for local and hosted providers, credential handling, hard local reservations, timeout behavior and emergency disable.

## 6. Reporting and privacy

Record each decision, timestamp, route class, score, contributing signals, state, response status, measured delay and marker source. Avoid storing identifiers in clear text, credentials, original headers, bodies and raw query parameters. Provide a documented purge procedure, retention policy and visibility into dropped events. Notify on campaign start and prioritize canary reuse. Support webhook, email and Telegram.

Report seven-day and per-campaign totals: diverted requests, origin decisions before and after detection, canary hits, top signals and summed delay in request-hours. Distinguish alert queue latency from acknowledged delivery. Never report overlapping waits as confirmed attacker wall time, tokens consumed, or planner tasks. A marked link may also be visited by a preview service.

## 7. Acceptance gates and remaining work

| Gate | Evidence required |
|---|---|
| Routing and isolation | Simulated discovery, auth probing, mutation, marker reuse and IP changes; no origin requests after diversion within a tracked campaign |
| Legitimate users | Browse, sign up, sign in, recover access and check out without diversion; supplement synthetic tests with consented, sanitized recorded journeys |
| Performance | Added p95 below 5 ms on documented modest hardware; verify under concurrent representative load as well as local loopback |
| Availability | Inject a scoring failure and stop the shield process; verify continued application access through the configured fallback, including safe write handling |
| Evidence | Verify deterministic response replay, deployment-specific markers, credential redaction, alert delivery and rolling summaries |
| Outcomes | Evaluate a target above 95% diversion on sustained simulated campaigns and under five minutes to received alerts. Publish denominators, exclusions and test conditions |

The preview includes a local demo, synthetic Go tests, framework adapters and a Docker build definition. Production sign-off still requires deployment-specific failover testing, realistic workload and false-positive evaluation, alert delivery checks and reviewed research-derived packs. Track community updates via the [signature history](https://github.com/habehabekalkanlari/Kocngar/commits/main/signatures/). See [contribution guidelines](CONTRIBUTING.md), [disclosure policy](SECURITY.md) and [launch drafts](docs/launch.md).
