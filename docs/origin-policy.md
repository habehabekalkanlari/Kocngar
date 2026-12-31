# Origin policy

Opt in with these fields in the origin policy configuration:

```yaml
origin_policy:
  enabled: true
  api_per_minute: 120
  challenge_score: 25
  private_prefix: /private
```

Only `enabled: true` activates checks. The other values shown are defaults
for omitted or zero values. Use a positive quota and a score from 1 to 100.
Set the score below the engine challenge threshold for earlier intervention.

In active mode, call `Check` before forwarding every `observe` decision,
including owner and allowlist bypasses. Skip it in observe-only mode.
Pass `r.URL.Path` (decoded once, without query). Prefixes match whole
segments, case-insensitively, including the prefix itself. `/` covers all paths.
Ambiguous paths return 403, including dot segments, duplicate slashes,
backslashes, residual escapes, matrix parameters and ASCII whitespace.
Ensure the origin uses compatible routing; protect aliases and rewrites there.

1. **Private access:** 403 unless a trusted upstream authenticated the caller
   and authorized this specific request. The proxy must verify the immediate
   socket peer before accepting `AF-Authorized: 1`, strip the header and pass
   only the verified boolean. The upstream must remove client-supplied copies.
   Cookies, owner status and low risk never satisfy this requirement.
2. **API quota:** `/api` shares one fixed UTC-minute quota per engine ID
   across all descendants. Missing IDs share a bucket. Each process retains
   only ID digests and counts for up to 16,384 IDs; over-quota requests receive
   429 until rollover. At capacity a warning is logged and untracked IDs skip
   only the quota check. Restart resets counters.
3. **Risk challenge:** `/account`, `/accounts`, `/admin`, `/login`, `/signup`,
   `/register`, `/reset`, `/wp-admin` and their `/api` equivalents return
   403 at or above the threshold only with evidence from at least two
   families: authentication abuse, enumeration, retry variation, canary
   reuse, or SSRF probing. Repeated labels, tooling and score alone do not
   qualify. The response is a denial, not an authentication flow.

A pass means continue to application checks. Always enforce authentication,
resource permissions and transaction approval in the application. Never
authorize payments, transfers or other financial actions from risk scores
or a policy pass.
