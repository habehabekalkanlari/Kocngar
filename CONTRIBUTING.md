# Contributing

Use synthetic fixtures. Run `go test ./...`, `go vet ./...` and `gofmt` on changed Go files. Include a normal user journey and a suspicious sequence for scoring changes. Report both missed detections and false positives.

## Signature packs

Add a single version-1 YAML document under `signatures/`. Use lowercase `agents` substrings and `paths` prefixes. Keep shared `weights` unique across the entire pack set and in 0–100. Keep `canary: 100`. Describe the evidence, provenance, anticipated false positives and rollback. Never submit raw logs, tokens, real targets, executable artifacts or instructions for visiting clients. A user-agent match alone is not attribution.

See [SECURITY.md](SECURITY.md) for private reports.

For a behavioral rule, use a unique name, two to six existing signals, a one-to-thirty second limit and a weight from 1 to 100. For example:

```yaml
version: 1
sequences:
  - name: example_repeated_iteration
    signals: [iteration, iteration]
    seconds: 10
    weight: 5
```

The loader accepts at most 32 sequences. Include an anonymized positive fixture and a near-miss that must stay below enforcement. Describe any attribution as a hypothesis unless you have independent evidence.
