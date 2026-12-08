# Bitcoin Memo Protocol

> **Project status: shelved.** We stopped development because the design uses the recipient's Taproot spending public key for memo encryption. We did not find a practical alternative that keeps spending keys out of the memo protocol while letting someone send an encrypted memo to an ordinary Bitcoin address without prior recipient setup. The prototype remains public for reference and testing. We may revisit the project if a better way to discover a separate memo key emerges.

BMP explored encrypted off-chain Bitcoin payment memos for single-key Taproot wallets using BIP-86. The sender encrypts the memo to the recipient's Taproot address and binds it to a specific transaction output. A relay serves the ciphertext, and the recipient decrypts it locally. The memo adds zero transaction bytes and zero miner fees.

**Prototype scope.** The v1 format, Go client, and PostgreSQL relay passed local integration tests and an independent OpenSSL interoperability check. The reference ECDH implementation is variable-time. Use disposable test keys only. Every v1 memo has an unverified sender. [Test results](PROGRESS.md) · [Security](SECURITY.md)

## Quick start

Run the encryption and decryption demo with Go 1.26 or later.

```sh
go run ./cmd/bmp-poc
```

Start the local relay and its PostgreSQL database with Docker Compose.

```sh
docker compose up -d --build --wait
go run ./cmd/bmp-cli info
```

The demo creates two disposable wallets and binds the memo to a synthetic regtest outpoint. The relay listens at `http://127.0.0.1:8080` and accepts synthetic outpoints by default. Publish and fetch the public test record using the [API walkthrough](examples/API.md).

## Run locally

```powershell
go test ./...
go vet ./...
python -m pip install -r testvectors/requirements.txt
python testvectors/verify.py
$env:BMP_TEST_RELAY = "http://127.0.0.1:8080"
go test -count=1 ./tests -run '^TestRelay$' -v
pwsh -NoProfile -File tests/regtest.ps1
docker compose down
```

Run the relay integration test with the Compose stack started as shown above. The separate regtest script starts Bitcoin Core in Docker and mines an actual Taproot output. The published mnemonic and scalars in `testvectors/v1.json` are public fixtures for testing only.

## Frequently asked questions

### Does a memo change how Bitcoin is sent?

