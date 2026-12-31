# Reading a score

The engine tracks up to 256 distinct hashed paths per 30-second window. After the window, repeated sensitive exposures within two hours and sustained failure patterns can carry up to 75 points, decaying one point every five minutes. A tooling match alone does not accumulate long-term risk. Quarantine expires after 15 idle minutes; client memory expires after six idle hours. The engine uses the socket IP, User-Agent, language and browser hints. A signed `af_session` cookie can carry a scored session across IP or fingerprint changes. Without continuity, rotation can fragment campaigns. An IP alone never joins two different fingerprints. NAT users with identical fingerprints may still be grouped.

`Carry` is the prior score on a request; `Signals` lists current observations and `Evidence` retains up to 24 recent labels. `Cluster` is a keyed group label for a similar ordered workflow, triggering signal and HTTP protocol. It does not merge identities or transfer risk. Only signed marker returns link two synthetic worlds. ArtexFight cannot infer whether the real application issued an arbitrary ID. It uses repeated denied numeric walks, large page jumps, rapid retries and unusual route transitions as indirect evidence. Optional [edge metadata](edge.md) is separate from local scoring.

To tune the site without replacing packs, set a top-level mapping such as `weights: {tooling: 8, burst_retry: 4}`. Only existing signal names are accepted, from 0 to 100; the mandatory canary weight stays fixed. This modifies direct contributions, not sequence bonuses or memory. Review in observe mode, replay your journeys, then explicitly approve a configuration change. The local transition baseline needs at least 50 samples per route, gives one training vote per clean journey per route and flags transitions seen less than 1% of the time. It never changes policy.

`signatures/generic.yaml` is the source of weights. A new sensitive prefix adds 28, a known tooling substring 18, and the third distinct discovery route adds 24. Other signals cover repeated failed auth, rapid auth routes, changed queries after errors, numeric paths following errors, broad navigation without assets/referrers and fingerprint changes following friction. `hosting` accepts operator-maintained CIDRs for a small auth signal. Query comparison operates on hashes, not individual values. No password comparison or response-body analysis occurs.

`mode: observe` logs scores only; inspect the daily JSONL files for non-diverted sessions. `challenge` caps enforcement at retry responses. `decoy` enables all states. Review sampled sessions in observe mode before lowering thresholds. Allowlist internal probes by narrow CIDR and test shared-network journeys. Always enforce application authorization independently.

## Reading sequence matches

The four embedded packs use YAML schema `version: 1`. Their content revision, `1.2.0`, includes 57 sequences:

| Pack | Sequences | Focus |
| --- | ---: | --- |
| `generic.yaml` | 0 | Shared weights, path prefixes and tooling substrings |
| `artex.yaml` | 19 | Discovery, API descriptions, repositories and sensitive paths |
| `cairn.yaml` | 23 | Authentication flows, retries, denials and follow-up requests |
| `autonomous.yaml` | 15 | Cross-group patterns including query edits, numeric paths, broad navigation and fingerprint changes |

Each sequence advances at most one step per request. Signals must arrive in order within `seconds` of the first step. Rules up to 30 seconds also reset with the short scoring window. Longer rules (up to 3,600 seconds) retain their own start time and progress across resets and authenticated checkpoints. Intervening requests are allowed. Each sequence can finish once per window.

The engine reports every completed sequence name but adds **only the largest sequence bonus per request** on top of ordinary signal points, up to a total score of 100. For example, if `repository_to_environment` (18) and `login_to_config` (15) finish together, the bonus is 18. Neither can score again that window. Other sequences can score on later requests.

Neutral inputs such as `repository`, `login` and `error_edit` add no points alone and are omitted from the incident timeline. A match records a pattern, not a complete request trace. These rules are synthetic hypotheses. Pack names do not restrict matching to a named client. Neither the name nor a match establishes attribution, automation, intent or successful access. Legitimate crawlers, staff and users retrying authentication can produce similar patterns.

## Updating rules offline

Updates are manual. The binary uses embedded packs by default and does not fetch updates.

1. Read the [signature changelog](../signatures/CHANGELOG.md). Review the YAML diff from a pinned commit, including weights and timing changes. Copy all four `.yaml` files into a private directory. An external directory **replaces** the embedded set.
2. Run `artexfight -check-signatures DIR` against that directory. This checks the pack format and combined limits, including the 96-sequence cap. It cannot assess detection accuracy.
3. Set `signatures: /path/to/directory` in the YAML config, mount the directory read-only in Docker and restart in `mode: observe`. Review normal and suspicious journeys before enabling enforcement.
4. To roll back, point `signatures` at the previous reviewed directory or remove the setting to restore embedded packs, then restart.
