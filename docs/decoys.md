# A synthetic campaign

The last relevant route selects the fallback theme. A repository points to a manifest and archive. A synthetic configuration links to operations and paginated orders. Each campaign has a stable project name and revision, four synthetic tenants and a deployment queue. The archive and API link back to the manifest. The staging and release versions intentionally differ. Domains use `.invalid`; links stay relative. The admin form accepts an approval reference and always denies POSTs.

Tokens change every twelve decoy steps. Document, email and access markers include a campaign ID, type, index and keyed tag. Old markers still signal reuse. A marker hit may be a link preview or another client; it isn't proof of a person's identity. Detection checks the URI, Authorization, X-Api-Key and small known-length bodies up to 8 KiB without `Expect`. Never put actual secrets in a decoy.

At most 128 requests wait concurrently. Additional requests skip delays. Each delay is bounded by `decoy.tarpit_max_seconds` (0–30), with at most four response chunks. Every eleventh step returns a retry response. The proxy does not estimate inference costs.

## Replay

1. Open `/timeline?id=CAMPAIGN` on the local dashboard.
2. Select a completed entry with `Step > 0`. Count from zero in this snapshot.
3. Fetch `/replay?id=CAMPAIGN&n=INDEX`. Check the event timestamp if the rolling window has changed.

Replay returns the generated status, media type and body as JSON. It verifies the body against a keyed digest. Keep the same deployment key and renderer version. A mismatch returns 409; interrupted responses return 404. This reconstructs generated content, not TCP delivery, browser rendering, or the original headers. Raw user requests are not recorded.
