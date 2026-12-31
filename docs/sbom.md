# Go release SBOMs

`sh scripts/release.sh TAG` writes a CycloneDX 1.5 JSON file beside each
binary, for example `dist/artexfight-linux-amd64.cdx.json`. The release
workflow signs `SHA256SUMS`, which covers the binaries, their SBOMs and
`NOTICES.txt`. [Verify the downloads](verification.md) before use.

The application version is the release tag. Its SHA-256 covers the exact
binary bytes. `cmd/sbom` reads each executable's embedded Go build information
without running it. `stdlib` uses the embedded Go toolchain version. Libraries
are the linked modules reported by Go, with their versions and `go:sum` values
when available. These `h1:` checksums cover module file trees, not ZIP files.
Replacements identify the effective source and record the original module in
`go:replaces`. Local replacements may lack versions and checksums.

The inventory covers Go binaries only. It excludes container layers, system
packages, build tools and dependencies used only by tests.
