# Operator guide

## Network and availability

Terminate HTTPS at your own edge. The public listener serves HTTP. Avoid caching shield responses in front of the proxy. Keep the origin, local decision API and dashboard unreachable from the internet. Compose publishes the dashboard to host loopback; other containers on the same bridge may also reach it. Use a dedicated network and an SSH tunnel for remote viewing.

`trusted_proxies` defaults to empty. Only list the exact addresses of controlled proxies that **overwrite** `X-Real-IP` and `X-Forwarded-Proto`. Requests from trusted proxies require a valid `X-Real-IP`. With [Nginx](../examples/nginx.conf) on the same host, use `trusted_proxies: ["127.0.0.1/32"]` and bind the shield to `127.0.0.1:8080`. Do not allowlist the edge. With Cloudflare, restrict edge ingress to its published ranges and have your edge normalize its verified connecting-IP header before passing traffic to the shield. Never trust forwarded values from direct internet clients.

The decision path recovers from scoring panics before forwarding. A stopped reverse proxy cannot serve requests. The Nginx example uses the origin as a backup on connection errors or timeouts; test failover in staging. Keep the origin's own security controls active. Do not enable retries of non-idempotent submissions. For maintenance, switch the edge to the origin before stopping the shield.

Set `allowlist: ["192.0.2.10/32"]` with your own IP range. For a temporary owner bypass on the HTTPS proxy, configure a random `AF_OWNER_KEY` of at least 32 characters, open `/.well-known/af-owner`, enter the key and click **This was me**. The secure cookie lasts 15 minutes. Keep the deployment key private.

## Owner dashboard

The service checkpoints pseudonymous campaign mappings, scores, recent evidence and synthetic progression every 30 seconds and on graceful shutdown. New diversions also request a checkpoint, throttled to one extra save per five seconds. Keep `data/engine.snapshot` and `data/key` together. A crash can lose work since the last checkpoint. The authenticated snapshot excludes raw requests and resumes long sequences only. If verification fails the service starts with fresh state and issues a capacity/storage warning. To pin the YAML file, set `AF_CONFIG_SHA256` to its lowercase SHA-256 digest in a separately protected environment. A mismatch prevents startup. Environment overrides and external rule files are outside this pin.

The primary registry holds up to 61,000 mappings including aliases. Under pressure, new clients get bounded scoring in 1,024 replacement slots. Collisions lose history, never combine clients. Overflow is not checkpointed. Check `/settings` for overflow and shed work. The service warns on overflow, storage failures and dropped telemetry. Use host resource controls and an independent edge for connection limits; worker bounds are not a hard process memory guarantee. Webhook transports allow public destinations and explicit loopback receivers; private origins remain supported. Link-local and known metadata destinations are denied at dial time.

With a loopback-only listener the dashboard defaults to read-only access. Set a separate random `AF_DASHBOARD_KEY` of 32 or more characters for authenticated management. Other bindings require authentication automatically. If no password is supplied, the service generates `data/dashboard.key` once. Use HTTP Basic username `owner`. With Compose, retrieve the password privately using `docker compose exec shield cat /data/dashboard.key`. Use an SSH tunnel, not public HTTP. The dashboard requires a loopback Host header and is not intended as an internet-facing control plane.

On `/manage`, temporarily allow or revoke one IP address for 15 minutes. These exceptions are held in memory, apply to everyone on that IP and never modify permanent YAML CIDRs. For browser-only **This was me**, set `AF_PUBLIC_URL` to the HTTPS origin of your own shield, for example `https://site.example.org`. The management page issues a single-use form ticket valid for one minute, scoped to that host. Preserve the Host header at the edge. The resulting 15-minute secure cookie bypasses scoring, never application login.

See [optional model controls](llm.md) for the authenticated disable button.

## Alerts and storage

Alerts are off by default. Enable only destinations you control or approve. `alerts.webhook` is a JSON POST destination (use HTTPS); `alerts.email` is a recipient via local SMTP on 127.0.0.1:25, requiring a relay in the same network namespace. `alerts.telegram` is a quoted chat ID; set `TELEGRAM_BOT_TOKEN` separately. Opting in sends campaign metadata to those destinations. Canary reuse has its own worker. `SignalToQueueMS` measures elapsed time to alert processing, not delivery. Alerts and logs are best effort; monitor `Dropped` for queue or write failures.

`data/key` is a random local secret. `data/YYYY-MM-DD.jsonl` records pseudonymous session IDs, keyed path and decoy hashes, route classes, method, status, timestamps, signals, optional synthetic notes and delays. Dated `.acks.jsonl` files record notification transport acknowledgments, not human receipt. Treat these files as sensitive. The dashboard scans the last seven days on demand. Cleanup runs at startup and hourly for files older than eight UTC days. Set disk quotas for high traffic. To purge, stop the service and remove the dated JSONL files. Removing the key also invalidates replay and all markers. `docker compose down -v` deletes the entire Compose data volume, including dashboard credentials and the LLM budget ledger.

Dashboard endpoints: `/weekly` (JSON), `/report` (text, optional `?id=`), `/timeline?id=`, `/replay?id=&n=` and `/settings`. Only diverted campaigns and canary hits appear in the campaign list. Request percentages include pre-detection traffic. Origin counts represent pass-through decisions, not successful application processing.

## Middleware

Use the single binary with `middleware: 127.0.0.1:9091` and a private `listen` address. Use the adapter instead of also proxying the same app. Only use on a trusted host; the decision endpoint accepts client metadata from local callers. HTTP 204 means pass through. Transport failure allows the app to continue.

- Express: Node 20+, `npm install express`, `node examples/express.cjs`.
- FastAPI: `python -m pip install fastapi uvicorn httpx`, then `python -m uvicorn examples.fastapi_app:app`.
- Flask: `python -m pip install flask httpx`, then `python -m flask --app examples.flask_app run`.

These source adapters send selected headers and the route to the local Go engine. They don't send bodies or report downstream status codes. Body markers, owner form submission and status-dependent scoring require the proxy. Use a direct client connection or verified framework peer configuration. To run integration tests with all dependencies installed, add the repository root to `PYTHONPATH` and run `python tests/demo.py ./artexfight --adapters` with local ports 3000 and 9091 free.
