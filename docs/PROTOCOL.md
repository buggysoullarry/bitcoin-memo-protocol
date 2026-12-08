# BMP v1 draft

A BMP record is a transport-independent envelope for a UTF-8 memo bound to a Bitcoin network, finalized transaction ID, and zero-based output index. The sender determines the output from the finalized transaction. The recipient independently obtains the relevant outpoint, output script, and key from wallet state. Transaction discovery and confirmation use the wallet's usual Bitcoin backend.

## Public record

| Field | JSON value | Meaning |
|---|---|---|
| version | Integer 1 | Envelope version |
| suite | Integer 1 | secp256k1 ECDH, HKDF-SHA256, AES-256-GCM |
| network | String | mainnet (0), testnet3 (1), signet (2), regtest (3) |
| txid | 64 lowercase hex characters | Display-order Bitcoin txid, never the wtxid |
| vout | Integer 0–4294967295 | Zero-based output index |
| ephemeral | 66 lowercase hex characters | Valid compressed SEC1 public key with prefix 02 or 03 |
| nonce | 24 lowercase hex characters | Random 12-byte GCM nonce |
| ciphertext | 36–8226 lowercase hex characters, even length | Encrypted payload followed by 16-byte GCM tag |

Send one UTF-8 JSON object with unique field names. JSON key order and whitespace have no effect on cryptography. Send all fields, including a zero vout. Reject unknown versions and suites. The public [cryptographic encoding](CRYPTOGRAPHY.md) defines the byte order, associated data, and deterministic record ID. The ID lives alongside the record in relay responses and is derived locally when publishing.

The separate encrypted payload starts with one byte equal to 01 followed by 1–4096 bytes of well-formed UTF-8. Encode Unicode as supplied. Payload length is in bytes and excludes the version and tag. Other payload versions require an updated specification.

## Sender trust

Every v1 record has sender trust state `unauthenticated`. Valid AEAD establishes integrity relative to a shared secret and the bound outpoint. Anybody who learns the public key can construct an accepted memo. The receiver UI must expose that the sender is unverified. Servers cannot enforce sender authentication in v1.

A future optional proof could use a BIP-322 proof for the precise scriptPubKey of one input's prevout, over a domain-separated challenge including chain, txid, output index, input index, and the full encrypted-envelope digest. A verifier would need separately verified transaction and prevout data, support for that script and proof mode, and strict agreement on canonical challenge bytes. Script satisfiability can prove current control under its own conditions. It can diverge from the authorization path, signer set, or protocol state that authorized the actual spend. Proofs from any one input cannot attribute ownership of other inputs or authorship of an output in PayJoin, CoinJoin, or other collaborative transactions. Multisignature proofs require participation compatible with the script and devices. Existing transaction signatures commit to a transaction digest under their sighash mode, which has no BMP ciphertext commitment. An arbitrary Schnorr signature checks one public key and cannot generally show satisfaction of a prevout script. Keep sender proofs out of interoperable v1 pending review. [BIP-322](https://bips.dev/322/)

## Transaction lifecycle

| Event | Wallet behavior |
|---|---|
| Unconfirmed | Publish after broadcast once the txid and vout are known. Show the transaction's existing pending status. Retry when a validating relay has not observed the transaction. |
| Confirmed | Keep the same record and its local ID. The observed confirmation count comes from the Bitcoin backend. |
| RBF or other replacement | Identify the corresponding output in the replacement by wallet intent, even if its index changes. Encrypt again with fresh randomness and the new outpoint. Keep an encrypted local sender copy for this purpose. Skip republication if the payment output was removed. |
| Reorg | Recompute wallet confirmations. Keep memos tied to their exact outpoints. An identical txid returning to the chain can reuse the existing record. |
| Dropped | Treat the payment as dropped under usual wallet rules. Ciphertext may remain publicly retrievable until relay expiry. |
| Batched | Encrypt separately for each output. Multiple matching scripts still have separate vouts. |
| Duplicates | Deduplicate by record ID, including across relays. Reuse identical encoded field values when retrying. |
| Multiple memos | Distinct IDs may coexist at the same outpoint. There is no authenticated ordering, deletion, or overwrite. |
| Sender recovery | Restore from an encrypted local copy or its opt-in backup. The sender's payment seed alone does not recover the random ephemeral secret. |
| Recipient recovery | Rescan for owned outputs and derive their keys, then fetch retained records. Correct account, index, passphrase, and descriptor information may be necessary. |

One server is scoped to one network. The `/v1/info` endpoint advertises its network. A relay using optional Bitcoin Core validation checks that the output exists and has a valid Taproot public key. This checks neither sender identity nor whether the ciphertext can be decrypted. A relay without Core accepts structurally valid records for its network, including fixtures with synthetic outpoints.
