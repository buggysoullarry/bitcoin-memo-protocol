# Wallet integration guide

BMP v1 is an experimental cross-wallet protocol for an optional private memo on a normal Bitcoin payment. The reference code has been tested with disposable keys. Before enabling real funds, complete an independent cryptographic review and implement the secret operations within the wallet's reviewed key-management boundary. The Go prototype uses a non-constant-time ECDH path and should serve as a test oracle with public fixtures.

## Send

1. Check that the destination is a valid Bech32m P2TR address for the selected network and that its x coordinate lifts to an even-Y point. An address alone cannot reveal whether the recipient has a BMP-capable wallet or a single usable output scalar. Offer an optional memo field for eligible addresses with a concise compatibility hint.
2. Limit the memo to 1–4096 UTF-8 bytes when present. Construct, sign and broadcast the payment normally. Keep a local mapping to the intended payment output so repeated destination scripts and reordered outputs are handled correctly.
3. Determine the final display-order txid and zero-based output index from that transaction. Encrypt the memo locally using the public output key, fresh ephemeral scalar, and nonce. Store an encrypted sender copy, the exact record and its per-relay publication status.
4. Publish the same record to configured independent relays. Retry transient failures with backoff. A memo delivery error is a separate UI state from a successful Bitcoin broadcast. If fee bumping replaces the transaction, use the replacement's final txid and payment output index, freshly encrypt from the sender copy and republish.

## Receive

1. Use the wallet's usual incoming transaction detection and owned-output mapping. Select only recognized descriptors capable of BMP decryption. Query configured relays by independently discovered txids or output indexes, paginate, and merge by validated record ID. Keep batches small and consider Tor where supported.
2. Inside the existing wallet boundary, derive the BIP-86 child and BIP-341 tweaked output scalar. Reconstruct and compare the output script with the actual transaction. Validate the record's suite, network, txid, output index, sizes and curve point. Compute raw x ECDH inside that boundary, derive the AEAD key and verify the AES-GCM tag before decoding the memo.
3. Display bounded plain text in transaction details and mark it **Sender unverified**. Treat the content as untrusted. Cache it only in encrypted app storage and keep it out of logs, notifications and analytics by default. Keep chain confirmation and memo delivery states independent.
4. A hardware wallet needs explicit in-device support for the reviewed operation. Watch-only devices may discover ciphertext but cannot decrypt it.

## Restore

After importing the BIP-39 mnemonic, exact passphrase and any account/descriptor metadata, rescan using normal wallet discovery and gap rules. Find historical owned outpoints, fetch from known relays, derive the same output keys and decrypt retained records. Receiver recovery depends on relay availability. Restore the sender's copies from an encrypted application backup if the user opted into one.

## Interoperability checklist

Use the [wire protocol](PROTOCOL.md), [cryptographic encoding](CRYPTOGRAPHY.md), [public vector](../testvectors/v1.json), [address matrix](ADDRESS_COMPATIBILITY.md), [threat model](THREAT_MODEL.md), and [relay contract](../api/openapi.yaml). Run the public vector in the actual iOS and Android stacks, plus both parity cases, wrong network, malformed points, multiple outputs, RBF retries and seed restoration against regtest. Pin suite/version handling and record the OpenAPI contract used by the app. Treat a future authenticated sender extension as a distinct capability requiring review.
