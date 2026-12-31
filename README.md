# ArtexFight

**They came to hunt. They got trapped.**

An HTTP reverse proxy for site owners who want to spot automated reconnaissance, divert suspicious sessions into a synthetic application, and see what happened next.

**Defensive preview · MIT · Go · Offline templates**

Deploy only on sites you own or are authorized to defend.

![Local demonstration of a simulated campaign crossing the risk thresholds and reusing a canary](docs/demo.gif)

In this six-request simulation, two requests reached the application, one got a challenge, and three went to the decoy. The client reused a synthetic token. **Zero requests reached the application after diversion.** This is a local test, not a field detection rate.

## 60-second setup

With Docker Compose and a site reachable from the container at `host.docker.internal:3000`:

```sh
git clone https://github.com/saenel/ArtexFight.git
cd ArtexFight
docker compose up -d --build
```

Visit `http://localhost:8080` for the protected site and `http://127.0.0.1:9090` for the read-only dashboard. Set `AF_UPSTREAM` in `.env` to change the Docker origin. Keep the origin private. On Linux, a service bound only to host loopback may require a private bridge address instead.

**Before sending real traffic**, start in `mode: observe` to evaluate your own traffic. For Compose, copy `config.example.yaml` to `config.yaml` and change the settings mount to `./config.yaml:/settings.yaml:ro`. The example defaults to active diversion. Keep the dashboard on a trusted network; it has no login.

### Single binary or isolated demo

Go 1.24+; use a currently patched toolchain. The optional demo needs Python 3.10+ and starts its own temporary origin, proxy and dashboard on loopback.

```sh
go build -o artexfight ./cmd/artexfight
python tests/demo.py ./artexfight
./artexfight -config config.example.yaml
```

On Windows use `go build ./cmd/artexfight` and `python tests/demo.py artexfight.exe`. Without a config file the binary proxies to `http://localhost:3000`. Run from a private writable directory. To verify the build, run `go test ./...` and `go vet ./...`.

## What happens to a request?

| Default score | Action |
|---|---|
| 0–39 | Pass to the configured origin. |
| 40–69 | Return a 429 retry challenge. |
| 70–89 | Serve synthetic repository, configuration, admin or API content. |
| 90–100 | Increase bounded delays and stream larger synthetic responses in chunks. |

The proxy combines request sequences with recent response status, client headers and a signed session cookie. A keyed marker links a reused decoy value to the campaign that received it. Only traffic coming back through the shield can trigger that signal. No implants, client-side scripts, real credential checks or callbacks to visitors.

The dashboard shows seven-day totals, signals, campaign timelines and reports. **Request-hours delayed** sums measured waits. Parallel requests overlap; this cannot establish an agent’s wall-clock time, intentions, private task count, or token spend.

## Compared with ArtexPot

| | [ArtexPot](https://github.com/NebuSec/ArtexPot) | ArtexFight |
|---|---|---|
| Deployment | Research honeypots | Proxy in front of your site |
| Mechanism | Demonstrates execution in a visiting agent | Server-side decoy responses |
| Content | Seven research scenarios | Campaign-specific synthetic routes and records |
| Evidence | Execution proofs | Timelines, marker reuse and measured waits |

Independent implementation. The named packs currently match self-reported client strings. The shared behavioral rules are heuristics, not verified attribution to ARTEX or Cairn. No private research dataset or real incident traces are included.

## Operations

- [Architecture](docs/architecture.md) · [Detection and signature tuning](docs/detection.md) · [Decoys and replay](docs/decoys.md)
- [Deployment, adapters, alerts, privacy and failover](docs/operations.md) · [Authorized use](docs/legal.md)
- [Signature update feed](https://api.github.com/repos/saenel/ArtexFight/commits?path=signatures) · [Contributing](CONTRIBUTING.md) · [Security](SECURITY.md)

**Preview limits:** false positives are possible, especially behind shared proxies. The shield is not an authentication system or replacement for patching. There is no hosted model, fleet-wide state, TLS fingerprinting, automatic ASN lookup or guaranteed failover from a single process. See the operations guide before deploying.
