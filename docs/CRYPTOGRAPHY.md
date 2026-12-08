# BMP v1 cryptography

The suite composes secp256k1 ECDH, HKDF-SHA256 (RFC 5869), and AES-256-GCM. Go uses btcsuite/decred for secp256k1 and Bitcoin key derivation and the Go standard library for HKDF and AEAD. The independent verifier uses Python cryptography and its OpenSSL backend. BMP defines its own composition and context encoding. This suite is not an RFC 9180 HPKE suite. [RFC 5869](https://www.rfc-editor.org/rfc/rfc5869) · [RFC 9180](https://www.rfc-editor.org/rfc/rfc9180)

1. Decode the address as SegWit v1 with Bech32m and a 32-byte program. Validate the program by lifting its x coordinate to the even-Y secp256k1 point. An address may have a valid checksum and an invalid point.
2. Generate a uniform fresh nonzero ephemeral scalar using the operating system's secure randomness. Encode its public point in compressed SEC1 form. Generate an independent 12-byte nonce via the OS CSPRNG. Never reuse the ephemeral scalar and nonce for a new encryption. Retries send the original record.
3. Compute the ECDH shared secret as the 32-byte big-endian x coordinate of the scalar-multiplied point, preserving leading zeros. Validate received SEC1 points before using the spending scalar. secp256k1 has cofactor 1.
4. Form the AAD by concatenating the following byte fields in order.

| Field | Encoding |
|---|---|
| Domain | ASCII `BMP/v1/secp256k1-hkdf-sha256-aes256gcm` followed by a zero byte |
| Version, suite, network | Three unsigned bytes, in that order |
| Txid | 32 bytes decoded from display-order hex, without reversal |
| Output index | Four-byte unsigned big-endian integer |
| Ephemeral public key | 33 decoded bytes, including the parity prefix |
| Nonce | 12 decoded bytes |

5. Run HKDF-SHA256 with the shared x coordinate as IKM, an absent salt (32 zero bytes for extract), `AAD || recipient_x` as info, and 32 output bytes. Encrypt `0x01 || UTF8(memo)` with AES-256-GCM under that key, the supplied nonce, and AAD. Encode the ciphertext with its 16-byte tag appended.
6. Compute record ID as the lowercase hex encoding of SHA256 over `AAD || ciphertext_and_tag`.
7. On receipt, verify expected network and outpoint against wallet state. Select a locally controlled Taproot output key, validate the record, derive the same AEAD key and verify the tag before parsing or displaying plaintext.

## Private-key derivation and parity

BIP-86 uses `m/86'/coin_type'/account'/change/index`, with 0 for mainnet and 1 for the test networks supported here. Apply BIP-39 NFKD normalization and derive the BIP-32 child. If its public point has odd Y, first negate the child scalar modulo the curve order. Compute the BIP-341 tagged TapTweak hash over the 32-byte internal x coordinate for a BIP-86 output with no script tree. Reject tweaks greater than or equal to the curve order. Add the tweak mod the order and fail if the sum is zero. The resulting scalar corresponds to the Taproot output point. For an odd-Y output, the sender's even-Y lift is the negative of the actual point. The shared x coordinate is invariant to this negation. Stacks returning compressed points or a hashed ECDH result by default must explicitly obtain the raw shared x coordinate; libsecp256k1's default ECDH hash is different. [BIP-86](https://bips.dev/86/) · [BIP-340](https://bips.dev/340/) · [BIP-341](https://bips.dev/341/) · [libsecp256k1 ECDH API](https://github.com/bitcoin-core/secp256k1/blob/master/include/secp256k1_ecdh.h)

The public fixture `testvectors/v1.json` includes the recipient test mnemonic, path, address and scalar, ephemeral test scalar, full record, memo, and ID. Reproduce with `BMP_GENERATE_VECTOR=1` and `go test -count=1 ./pkg/crypto -run '^TestVector$'`. Run `python testvectors/verify.py` to independently derive the ECDH secret, regenerate the identical ciphertext and ID, and decrypt it. The Go suite independently checks the published BIP-86 first receiving address. Production wallets should isolate scalar multiplication and secret handling behind their existing wallet key boundary. The reference btcec/decred ECDH path uses non-constant-time point multiplication and is for experiments with disposable keys.
