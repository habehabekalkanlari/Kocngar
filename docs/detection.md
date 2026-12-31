# Reading a score

The engine tracks up to 256 distinct hashed paths per 30-second window. Non-diverted scores reset with the window. A diverted identity stays diverted until idle expiry (15 minutes) or restart. Client records are in memory and capped; at capacity new identities pass through. The engine uses the socket IP, User-Agent, language and browser hints. A signed `af_session` cookie can carry a scored session across IP or fingerprint changes. Without continuity, rotation can fragment campaigns. An IP alone never joins two different fingerprints. NAT users with identical fingerprints may still be grouped.

`signatures/generic.yaml` is the source of weights. A new sensitive prefix adds 28, a known tooling substring 18, and the third distinct discovery route adds 24. Other signals cover repeated failed auth, rapid auth routes, changed queries after errors, numeric paths following errors, broad navigation without assets/referrers and fingerprint changes following friction. `hosting` accepts operator-maintained CIDRs for a small auth signal. Query comparison operates on hashes, not individual values. No password comparison or response-body analysis occurs.

`mode: observe` logs scores only; inspect the daily JSONL files for non-diverted sessions. `challenge` caps enforcement at retry responses. `decoy` enables all states. Review sampled sessions in observe mode before lowering thresholds. Allowlist internal probes by narrow CIDR and test shared-network journeys. Always enforce application authorization independently.

## Updating rules

Sequence rules require ordered signals on separate requests within one scoring window. A match scores once per window. The sample packs look for discovery followed by sensitive access within eight seconds, and a rapid auth flow followed by repeated failures within fifteen seconds. Both apply to anonymous clients as well as labeled ones. Test thresholds against normal staff and customer workflows.

The binary embeds all three packs. To use a reviewed snapshot, copy the `.yaml` files from a pinned commit under `signatures/` into a private directory, set `signatures: /path/to/directory` and restart. Mount the directory read-only in Docker. This replaces all embedded rules. Inspect changes before loading; no automatic network updates. Follow [signature history](https://github.com/saenel/ArtexFight/commits/main/signatures/) for updates.
