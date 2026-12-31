# A synthetic campaign

The most visited theme selects the fallback, with extra weight for marker reuse. A repository points to a manifest and archive. A synthetic configuration links to staging, operations and paginated orders. Each campaign has a stable project name and revision, four synthetic tenants and a deployment queue. The archive and API link back to the manifest. The staging and release versions intentionally differ. Domains use `.invalid`; links stay relative. The admin page lists approval and deployment links, collects no credentials and denies POSTs. Optional [model notes](llm.md) can change display text only.

Tokens rotate every twelve decoy steps and at UTC quarter-hour boundaries. Live verification requires exact token boundaries and a signature for the current or previous quarter hour (15–30 minutes of validity). Replay uses the original epoch. A marker hit may be a link preview or another client; it isn't proof of a person's identity. Detection checks the URI, Authorization, X-Api-Key and small known-length bodies up to 8 KiB without `Expect`. Never put actual secrets in a decoy.

`decoy.profile` selects optional synthetic read schemas: `wordpress`, `ecommerce`, `saas`, `rest`, `graphql`, `enterprise` or `cloud`. These are bounded JSON data sets, not emulators of full products. Diverted POST/PUT/PATCH/DELETE requests use a separate mock. A campaign-wide write counter advances pending, verification, rate-limit and terminal failure states. Timeline metadata records category, verb and step, never the submitted payload. Alerts for auth, reset and checkout are throttled by campaign and category. The challenge tier still responds with 429; observe deliberately forwards legitimate and suspicious traffic alike.

Delays begin only on the second diverted request. At most 128 requests wait concurrently, two per campaign. `decoy.campaign_wait_seconds` sets the rolling one-minute allowance (1–60, default 30); `decoy.tarpit_max_seconds` caps each response (0–30, zero disables delays). Excess requests skip waits. Burn responses can stream up to four chunks. Every eleventh read step returns a retry response. At 256 concurrent full renders, further reads get a lightweight retry. The proxy cannot see visitor inference costs.

## Replay

1. Open `/timeline?id=CAMPAIGN` on the local dashboard.
2. Select a completed entry with `Step > 0`. Count from zero in this snapshot.
3. Fetch `/replay?id=CAMPAIGN&n=INDEX`. Check the event timestamp if the rolling window has changed.

Replay returns the generated status, media type and body as JSON. It verifies the body against a keyed digest. Keep the same deployment key and renderer version. A mismatch returns 409; interrupted responses return 404. This reconstructs generated content, not TCP delivery, browser rendering, or the original headers. Raw user requests are not recorded.
