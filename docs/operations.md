# Operator guide

## Network and availability

Terminate HTTPS at your own edge. The public listener serves HTTP. Avoid caching shield responses in front of the proxy. Keep the origin, local decision API and dashboard unreachable from the internet. Compose publishes the dashboard to host loopback; other containers on the same bridge may also reach it. Use a dedicated network and an SSH tunnel for remote viewing.

`trusted_proxies` defaults to empty. Only list the exact addresses of controlled proxies that **overwrite** `X-Real-IP` and `X-Forwarded-Proto`. Requests from trusted proxies require a valid `X-Real-IP`. With [Nginx](../examples/nginx.conf) on the same host, use `trusted_proxies: ["127.0.0.1/32"]` and bind the shield to `127.0.0.1:8080`. Do not allowlist the edge. With Cloudflare, restrict edge ingress to its published ranges and have your edge normalize its verified connecting-IP header before passing traffic to the shield. Never trust forwarded values from direct internet clients.

The decision path recovers from scoring panics before forwarding. A stopped reverse proxy cannot serve requests. The Nginx example uses the origin as a backup on connection errors or timeouts; test failover in staging. Keep the origin's own security controls active. Do not enable retries of non-idempotent submissions. For maintenance, switch the edge to the origin before stopping the shield.

Set `allowlist: ["192.0.2.10/32"]` with your own IP range. For a temporary owner bypass on the HTTPS proxy, configure a random `AF_OWNER_KEY` of at least 32 characters, open `/.well-known/af-owner`, enter the key and click **This was me**. The secure cookie lasts 15 minutes. Keep the deployment key private.

## Alerts and storage

Alerts are off by default. Enable only destinations you control or approve. `alerts.webhook` is a JSON POST destination (use HTTPS); `alerts.email` is a recipient via local SMTP on 127.0.0.1:25, requiring a relay in the same network namespace. `alerts.telegram` is a quoted chat ID; set `TELEGRAM_BOT_TOKEN` separately. Opting in sends campaign metadata to those destinations. Canary reuse has its own worker. `SignalToQueueMS` measures elapsed time to alert processing, not delivery. Alerts and logs are best effort; monitor `Dropped` for queue or write failures.

`data/key` is a random local secret. `data/YYYY-MM-DD.jsonl` records pseudonymous session IDs, keyed path and decoy hashes, route classes, method, status, timestamps, signals and delays. Treat it as sensitive. The dashboard scans daily files for the last seven days on demand. Files older than eight UTC days are pruned on daily file creation, so idle installations need separate cleanup. Set disk quotas for high traffic. To purge, stop the service and remove the dated JSONL files. Removing the key also invalidates replay and all markers. `docker compose down -v` deletes the entire Compose data volume, including the key.

Dashboard endpoints: `/weekly` (JSON), `/report` (text, optional `?id=`), `/timeline?id=`, `/replay?id=&n=` and `/settings`. Only diverted campaigns and canary hits appear in the campaign list. Request percentages include pre-detection traffic. Origin counts represent pass-through decisions, not successful application processing.

## Middleware

Use the single binary with `middleware: 127.0.0.1:9091` and a private `listen` address. Use the adapter instead of also proxying the same app. Only use on a trusted host; the decision endpoint accepts client metadata from local callers. HTTP 204 means pass through. Transport failure allows the app to continue.

- Express: Node 20+, `npm install express`, `node examples/express.cjs`.
- FastAPI: `python -m pip install fastapi uvicorn httpx`, then `python -m uvicorn examples.fastapi_app:app`.
- Flask: `python -m pip install flask httpx`, then `python -m flask --app examples.flask_app run`.

These source adapters send selected headers and the route to the local Go engine. They don't send bodies or report downstream status codes. Body markers, owner form submission and status-dependent scoring require the proxy. Use a direct client connection or verified framework peer configuration. To run integration tests with all dependencies installed, add the repository root to `PYTHONPATH` and run `python tests/demo.py ./artexfight --adapters` with local ports 3000 and 9091 free.
