# Contributing

Use synthetic fixtures. Run `go test ./...`, `go vet ./...` and `gofmt` on changed Go files. Include a normal user journey and a suspicious sequence for scoring changes. Report both missed detections and false positives.

## Signature packs

Use one YAML document per `signatures/*.yaml` file. `version: 1` identifies the schema; `revision: 1.2.0` identifies the current content release. Use a three-part numeric revision for published changes and update [the changelog](signatures/CHANGELOG.md). Use lowercase `agents` substrings and `paths` prefixes. Keep shared `weights` unique across the entire pack set and in 0–100. Keep `canary: 100`.

See [SECURITY.md](SECURITY.md) for private reports.

For a behavioral rule, use a unique name of 1–48 bytes distinct from weight keys, two to six existing signals, a 1–3,600 second limit and a weight from 1 to 100. Rules over 30 seconds persist progress across scoring windows. For example:

```yaml
version: 1
revision: 1.2.0
sequences:
  - name: example_reset_to_iteration
    signals: [reset, iteration]
    seconds: 10
    weight: 5
```

Run `artexfight -check-signatures signatures` on the complete set (40 sequences shipped, 96 maximum). Include synthetic fixtures for a match, a near-miss below enforcement and a normal journey. For overlapping rules, check that all matching names appear and only the largest bonus applies per request.

Describe provenance, evidence limits, likely false positives and [offline rollback](docs/detection.md#updating-rules-offline). Synthetic fixtures demonstrate mechanics, not real-world accuracy. Neither pack names nor User-Agent matches establish attribution. Never submit raw logs, tokens, real targets, executable artifacts or instructions for visiting clients.
