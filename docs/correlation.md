# Campaign correlation

Use a zero-value `correlation.Graph`. Call `Observe(d, time.Now())` with engine decisions only: the proxy must already have verified `Source` with `decoy.LiveSource`. The graph takes the 24-character hex issuer before `_`, never the marker payload. It stores only opaque engine IDs, times, route codes and signal bits. It uses no IP, user, request path or header data.

`Related(id)` returns a JSON array of `{id, confidence, reasons}` for distinct peers. Two evidence categories give `medium`, all three give `high`:

- A verified marker from the peer or the same external issuer (latest foreign issuer per campaign).
- Three distinct route categories shared in order, allowing gaps. The engine's first five routes replace the local sketch when available; otherwise observations supply up to five distinct categories. `other` is ignored.
- Two distinct shared signals from a fixed heuristic list: `route_jump`, `parameter_jump`, `denied_walk`, `auth_sequence`, `iteration`, `breadth`, `mutation`, `burst_retry`. Rarity is not estimated from traffic. Marker-derived signals never count again.

These are investigation leads, not identity claims or enforcement inputs. Shared tools and copied markers can produce coincidences. Links are direct, never transitive.

The concurrent in-memory ring holds 512 campaigns, replacing slots cyclically. Each evidence window expires 15 minutes after opening, even with continued activity. Reads ignore expired slots; storage is reused lazily. Observations inspect at most 32 signals and five first routes. Queries compare at most 511 peers and return up to 16, strongest first then by ID. `Stats()` reports `campaigns` (active windows), `capacity` and `ttl_seconds`. Restart clears the graph.

## Optional directory exchange

Create a dedicated local directory accessible only to trusted participating processes. Configure each instance with the same directory and a unique node name matching `[a-z0-9-]{1,32}` at the top level:

```yaml
correlation: {directory: /srv/artex/correlation, node: edge-1}
```

Set `ARTEXFIGHT_CORRELATION_KEY` to the same independent random secret of at least 32 characters on each instance. Omit the configuration to keep correlation local. The shared key authenticates membership, not individual authors: any key holder can sign for any node. Files are authenticated, not encrypted. Use a common service account with private directory permissions and a filesystem supporting atomic replacement.

Every 30 seconds off the request path, `Exchange` replaces `artex-v1-<node>` by renaming a closed temporary file in that directory. Each file contains an HMAC-SHA256 tag binding the version, node and JSON payload, followed by the timestamp and up to 512 local sketches. Peer evidence is never re-exported. Each pass lists at most 64 entries and checks at most 16 peer files of up to 64 KiB each. Remove retired nodes' files; stale files remain on disk and count against the scan budget.

Keep clocks synchronized. Invalid files, snapshots two minutes old or more, and timestamps over five seconds ahead are ignored. A valid snapshot can be replayed within that window. Cached evidence expires at the earlier of snapshot or campaign expiry. `Remote(id)` returns up to 16 matches with `node`, `id`, `confidence` and `reasons` using the local comparison rules. Results are advisory only and never change scoring or enforcement.
