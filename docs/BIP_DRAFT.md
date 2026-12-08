# Bitcoin Memo Protocol

Provisional applications-layer informational draft, unnumbered and unsubmitted.

## Abstract

Defines an encrypted off-chain UTF-8 memo envelope bound to a Bitcoin transaction output. A sender uses the secp256k1 output public key visible in a Taproot address. Wallets fetch matching records from independent relays.

## Motivation

Payment context such as an invoice reference can aid reconciliation. Posting the memo off-chain avoids new Bitcoin transaction bytes. Address-only encryption for supported outputs avoids requiring a separate messaging account or a prior key exchange.

## Specification and rationale

The [protocol specification](PROTOCOL.md) defines the record, trust state, limits, and transaction lifecycle. [Cryptography](CRYPTOGRAPHY.md) defines the ephemeral-static ECDH construction, HKDF-SHA256, AES-256-GCM, binary context, payload version, and record ID. Single-key BIP-86 makes output-key derivation reproducible after recovery. A P2TR address cannot advertise receiver support.

## Transport and discovery

The [reference REST API](../api/openapi.yaml) provides anonymous publication and outpoint queries per network. A [relay architecture](RELAY_ARCHITECTURE.md) describes operator choice, discovery and record deduplication. The transport does not enter Bitcoin consensus.

## Security and privacy

All v1 messages have unverified senders. Recipient key compromise enables historical decrypts. Outpoints and sizes are public, and queries can link wallet activity. The [threat model](THREAT_MODEL.md) describes cross-protocol key usage, side channels, malicious relay behavior, abuse and retention.

## Backward compatibility

Existing transactions and consensus rules continue to work. Wallets unaware of BMP process the payment as usual. Other [address types](ADDRESS_COMPATIBILITY.md) require additional key discovery or protocol support.

## Reference implementation and test vectors

The Go implementation provides encryption and relay/client modules. The [public vector](../testvectors/v1.json) interoperates with an [independent OpenSSL verifier](../testvectors/verify.py). [Prior art](PRIOR_ART.md) covers payment exchange, message encryption, Bitcoin metadata and P2TR derivation.
