# Public reporting

[IC3 PSA](https://www.ic3.gov/PSA/2026/PSA261205) · [IC3 advisory](https://www.ic3.gov/csa/2026/261113.pdf) · [Perplexity](https://perplexity.ai/hub/blog/how-perplexity-defended-against-an-autonomous-ai-attacker) · [Unit 42](https://unit42.paloaltonetworks.com/autonomous-ai-agent-threat-campaigns/) · [CISA](https://www.cisa.gov/news-events/alerts/2026/11/30/defending-against-malicious-use-of-agentic-offensive-frameworks)

[Sequences](../signatures/CHANGELOG.md), windows and weights are local hypotheses. Synthetic tests check matching, not attribution, field coverage or false-positive rates.

## How the reporting maps to observable events

- IC3 describes rapid discovery and API queries. We kept the existing `expansion_after_discovery`, `schema_to_iteration`, `auth_then_mutation` and `repeated_identity_changes` definitions instead of counting equivalent rules twice. A login after a sensitive read is a transition, not evidence a real credential was obtained.
- Perplexity describes extended campaigns and repeated route discovery. `iteration_to_rediscovery` and `long_campaign_auth` match across short windows for up to one hour. `dead_end_revisit` separately checks the same hashed failed path with a changed query after 1–60 minutes. These signals cannot see an agent's internal task graph.
- `ssrf_probe` classifies selected URL query fields up to 4 KiB, including two decoding passes and literal internal destinations. It never performs DNS lookups or network requests and cannot detect DNS rebinding. `account_burst` counts three signup POSTs in ten seconds, not successful creations. The proxy never extracts usernames. `credential_reuse_fast` checks a verified same-campaign synthetic access marker on a login POST within 30 seconds of serving it.
- Unit 42 measured command timing, not HTTP requests. `think_burst_cadence` is a zero-point approximation based on rapid retries after denials separated by a pause. CISA lists framework names; `framework_name` is a zero-point User-Agent label, independent of existing `tooling` weights. Neither signal authorizes a decision.
- Normal onboarding and documentation browsing matter. `auth_flow_circuit` also requires repeated failures. `docs_first_recon` adds four points, keeping a bare three-document walk below the default challenge threshold. Timing and headers cannot establish malicious intent.
