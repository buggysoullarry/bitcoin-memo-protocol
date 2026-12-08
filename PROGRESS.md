# BMP development progress

## Phase 1 gate

**PASS.** Two fresh wallets completed the address-only encryption/decryption CLI demo. The Go suite verified the BIP-86 mainnet address fixture, seed restoration, both output key parities, internal parity normalization, tweak overflow and cancellation, wrong recipient, invalid addresses and curve points, tampered context and ciphertext, multiple outputs, Unicode, the maximum payload and ciphertext randomness. Python cryptography/OpenSSL regenerated and decrypted the Go vector and reproduced its record ID.

## Prototype results

| Check | Result |
|---|---|
| `go test ./...` and `go vet ./...` | Passed |
| `go run ./cmd/bmp-poc` | Decrypted original memo with generated regtest keys |
| `python testvectors/verify.py` | Independent OpenSSL-backed reproduction passed |
| Docker Compose and PostgreSQL 17 | Local build and startup passed |
| OpenAPI 3.1 and relay CLI | The OpenAPI validator accepted the contract. The CLI published and retrieved the public fixture against the local relay. |
| `BMP_TEST_RELAY` integration | Published and decrypted records, retried a duplicate, fetched two pages, queried two transactions in a batch, checked health and rejected an oversized request |
| `tests/regtest.ps1` | Bitcoin Core 29.0 mined a regtest Taproot output. RPC accepted it, rejected a wrong chain, missing output index and unknown transaction. |

Phases 2–6 have prototype deliverables. The draft fixes one suite and one unauthenticated sender state. Record identity hashes binary protocol fields so JSON key order and relay transport do not affect it. Multi-relay deployment uses operator selection and stable IDs. The PostgreSQL relay caps live records and uses TTL instead of letting the first writer claim an output. Node admission is optional and does not prove sender identity. Reference libraries include btcsuite/decred, go-bip39, Go stdlib, pgx and Python cryptography for independent test vectors. The first migration is embedded and the service ships under MIT.

## Open work before a real-wallet rollout

- Independently review the crypto composition and replace or isolate variable-time spending-key operations in the wallet backend.
- Run the vector in the actual iOS and Android wallet engines. Qualify any hardware-backed key boundary separately.
- Review sender proof design, address coverage for legacy and threshold wallets, relay availability and overload resistance. The draft intentionally assigns every v1 record an unverified sender state.
- Verify continued interop and operational behavior across independent operators before a public pilot. Recheck the provisional name before publication.
