# Offline OpenAPI inventory

Run `artexfight -inspect-openapi FILE` explicitly with a local OpenAPI 3.x JSON
file. Inspection reads one regular file (up to 8 MiB), makes no network requests
and never affects scoring. It requires a `paths` object and counts up to 10,000
method/path pairs. It never resolves `$ref`; referenced path items and operations
fail inspection. Schemas, callbacks and webhooks are outside the inventory.
This is a structural inspection, not full OpenAPI validation.

The JSON summary reports `endpoints`, `public`, `auth`, `read`, `write` and
`digest`. Operation security overrides root security. Missing security at both
levels, `[]` or an anonymous `{}` alternative means public. Counts describe the
declared policy, not live enforcement. GET, HEAD, OPTIONS and TRACE count as
reads; POST, PUT, PATCH and DELETE count as writes.

Compare `digest` across exports to detect changes even when counts match. It
is SHA-256 over sorted operation records containing the path with template
names replaced by `{}`, method, authentication requirement and read/write class.
Literal route changes matter; ordering, descriptions, scheme names and scopes
do not. No source names or raw values appear in the summary.
