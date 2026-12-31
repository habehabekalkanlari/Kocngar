# Local OpenAPI twin

Set `decoy.openapi_file` to an authorized local OpenAPI 3.x JSON file.
`LoadTwin` reads one regular file (8 MiB maximum), never resolves references
and rejects referenced path items and operations. It indexes 1–10,000
method/path pairs. `Count` reports their total. Schemas, examples, servers
and response bodies do not supply decoy content.

`Match` expects an uppercase HTTP method and a case-sensitive path without
a query. A literal path wins even when its method is absent. Otherwise each
`{parameter}` matches one nonempty segment. A miss returns `("", false)`.
The first applicable rule determines the only value returned on a hit:

1. Final literal `me`, `self`, `whoami` or `profile` (case-insensitive): `identity`.
2. Final parameter: `item`.
3. POST, PUT, PATCH or DELETE: `action`.
4. Other declared operations: `collection`.

Paths are limited to 4,096 bytes and 32 segments. Except for `/`, empty
segments are invalid, as are dot segments, percent escapes, backslashes,
fragments and partial-segment templates. Duplicate route keys, repeated
parameter names and intersecting templates fail loading, even across
methods. Each depth allows 16 distinct arrangements of parameter positions,
including the literal arrangement. Lookup probes these indexed shapes
without scanning the endpoint list. This is structural matching, not full
OpenAPI validation.
