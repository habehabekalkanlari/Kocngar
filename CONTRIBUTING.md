# Contributing

Use synthetic fixtures. Run `go test ./...`, `go vet ./...` and `gofmt` on changed Go files. Include a normal user journey and a suspicious sequence for scoring changes. Report both missed detections and false positives.

## Signature packs

Add a single version-1 YAML document under `signatures/`. Use lowercase `agents` substrings and `paths` prefixes. Keep shared `weights` unique across the entire pack set and in 0–100. Keep `canary: 100`. Describe the evidence, provenance, anticipated false positives and rollback. Never submit raw logs, tokens, real targets, executable artifacts or instructions for visiting clients. A user-agent match alone is not attribution.

See [SECURITY.md](SECURITY.md) for private reports.
