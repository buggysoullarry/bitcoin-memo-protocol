# Prior art

| Work | Relevance and difference |
|---|---|
| [BIP-70](https://bips.dev/70/) and [BIP-75](https://bips.dev/75/) | Payment protocol memos and encrypted out-of-band invoice/address exchange. BIP-75 needs an encryption key established through its exchange or discovery model. It does not specify this post-payment outpoint-indexed Taproot memo format. |
| [BIP-47](https://bips.dev/47/) | ECDH-based reusable payment codes with an on-chain notification mechanism. Codes and notification infrastructure differ from ordinary-address-only delivery. |
| [BIP-329](https://bips.dev/329/) | Wallet labels and metadata export by identifiers. It addresses export/import of wallet metadata. |
| [BIP-352](https://bips.dev/352/) | Silent Payments uses secp256k1 shared secrets and a new addressing scheme for private output discovery. It does not distribute encrypted payment notes. |
| [Nostr NIP-44](https://github.com/nostr-protocol/nips/blob/master/44.md) | Encrypted Nostr messages use secp256k1, HKDF and a Nostr-specific ChaCha20/HMAC construction. It has different authentication, keys, padding and envelope rules. It informs the research but is not directly interoperable. |
| [Electrum encrypted messages](https://manpages.debian.org/trixie/electrum/electrum.1.en.html) | Recipient public-key encryption is already in use in Bitcoin tooling. It requires a public key and lacks BMP's outpoint envelope and relay semantics. |
| [BitPay JSON Payment Protocol](https://developer.bitpay.com/docs/payment-protocol) | Payment requests can carry an application memo. Their exchange and identity model differ from open retrieval of encrypted memos at standard Bitcoin outpoints. |
| [BIP-21](https://bips.dev/21/) | Payment URIs can carry a message before payment and depend on exchanging the URI. They do not supply later encrypted relay retrieval. |
| [BIP-322](https://bips.dev/322/) | Provides a candidate proof-of-control primitive for a future extension. It does not define payment authorship or memo transport. |

The reviewed sources did not identify an equivalent protocol combining an ordinary P2TR address, address-only encryption, a bound outpoint, and independent off-chain relays. This was a targeted search, not an exhaustive novelty assessment. Bitcoin Memo Protocol and BMP are provisional. BMP has established uses, including the bitmap file extension and the BGP Monitoring Protocol. The exact-name search produced no identified competing Bitcoin standard. Recheck names and registries before public release. [BGP Monitoring Protocol](https://www.rfc-editor.org/rfc/rfc7854)
