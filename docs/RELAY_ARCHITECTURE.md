# Relay architecture

| Transport | Complexity and operating cost | Privacy, retention, and interoperability |
|---|---|---|
| Dedicated HTTPS REST | Small client, well-understood HTTP semantics, conventional PostgreSQL deployment. Each operator runs the service and optionally Bitcoin Core. | Clients expose outpoints to the selected relay. Operator-defined retention and multiple implementations are straightforward. |
| Nostr event | Reuses relay infrastructure but needs a defined event kind, tag/query schema and an event signing strategy. Network traffic, event quotas and retention policies vary. | Relay sees the public event metadata. Reusing a Nostr identity would link payments. Existing relays can reject a proposed kind or prune it. |
| Hybrid | Supports two ecosystems at the cost of two adapters and more tests. | Retains each transport's visibility risks, adds correlation between mirrored records, and increases redundancy. |

v1 uses REST and shares a transport-neutral record ID. Operators advertise capabilities at `/v1/info`. Clients discover endpoints from a user-selected or wallet-configured list with independent operators. There is no trusted global registry, token, consensus mechanism, or v1 event kind. If a future Nostr adapter is specified, derive the BMP record ID from the embedded envelope, independent of the Nostr event ID.

Publish identical records to multiple operators. Retrieve and paginate each relay independently, validate entry/outpoint and ID, then merge by ID. An ID cursor is exclusive and sorted lexicographically, and each server may expose a different retained set. New rows can sort before an existing cursor, so restart scans periodically and retain a local seen-ID cache. Record history is not a snapshot. Lost operators may be replaced from other relay copies or an encrypted local sender backup.

Optional replication can initially be operator-controlled pull of known selected outpoints or explicit identical reposting. There is no general v1 feed or server federation protocol. A future replication protocol can preserve canonical record IDs, apply normal admission and finite retention locally, and use scoped inventories and loop prevention. Replication increases exposure of metadata.

Admission can verify the node network and retrieve real P2TR outputs using Core RPC. Historical lookups typically need a synced `txindex`. RBF, unreached peer mempools, and indexing delay can make a valid pending transaction temporarily unavailable. The relay does not revoke previously stored records because the chain changes. A validating relay rechecks availability on duplicate publication. A successful duplicate returns the same ID and does not extend retention while a record is live. There is no first-writer claim on an output and no permanent per-output quota. The bounded global store applies backpressure when full. Sustained saturation remains possible. Publish elsewhere and retry with backoff.

Logs default to structured operational events without outpoints, IP addresses, ciphertext, or plaintext. Keep TLS gateway and node logging consistent with that policy. Monitor aggregate rates, errors, database size and retention without recording wallet query histories.
