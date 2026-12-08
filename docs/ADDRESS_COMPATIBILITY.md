# Address compatibility

| Destination or wallet type | Address-only memo in BMP v1 | Conditions and alternatives |
|---|---|---|
| P2TR single-key BIP-86 | Supported by the reference implementation | Receiver needs the correctly tweaked output scalar or an in-boundary ECDH operation. |
| P2TR with script tree | Conditional at the cryptographic level | An ordinary key-path owner may have the scalar after applying its actual tree tweak. A script-only NUMS internal key has no known secret. Address syntax cannot tell senders which case applies. |
| P2TR aggregate/MuSig or threshold | Unsupported by the reference wallet | The aggregate scalar may never exist in one place. Any multiparty ECDH construction would require its own threat analysis and implementation. |
| P2PKH | Unsupported | A historical spend may reveal a SEC1 public key. Validate the point and recompute HASH160 of that exact serialized key, then compare with the destination payload. Fresh addresses lack this discovery path. |
| P2WPKH | Unsupported | A spent witness can reveal the compressed key. Recompute HASH160 of the compressed bytes and compare with the witness program. |
| P2SH | Unsupported | The address commits to a redeem script. For an intentional single-key wrapped P2WPKH extension, check both the redeem script hash and the verified inner key hash. Arbitrary redeem scripts confer no unambiguous memo key. |
| P2WSH | Unsupported | The witness program commits to a SHA256 script hash. A revealed script could provide several keys or no key. |
| Legacy or SegWit multisig | Unsupported | A shared script does not designate one recipient secret. |
| Hardware-backed wallet | Device-dependent, no reference integration | Device and firmware need an explicit validated in-device ECDH operation with the tweaked key and an appropriate user-consent policy. A Taproot signing API is insufficient. |
| Watch-only wallet | Sender only | A public descriptor can find incoming outpoints. A separate device with the secret needs to decrypt. |

Public-key discovery for legacy types depends on key reuse, which leaks wallet links. Verify hashes against the actual address on the selected chain, validate the curve point, and never accept a key simply because a lookup service claims it. No reviewed practical construction was identified that uses a Bitcoin public-key hash as the only encryption public value with decryption by the wallet's existing secret. Identity-based encryption relies on a different key provisioning model. A distinct wallet encryption key could cover more wallet types via an authenticated directory or a new payment identifier, at the cost of address-only delivery.
