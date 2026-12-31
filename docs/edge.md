# Short-lived edge challenges

Feedback is off by default. Configure one operator-controlled HTTPS receiver per
site. Example (loopback; requires a certificate trusted by the sender and valid
for the endpoint):

```yaml
edge:
  enabled: true
  webhook: https://127.0.0.1:9443/feedback
  token_env: ARTEXFIGHT_EDGE_TOKEN
  ttl_seconds: 60
  queue_size: 128
```

Set the named environment variable and the receiver's secret to the same
independent random bearer token (e.g. 32 random bytes encoded as hex). Only
the variable **name** goes in YAML. The default name is shown above. Use
32–512 bearer characters (letters, digits, `._~+/-`, optional `=` padding).
The endpoint cannot contain userinfo, query or fragment. No redirects or
environment proxies. Keep the receiver private and redact Authorization in logs.

Only diverted requests produce observations. One worker POSTs JSON with
`Authorization: Bearer <token>` and `Content-Type: application/json`. Delivery
is best effort: two-second timeout, no retries, 2xx success. Queue capacity
is 1–4096, TTL is 1–300 seconds; zero or omitted selects the defaults shown.
Full queues drop new events. Expired queued events are discarded. Shutdown
cancels delivery. `Stats()` reports enabled, queued, sent, failed and dropped.

Example payload (illustrative Unix timestamp):

```json
{"campaign_id":"00112233445566778899aabb","path_category":"admin","asn":64512,"ja4":"t13d1516h2_0123456789ab_abcdef012345","expires_at":1800000000}
```

`campaign_id` is the engine's opaque 24-hex campaign label for correlation.
The sender includes no IP, raw URL, cookie, user agent, request body or other
request contents. Only a trusted immediate proxy may supply `AF-Edge-ASN`
(positive decimal uint32) and `AF-Edge-JA4` (standard three-part JA4 client
fingerprint, validated by `internal/edge/edge.go`). Duplicate, malformed or
untrusted values are omitted. The terminating proxy must remove client-supplied
copies and set these from its own connection metadata. Restrict trusted proxy
ranges to that ingress. ASN and JA4 are shared attributes, not proof of identity.

## Local open-source reference

Run from the repository root:

```sh
go test -count=1 -v ./internal/edge ./examples/edge
```

[`examples/edge/gate_test.go`](../examples/edge/gate_test.go) starts an
ephemeral loopback HTTPS `/feedback` endpoint, an HTTPS Go reverse proxy and a
loopback test origin. It generates disposable secrets, supplies synthetic edge
metadata and verifies rejection of invalid authentication and excessive TTL,
nonmatching traffic, a 401 Basic challenge, successful passage and expiry.
The sender test uses a separate loopback TLS receiver. No external service,
permanent certificate installation or account is required.

[`Gate.Receive` and `Gate.Wrap`](../examples/edge/gate.go) define the matching
contract for a reverse proxy or CDN worker:

1. Authenticate the private POST. Reject invalid events and require
   `now < expires_at <= now + 300` in UTC Unix seconds. Synchronize clocks.
   Missing either attribute means advisory only.
2. Store **(path_category, numeric ASN, case-sensitive JA4)** in a site-local
   table with the supplied absolute expiry. Keep the later expiry on repeats;
   replaying the same event never restarts its TTL. The example caps the table
   at 1,024 keys and rejects overflow with 503.
3. Before cache lookup, derive the category with
   `engine.Route(strings.ToLower(r.URL.Path))` on the same decoded path seen by
   the engine, without query or rewriting. Use the edge's own ASN and JA4.
   Challenge only exact, unexpired three-field matches. The campaign label is
   not a client credential or lookup key. Never widen a missing field to a
   wildcard. Expired or unmatched traffic passes normally.
4. The local demo uses a dedicated origin and consumes Basic credentials
   (`demo` plus the generated password), stripping Authorization before proxying.
   For a CDN, use its managed challenge at that decision point; avoid caching
   challenges or interfering with application authentication.
