# Threat model

## Assets, actors, and boundaries

Protect wallet spending keys, memo plaintext, and payment authorization. Public records expose network, outpoint, suite, ciphertext size, ephemeral public key, and nonce. Wallets control keys, transaction discovery, and display. Relays store and serve ciphertext and may use a Bitcoin node for admission, but they are untrusted for confidentiality, authorship, integrity, and availability. Adversaries include relay operators, network observers, malicious publishers, recipients, and anyone with local-device access.

| Threat | Controls and residual risk |
|---|---|
| Relay alters context, ciphertext, or ephemeral point | Strict parsing, point validation, an independent wallet outpoint, and AEAD reject tampering. A relay can omit a record or return an entirely new forged memo. |
| Forged or coercive payment memo | All senders are unverified in v1. Use an explicit trust state. Never execute payment instructions, follow links automatically, or use memo text as authorization. |
| Chosen points and side channels | Validate compressed points on secp256k1 before private operations. The Go proof of concept has non-constant-time ECDH and therefore uses test keys. Production code must review secret-dependent timing, error signals, memory lifetime, and hardware calls under adversarial input. |
| Spending-key compromise or cross-protocol use | The output scalar can spend the corresponding key-path output. A reusable ECDH oracle in the signing boundary expands its attack surface. Keep scalar, shared secret, and any key-tweak logic inside the reviewed boundary. HKDF domain separation prevents accidental key reuse as application AEAD material, but offers no protection if scalar operations leak. |
| Historical plaintext compromise | A later recipient output key or seed compromise enables decryption of retained records for derived outputs. Sender-side local copies can leak independently. The scheme lacks forward secrecy against recipient compromise. |
| IP and wallet clustering | Relays and proxies can observe source IP, queried outpoints, timing and sizes. Batch queries reduce request count but explicitly link the included transactions. Use opt-in Tor and remote DNS through the proxy where appropriate. Separating relay and node providers can reduce combined visibility. |
| Public chain and length leakage | Anyone can correlate public records with transactions and estimate UTF-8 length from ciphertext length. TLS only protects the network hop. BMP does not make Bitcoin transactions anonymous. Padding would need a separately specified payload format. |
| Replay | Outpoint and suite binding stop reuse at another context. Stable IDs deduplicate copies of the same record. A different ciphertext containing the same text is indistinguishable from another memo. Expired records can be republished. |
| Spam, DoS, flooding | Bound body, page, batch, peer rate, active requests, and database capacity. Expire records and allow many IDs per output. Optional Core admission filters invented outputs. Sustained distributed spam can still saturate public capacity and make scanning expensive. No authentication-based admission budget exists in v1. |
| Censorship and data loss | Publish to multiple independent operators. Keep encrypted sender copies locally. Eviction, operator failures, or an incomplete relay set can prevent historical recovery. |
| Untrusted rendering | Treat decrypted messages as plain text. Bound and escape content, handle bidirectional controls safely, and keep plaintext out of previews, logs, and crash reports by default. |
| Custody devices | Support only devices that can perform the reviewed operation inside their signing boundary. A watch-only descriptor cannot decrypt. |

Tor can obscure network origin from a relay and still leaves the lookup visible to it. Downloading an entire public feed would reduce per-query signaling at substantial bandwidth and retention cost. Multi-server PIR or oblivious gateways could decouple some observations under additional trust assumptions and are outside v1. Independent cryptographic and implementation review is required before real key use.