The wallet sends a normal Bitcoin transaction. After it knows the final transaction ID and zero-based recipient output index, it encrypts the memo locally and publishes a separate record to a BMP relay. The memo adds zero on-chain bytes and zero mining fees. If publication fails, an already-broadcast payment can still go through and the wallet can retry the memo separately. If a fee bump replaces the transaction, the sender encrypts a fresh record for the replacement output. [Transaction lifecycle](docs/PROTOCOL.md#transaction-lifecycle)

### What does a relay do? Do relays share their records?

A relay is a server running the BMP API. Any compatible wallet can fetch the encrypted record using the transaction ID and output index. The recipient's wallet decrypts it locally. The relay can see the output reference and ciphertext length. [API examples](examples/API.md) · [Threat model](docs/THREAT_MODEL.md)

The reference relay has no automatic relay-to-relay replication. A sender can publish the same encrypted record to several independent relays. The recipient can query several and display each record once using its record ID. Replication is a possible extension, and operators set their own retention policies. [Relay architecture](docs/RELAY_ARCHITECTURE.md)

### Could I send a private memo to myself, even without a change output?

**Proposed extension.** The relay already accepts multiple encrypted records for the same transaction output. A wallet could encrypt the recipient's memo to the recipient's Taproot key and encrypt a second memo to a separate key derived from its own seed. Both records would use the same transaction ID and recipient output index for lookup. The private copy could contain the same text or a different note. It would require no change output or extra Bitcoin transaction.

An incoming wallet would try its output key. A wallet looking for its own copy would try its private memo key. Each wallet would display the records that pass authenticated decryption and skip the others. An interoperable design should preserve the same public record format with no sender, recipient, or key identifier field. A relay can still see record counts, timing, and network metadata, so publishing private copies would be opt-in.

For a collaborative transaction, such as CoinJoin or PayJoin, participants could each publish a separate private copy using their own key. This works without designating a single sender or relying on a shared multisig spending key. After a restore, a wallet would need the same key derivation, a way to rediscover which transaction outputs to query, and a relay that still holds the records.

The current relay already handles storage and retrieval for multiple records. BMP v1 does not define a private-copy key derivation, recovery scan, or way to recognize a copy as authored by the restoring wallet. Those wallet-side rules and test vectors need to be specified and reviewed before wallets can rely on interoperable private-copy recovery.

#### Example of a recipient memo and private copy

These are illustrative JSON payloads for a future extension. Each would be encrypted separately before publication. The relay would store both ciphertexts under the same transaction output.

**Payload encrypted to the recipient**

```json
{
  "text": "Dinner last night",
  "invoice_ref": "INV-1042"
}
```

**Payload encrypted to the sender's private memo key**

```json
{
  "sent_memo": {
    "text": "Dinner last night",
    "invoice_ref": "INV-1042"
  },
  "private_note": "Reimburse from the trip budget."
}
```

In this test case, the recipient's output key opens the first record and the sender's private memo key opens the second. The sender can see the original memo alongside the private note. The field names shown here are inside the encrypted payloads, so the relay cannot use them to identify the private copy.

### Why does the recipient need Taproot? Does the sender need it too?

BMP v1 targets single-key BIP-86 Taproot receiving addresses, which begin with `bc1p` on mainnet. The address contains the public key BMP needs for encryption. A BIP-84 native SegWit address beginning with `bc1q` contains a public-key hash, so BMP v1 cannot encrypt using that address alone. The sender can fund the payment from their existing Bitcoin balance, including coins held at BIP-84 addresses. A Taproot address alone cannot tell the sender whether the receiving wallet supports BMP or can access the required key. [Address compatibility](docs/ADDRESS_COMPATIBILITY.md)

### Does adding Taproot require a new wallet or library?

A wallet can derive BIP-86 addresses on a separate path from the same recovery phrase. It can offer Taproot-only receiving addresses for new wallets or track BIP-84 and BIP-86 together. Restoring older balances still requires scanning the original address paths. Generating Taproot addresses and signing Taproot payments are already supported by libraries such as Bitcoin Dev Kit. A BMP integration also needs a reviewed ECDH operation using the tweaked output key within the wallet's key-management boundary. Check that operation separately from Taproot address and signing support. [BDK descriptor templates](https://bookofbdk.com/cookbook/keys-descriptors/descriptors/) · [BMP cryptography](docs/CRYPTOGRAPHY.md)

### Where can I test it?

Use **regtest** for repeatable local tests. You can mine blocks on demand, and the reference tests have verified a real Taproot output against Bitcoin Core. Use **Signet** for a public test between devices once both wallets support Taproot and BMP and the relay is configured for Signet. The reference implementation recognizes Signet, and a phone-to-phone Signet flow remains untested here. Use disposable keys and test coins. [Test commands](#run-locally) · [Test results](PROGRESS.md)

### Can a memo contain structured JSON?

The current v1 payload is plain UTF-8 text. A future encrypted payload version could define JSON with a required `text` field and optional fields such as `from`, `sent_at`, `btc_price`, and `invoice_ref`. The encrypted payload's version byte would tell wallets which format to read, so plain text that looks like JSON would still display as written. A wallet that understands the JSON format could display recognized fields, skip unknown optional fields, and show the text as the memo. The proposed JSON format has yet to be specified or implemented. [Payload format](docs/PROTOCOL.md#public-record)

A sender label, timestamp, or price quote would be supplied by the publisher. A price quote should specify the currency, price per BTC, and quote time. The wallet should read the actual amount received from the Bitcoin transaction and show v1 memo senders as unverified. [Sender trust](docs/PROTOCOL.md#sender-trust)

### Would structured JSON be part of a Bitcoin Improvement Proposal?

The recommended scope for the initial BMP proposal is the encrypted record, its binding to a transaction output, and the versioned plain-text payload. A separate, optional BMP extension could define the JSON schema and field meanings once wallets agree on them. The extension could become a follow-on BIP if there is enough interest in cross-wallet adoption. Keeping the schema optional lets wallets implement basic memos while metadata conventions evolve. [BMP proposal draft](docs/BIP_DRAFT.md) · [BIP process](https://github.com/bitcoin/bips/blob/master/bip-0003.md)

### How much text fits, and who set the limit?

BMP v1 allows **1 to 4,096 UTF-8 bytes** of memo text. The protocol sets this cap to keep relay storage, bandwidth, and wallet processing predictable. AES-GCM can encrypt larger payloads, and the Bitcoin transaction does not carry the memo. A future change to the cap would need to be coordinated across wallets and relays. [Cryptographic encoding](docs/CRYPTOGRAPHY.md)

The cap holds 4,096 ASCII characters, including spaces and line breaks. A sample English reimbursement note filled it at about 740 words. UTF-8 characters can take multiple bytes. For example, 🚀🔑📝🏕🎉 use **20 bytes total**, so all five fit in a full ASCII memo after removing 20 ASCII characters. Some emoji sequences take more bytes.

## Relay configuration

| Variable | Default | Purpose |
|---|---|---|
| `BMP_DATABASE_URL` | Required | PostgreSQL DSN. The initial migration runs at startup. |
| `BMP_LISTEN` | `127.0.0.1:8080` | Local HTTP listener. The container sets `0.0.0.0:8080` internally. |
| `BMP_NETWORK` | `regtest` | One of `mainnet`, `testnet3`, `signet`, `regtest`. Use a separate service per network. |
| `BMP_RETENTION_HOURS` | 168 | TTL from first acceptance, 1–8,760 hours. |
| `BMP_MAX_RECORDS` | 10000 | Maximum live records per database, 1–1,000,000. |
| `BMP_REQUESTS_PER_MINUTE` | 120 | Fixed-window limit per direct peer or IPv6 /64, 1–100,000. |
| `BMP_BITCOIN_RPC_URL` | Unset | Bitcoin Core RPC URL. Enable `txindex=1` for historical lookups. |
| `BMP_BITCOIN_RPC_USER`, `BMP_BITCOIN_RPC_PASSWORD` | Unset | Credentials for the configured node. |

Serve remote relays over HTTPS. The reference limiter keys on the direct peer and shares a budget for clients behind a reverse proxy. Use an operator-managed proxy policy for client-level limits and disable access logging of paths and request bodies. Use URL-safe database credentials for the supplied Compose DSN interpolation.

## Implement BMP

- [Protocol and transaction lifecycle](docs/PROTOCOL.md)
- [Cryptography and test vectors](docs/CRYPTOGRAPHY.md)
- [Address compatibility](docs/ADDRESS_COMPATIBILITY.md)
- [Research and prior art](docs/RESEARCH.md)
- [Threat model](docs/THREAT_MODEL.md)
- [Relay architecture](docs/RELAY_ARCHITECTURE.md)
- [OpenAPI 3.1](api/openapi.yaml) and [example API calls](examples/API.md)
- [Wallet integration guide](docs/WALLET_INTEGRATION.md)
- [Unnumbered BIP-style draft](docs/BIP_DRAFT.md)
- [Progress and test results](PROGRESS.md)

Go wallets can use `pkg/crypto` for record creation, validation and local decryption, `pkg/protocol` for API shapes and the sender trust state, and `pkg/client` for relay calls.

License: MIT.
