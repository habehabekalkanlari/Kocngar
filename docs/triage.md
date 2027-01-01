# Site-owner triage

## After a canary alert

1. Save the alert and relevant `data/YYYY-MM-DD.jsonl` entries privately. A nonempty `Source` means a request contained a verified decoy marker. Following a synthetic link can trigger it. It does **not** prove a breach.
2. On the private dashboard, open `/report?id=<ID>` or `/timeline?id=<ID>` for the request's pseudonymous `ID`. `Source` has the form `<issuing ID>_<kind>_<number>`. Look up the issuing ID too if it differs.
3. Compare UTC `At`, `Method`, and `Route` (a category) with edge, application and sign-in logs. Check for authorized scans and unexpected successful access or changes. If you confirm unauthorized activity, preserve evidence, revoke affected sessions or credentials and follow your incident plan.

## Read the evidence

- `Signals` lists matches on this request. `tooling` matches a user-agent pattern, `sensitive` a configured path, `iteration` repeated query changes after errors, and `exploration` a new path after diversion. `Score` is a running score, not a probability.
- `State` shows the decision: `observe` passes through, `challenge` returns 429, and `decoy` or `burn` serves synthetic content. Check `State` before interpreting `Status`: a decoy 200 says nothing about origin access. `Start` marks first diversion; `WaitMS` records imposed waiting.
- The seven-day report counts signal occurrences, not people. Only campaigns with diversions or canary hits are listed. Diversion percentages include earlier requests. “Origin after detection” counts pass-through events logged after diversion for that ID, not confirmed application successes.

## Recover from a false positive

For your own browser, use `/.well-known/koc-owner` over HTTPS with the configured `AF_OWNER_KEY` and select **This was me** for a 15-minute bypass. For affected visitors, review the triggering sequence and check [proxy settings](operations.md) for shared client addresses. If needed, switch to `mode: observe`, restart, and retest the legitimate workflow. Narrow any allowlist to verified client addresses; never allowlist the shared edge. Restore enforcement and verify the workflow again.
