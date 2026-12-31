# Signature changelog

## Revision 1.1.0 — schema 1

- Expanded from 2 to 40 ordered sequences. `artex.yaml` contains 15 discovery and exposure patterns, `cairn.yaml` contains 15 authentication and follow-up patterns, and `autonomous.yaml` adds 10 cross-group patterns.
- Added 12 zero-point sequence inputs in `generic.yaml` for navigation, authentication and query changes after errors.
- Raised the combined limit from 32 to 96 sequences. All simultaneous matches are reported; only the largest sequence bonus applies per request.

These are synthetic hypotheses. The counts describe rules, not observed incidents or measured coverage. Pack names do not establish client identity. Review the complete set manually and follow the [offline update and rollback steps](../docs/detection.md#updating-rules-offline).
