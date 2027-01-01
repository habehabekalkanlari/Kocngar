# Koçngar

Koçngar, saenel/ArtexFight projesinin fork'udur (MIT).

<p align="center"><img src="docs/logo.png" width="320" alt="Koçngar"></p>

**Autonomous AI Attack Defense and Deception Platform**

Detect. Isolate. Deceive. Learn. Protect.

**They came to hunt. They got trapped.**

![Koçngar: an autonomous attack agent trapped in a red laser cage. Detect. Deceive. Burn.](docs/banner.jpg)

An HTTP reverse proxy for site owners who want to spot automated reconnaissance, divert suspicious sessions into a synthetic application, and see what happened next. Built as a contribution to the global cybersecurity community, free for every organization.

Created by [@saenel](https://github.com/saenel), who reports researching 1,000+ autonomous attack-agent infrastructures. The public packs model behavior associated with ARTEX, Cairn and unknown automation. Their tests use synthetic traffic; the private research corpus is not included.

[Quick start](#quick-start) · [Downloads](#binary-downloads) · [Configuration](#configuration) · [Dashboard](#dashboard-and-alerts) · [Docs](#docs) · [Caution](#caution)

**Free and open source · [MIT License](LICENSE) · Go · Defensive preview**

Anyone can inspect, self-host, modify and redistribute Koçngar, including for commercial use, under the MIT terms. No subscription, license server, cloud account or default telemetry. [Read the source](cmd/artexfight/main.go) · [Review the signatures](signatures/) · [Build it yourself](#build-from-source-and-run-the-isolated-demo) · [Contribute](CONTRIBUTING.md)

![Detect. Deceive. Burn. Behavioral scoring, an adaptive fake world, and burned attacker time and tokens.](docs/three-steps.jpg)

Koçngar sits between your existing site and its visitors. Keep your application, authentication system and WAF. One Go process runs the proxy, risk engine, decoy generator and dashboard. It stores events locally and needs no external database, AI service or frontend build.

> [!CAUTION]
> Only protect sites you own or are authorized to defend. Start with observation on real sites. Active diversion can affect legitimate visitors. Read [Caution](#caution) before changing production traffic.

[Watch the 60-second demo (MP4)](https://github.com/habehabekalkanlari/Kocngar/raw/refs/heads/main/docs/demo.mp4) · [Poster](docs/poster.svg) · [Reproduce the benchmark](docs/benchmark.md) · [Verify releases](docs/verification.md)

![Local demonstration of a simulated campaign crossing the risk thresholds and reusing a canary](docs/demo.gif)

In this six-request simulation, two requests reached the application, one got a challenge, and three went to the decoy. The client reused a synthetic token. **Zero requests reached the application after diversion.** This is a local test, not a field detection rate.

## Quick start

### One command: prebuilt Docker image

**New installations start in `observe`.** Review scores first. To activate challenge, diversion and quarantine, recreate the container with `-e AF_MODE=decoy` before the image name. With Compose, set `AF_MODE=decoy` in `.env` and run `docker compose up -d`. For the standalone binary set `mode: decoy` in YAML. `AF_MODE` overrides YAML. [Rollout and rollback](docs/rollout.md).

For Linux x86-64 containers, including Docker Desktop on Intel/AMD hosts. Run on a test machine with an app reachable on host port 3000. This command binds both ports to loopback for evaluation. No Git, compiler or account is needed.

```sh
docker run -d --name kocngar --restart unless-stopped --add-host host.docker.internal:host-gateway -e UPSTREAM=http://host.docker.internal:3000 -e AF_DASHBOARD=:9090 -p 127.0.0.1:8080:8080 -p 127.0.0.1:9090:9090 -v kocngar-data:/data ghcr.io/habehabekalkanlari/kocngar:v0.4.0-preview.1
```

Open [your site through the shield](http://127.0.0.1:8080) and [the dashboard](http://127.0.0.1:9090). For the dashboard, sign in as `owner` with the password from `docker exec kocngar cat /data/dashboard.key`. Check `docker logs kocngar` if the site doesn't load. Stop and remove the test container with `docker rm -f kocngar`; the named data volume remains. Pick **one** installation method to avoid port conflicts.

**Offline installation:** transfer the [release assets](https://github.com/habehabekalkanlari/Kocngar/releases) and verify `SHA256SUMS`. Run `docker load -i kocngar-image-linux-amd64.tar.gz`, then use the command above with the matching version tag. For ARM machines, use a native [binary](#binary-downloads) or build locally.

### Docker Compose

You need Docker with Compose, Git and an existing application. This example expects the application on port 3000 of the Docker host. It publishes port 8080 in observe mode.

```sh
git clone https://github.com/habehabekalkanlari/Kocngar.git
cd Kocngar
docker compose up -d --build
```

1. Open **[the protected site](http://localhost:8080)**. You should see your existing application.
2. Open **[the local dashboard](http://127.0.0.1:9090)**. Use `owner` and the password from `docker compose exec shield cat /data/dashboard.key`. An empty campaign list is normal.
3. Check `docker compose logs --tail=30 shield` for the mode, origin and dashboard address.

To use another app, create `.env` beside `docker-compose.yml`, set `UPSTREAM=http://host.docker.internal:YOUR_PORT`, then run `docker compose up -d`. On Linux, a service bound only to host loopback may require a private bridge address instead.

When ready, configure your HTTPS edge to send traffic to port 8080 and use the private origin as a backup. See the [Nginx example](examples/nginx.conf) and [trusted proxy instructions](docs/operations.md#network-and-availability) together. Keep the origin private.

<details>
<summary>Minimal Compose example for an existing project</summary>

Add this service alongside an existing service named `app` on the same private network. Set `build` to the path of the checked-out Koçngar repository.

```yaml
services:
  shield:
    build: ./Kocngar
    restart: unless-stopped
    environment:
      UPSTREAM: http://app:3000
      AF_DASHBOARD: ":9090"
    ports:
      - "8080:8080"
      - "127.0.0.1:9090:9090"
    volumes:
      - shield-data:/data
volumes:
  shield-data:
```

Keep the dashboard network isolated. Other containers on the same bridge can reach its internal port.

</details>

### Build your own image

From the cloned repository, build the local image first. The `:local` tag does not require a published Docker Hub image.

```sh
docker build -t kocngar:local .
docker run -d --name kocngar --restart unless-stopped \
  --add-host host.docker.internal:host-gateway \
  -e UPSTREAM=http://host.docker.internal:3000 -e AF_DASHBOARD=:9090 \
  -p 8080:8080 -p 127.0.0.1:9090:9090 \
  -v kocngar-data:/data kocngar:local
```

For an app on the same Docker network, add `--network YOUR_NETWORK` and use its service name, e.g. `UPSTREAM=http://app:3000`. Inside a container, `localhost` refers to that container. For automatic bypass during an outage, put a [failover-capable edge](docs/operations.md#network-and-availability) in front of the shield. DNS alone does not provide request-level failover.

### Binary downloads

Choose your operating system and processor from [GitHub Releases](https://github.com/habehabekalkanlari/Kocngar/releases). Download the binary and `SHA256SUMS`. No Go, Python or Node installation is required to run it.

| System | Intel / AMD 64-bit | ARM 64-bit |
|---|---|---|
| Linux | `kocngar-linux-amd64` | `kocngar-linux-arm64` |
| macOS | `kocngar-darwin-amd64` | `kocngar-darwin-arm64` (Apple Silicon) |
| Windows | `kocngar-windows-amd64.exe` | `kocngar-windows-arm64.exe` |

Compare the file's SHA-256 hash with the matching line in `SHA256SUMS`. Run from a private writable directory. The server defaults to `http://localhost:3000` and creates `data/` in the current directory.

```sh
# Linux example; on macOS use shasum -a 256 and your darwin filename.
sha256sum kocngar-linux-amd64
chmod +x kocngar-linux-amd64
./kocngar-linux-amd64
```

```powershell
# Windows PowerShell
Get-FileHash .\kocngar-windows-amd64.exe -Algorithm SHA256
.\kocngar-windows-amd64.exe
```

### Build from source and run the isolated demo

Go 1.24+; use a currently patched toolchain. The optional demo needs Python 3.10+ and starts its own temporary origin, proxy and dashboard on loopback. It never needs a public target or a real attack agent.

Go 1.24+; use a currently patched toolchain. The optional demo needs Python 3.10+ and starts its own temporary origin, proxy and dashboard on loopback.

```sh
go build -o kocngar ./cmd/artexfight
python tests/demo.py ./kocngar
./kocngar -config config.example.yaml
```

On Windows use `go build ./cmd/artexfight` and `python tests/demo.py kocngar.exe`. Without a config file the binary proxies to `http://localhost:3000`. Run from a private writable directory. To verify the build, run `go test ./...` and `go vet ./...`.

## Configuration

Copy [config.example.yaml](config.example.yaml) to `config.yaml`. For a first production evaluation:

```yaml
upstream: http://localhost:3000
listen: :8080
dashboard: 127.0.0.1:9090
mode: observe
thresholds: {challenge: 40, decoy: 70, burn: 90}
alerts: {webhook: "", email: "", telegram: ""}
decoy: {llm: false, tarpit_max_seconds: 30}
allowlist: []
trusted_proxies: []
```

- **Binary:** append `-config config.yaml` to the start command.
- **Compose:** put `AF_CONFIG=./config.yaml` in `.env` and run `docker compose up -d --force-recreate`. Compose supplies the origin and dashboard through environment variables. `UPSTREAM` overrides `AF_UPSTREAM`, then YAML. `AF_DASHBOARD` overrides `dashboard`.
- **Observe (default):** forward valid application requests and record scores. **Challenge:** return a retry response at the first threshold. **Decoy:** enable all four states below.
- **Allowlist:** use narrow CIDRs for approved probes. **Owner access:** set `AF_OWNER_KEY` to a random secret of at least 32 characters, then visit `/.well-known/af-owner` over HTTPS for a 15-minute bypass.
- **Offline:** leave alerts empty and the optional top-level `llm.enabled` off. Set `tarpit_max_seconds: 0` to disable intentional delays. The legacy `decoy.llm` flag stays `false`.

### Containment and site tuning

Once diverted, a session's POST, PUT, PATCH and DELETE requests receive synthetic verification, pending or failure responses. They cannot send mail, create accounts or charge a card. The dashboard counts shadow writes and shows score evidence, delay occupancy, overflow traffic and advisory anomalies. Configured alerts cover sensitive writes and capacity problems.

Choose an optional `decoy.profile`: `wordpress`, `ecommerce`, `saas`, `rest`, `graphql`, `enterprise`, `cloud` or `custom`. For a [structural twin](docs/twin.md), set `decoy.openapi_file` to an authorized local OpenAPI JSON file. A matched read gets synthetic records shaped by its route category. Real examples, field values and internal route names never become decoy content.

**[Endless Games](docs/endless-games.md)** · *Other honeypots wait. Koçngar plays back, and the agent never wants to leave.*

Set `decoy.endless_games.enabled: true` in an active decoy deployment to offer seven rotating quest families to already-diverted sessions. A local HTTP solver completed 21 levels without reaching the origin. The dashboard shows solves, retries, canary touches and elapsed time. Play is bounded by level, time, response and byte limits.

The [origin policy](docs/origin-policy.md) adds optional API quotas, early challenges and a private prefix that requires a trusted edge authorization decision. It is off by default. Keep authorization and financial approvals in your application, including during failover. The dashboard's **related** link shows [campaign evidence](docs/correlation.md) without merging identities or blocking users by similarity. Cross-instance sharing is opt-in.

[Decoys and limits](docs/decoys.md) · [Scoring and weight tuning](docs/detection.md) · [Local OpenAPI inventory](docs/inventory.md) · [Optional edge feedback](docs/edge.md) · [Release SBOMs](docs/sbom.md)

## Optional LLM Defender Brain

**Everything works without a model.** When enabled, a background worker can add a synthetic release note, prepare one predicted theme and suggest a check to the owner. For example, a backup page might show “The draft lists two backups. The release lists three backups.” Scores, diversion, credentials, links and measured outcomes stay deterministic. A cache miss serves the template immediately.

1. Set `KOCNGAR_LLM_API_KEY` in the service environment or secret manager. Never put a key in YAML. Compose forwards this variable.
2. Add or edit this **top-level** section in `config.yaml`. Choose a model you can access. Only `mode: decoy` can generate requests to the model.

```yaml
llm:
  enabled: true
  provider: openai
  model: gpt-4o-mini
  daily_budget_usd: 5
  campaign_budget_usd: 1
```

3. Restart with `-config config.yaml`, or set `AF_CONFIG=./config.yaml` and run `docker compose up -d --force-recreate`. Check the dashboard for status, calls and budget. **Disable LLM** stops generation on an authenticated dashboard.

Only allowlisted theme names and aggregate signal counts go into model context. No raw requests, user identifiers, origin content or credentials are included in prompts. The selected provider receives its own API authentication. For local processing, use `provider: local` with a loopback model. A missing key, provider failure, invalid response or unavailable budget leaves template responses available.

The $5/day and $1/campaign defaults cap local accounting at the configured token prices. They are not a provider billing guarantee. [Provider setup, price assumptions, privacy, disabling and offline demo](docs/llm.md).

## What happens to a request?

![How Koçngar sits in front of your site: clean traffic passes to the real site, attack agents are diverted into a decoy world. Fail open if Koçngar stops.](docs/architecture.jpg)

```text
Visitor → HTTPS edge → Koçngar → score → existing application
               │                      ├──→ retry challenge
               │                      └──→ isolated synthetic world
               └──→ private origin if the shield is unavailable

                   Local events → dashboard, reports, optional alerts
```

| Default score | Action |
|---|---|
| 0–39 | Pass to the configured origin. |
| 40–69 | Return a 429 retry challenge. |
| 70–89 | Serve synthetic repository, configuration, admin or API content. |
| 90–100 | Increase bounded delays and stream larger synthetic responses in chunks. |

The proxy combines request sequences with recent response status, client headers and a signed session cookie. The [57 versioned behavior sequences](signatures/CHANGELOG.md) include 19 ARTEX-style, 23 Cairn-style and 15 generic patterns. [Public reporting](docs/research.md) informs the hypotheses. A keyed marker links a reused decoy value to the campaign that received it. Only traffic coming back through the shield can trigger that signal. No implants, client-side scripts in decoys, real credential checks on decoy routes or callbacks to visitors.

### What the tests show

| Synthetic journeys | Requests | Diverted | Origin after diversion |
|---|---:|---:|---:|
| ARTEX-style discovery | 112 | 88 (78.6%) | 0 |
| Cairn-style auth probing | 112 | 48 (42.9%) | 0 |
| Normal control | 112 | 0 | No diversion |

Run `go run ./cmd/benchmark` to reproduce the [local benchmark](docs/benchmark.md). Short journeys include traffic before detection. These results do not establish real-world effectiveness.

The [validation suite](tests/validation_test.go) diverted 192/192 scripted campaigns, including unknown clients. It recorded zero origin calls in 576 follow-ups (including 192 writes) and no challenges or diversions in 1,540 normal journeys. These repeat six positive and seven normal patterns. They do not demonstrate a production false-positive rate below 0.1%.

## Dashboard and alerts

![What the owner sees: time burned, decoy share, real-surface requests after detection, and alert speed.](docs/metrics.jpg)

The [dashboard](http://127.0.0.1:9090) refreshes every ten seconds. Each campaign shows the highest score, the number of requests diverted, marker hits and measured waiting time. Select **report** for a readable summary or **timeline** for JSON. The campaign list focuses on diversions and canary hits. Observe-only scores remain in the daily logs.

| Local endpoint | What you get |
|---|---|
| [`/weekly`](http://127.0.0.1:9090/weekly) | Seven-day totals and signals as JSON |
| [`/report`](http://127.0.0.1:9090/report) | Readable weekly report |
| `/timeline?id=CAMPAIGN` | Individual decisions and state changes |
| `/replay?id=CAMPAIGN&n=INDEX` | Verified synthetic response for a completed decoy request |
| [`/settings`](http://127.0.0.1:9090/settings) | Active mode, thresholds and delay cap |
| [`/manage`](http://127.0.0.1:9090/manage) | Authenticated temporary allowlist and browser bypass |
| [`/llm`](http://127.0.0.1:9090/llm) | Model state, calls and budget usage, never the API key |

**Request-hours delayed** sums measured waits. Parallel requests overlap; this cannot establish an agent’s wall-clock time, intentions, private task count, or token spend.

For campaign-start and canary notifications, configure an HTTPS webhook, local SMTP relay or Telegram chat. See [alert setup, retention and purge](docs/operations.md#alerts-and-storage). Notifications are optional and best effort.

## Upgrade and troubleshoot

For the cloned Compose project, update and rebuild from the repository directory:

```sh
git pull --ff-only && docker compose up -d --build
```

For standalone installations, stop the service, replace the verified binary and restart in the same directory. Keep `data/key` and the event files. Save the previous renderer if you need historical replay. Use `-version` to identify a release.

| Symptom | First check |
|---|---|
| 502 or connection refused | Confirm the app is running and reachable **from the container**. Check the origin hostname and port. |
| Dashboard unreachable | Use `127.0.0.1:9090` on the server, or an SSH tunnel. Confirm the dashboard port is published to loopback. |
| Normal visitors get 429s | Switch to `observe`, review the timeline and check trusted proxy settings before adjusting weights. |
| Everyone appears to share an address | Check that the trusted edge overwrites `X-Real-IP`. Never trust arbitrary forwarded headers. |
| Dropped events | Check disk space, write permissions, queue load and notification endpoints. |

## Compared with ArtexPot

| | [ArtexPot](https://github.com/NebuSec/ArtexPot) | Koçngar |
|---|---|---|
| Deployment | Research honeypots | Proxy in front of your site |
| Mechanism | Demonstrates execution in a visiting agent | Server-side decoy responses |
| Content | Seven research scenarios | Campaign-specific synthetic routes and records |
| Evidence | Execution proofs | Timelines, marker reuse and measured waits |
| Startup | Research lab setup | Single Docker command or standalone binary |
| Safety boundary | Controlled research environment | Synthetic data served entirely from the defender's infrastructure |

Independent implementation. The packs combine self-reported client strings with timed sequences that also work when a client supplies no agent name. For example, rapid discovery followed by sensitive-file access scores differently from an isolated documentation visit. These are synthetic detection hypotheses, **not verified attribution to ARTEX or Cairn**. No private research dataset or real incident traces are included.

## Docs

See [KOCNGAR-SPEC.md](KOCNGAR-SPEC.md) for the project goals, acceptance criteria and remaining work.

| Guide | Topics |
|---|---|
| [Architecture](docs/architecture.md) | Traffic flow and isolation boundaries |
| [Operator guide](docs/operations.md) | Docker, Nginx, Cloudflare, failover, owner bypass and data handling |
| [Organization rollout](docs/rollout.md) | Stage, validate and roll back a deployment |
| [Incident triage](docs/triage.md) | Investigate campaign and canary alerts |
| [Detection](docs/detection.md) | Session identity, risk signals and signature tuning |
| [Benchmarks](docs/benchmark.md) | Reproduce simulation, load and latency measurements |
| [Defender Brain](docs/llm.md) | Optional providers, privacy, cost limits and offline fallback |
| [Release verification](docs/verification.md) | Cosign signatures, checksums and immutable image digests |
| [Synthetic world](docs/decoys.md) | Generated content, markers, timing limits and replay |
| [Middleware](docs/operations.md#middleware) | Optional [Express](examples/express.cjs), [FastAPI](examples/fastapi_app.py) and [Flask](examples/flask_app.py) integrations |
| [Signature update feed](https://api.github.com/repos/habehabekalkanlari/Kocngar/commits?path=signatures) | Review pack changes before updating offline |
| [Contributing](CONTRIBUTING.md) | Synthetic fixtures, tests and pack submissions |
| [Security](SECURITY.md) | Private vulnerability reporting |
| [Authorized use](docs/legal.md) | Deployment boundaries and operator responsibilities |

## Caution

> [!CAUTION]
> **Authorized defensive use only.** Deploy only on applications and networks you own or have explicit permission to defend. Confirm that logging, cookies, retention and third-party notifications meet your obligations. Never place real credentials, customer data or internal infrastructure details in decoy content.

- **Availability:** a stopped proxy cannot forward traffic. Configure and test an independent fallback before switching production traffic. A container restart policy alone is insufficient.
- **False positives:** shared IPs, scanners you operate and automated tests can resemble an attack. A marker hit indicates reuse, not who reused it. Validate your sign-in, recovery and checkout journeys.
- **Access:** the loopback binary dashboard defaults to read-only with no login. Non-loopback listeners require a password. Keep management private behind a local tunnel. Protect the data directory and never commit your configuration secrets or logs.
- **Defense in depth:** the shield is not an authentication system, WAF replacement or substitute for patching. Requests can reach the origin before detection.

## License and community

Released under the [MIT License](LICENSE). Keep the copyright and permission notice with copies or substantial portions of the software. [Third-party licenses](licenses/) apply to bundled dependencies.

Open an [issue](https://github.com/habehabekalkanlari/Kocngar/issues) with a synthetic reproduction for usability problems or false positives. Report security issues [privately](https://github.com/habehabekalkanlari/Kocngar/security/advisories/new).
