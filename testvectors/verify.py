"""Verify the public fixture independently using cryptography's OpenSSL backend."""
import hashlib
import json
from pathlib import Path

from cryptography.hazmat.primitives import hashes, serialization
from cryptography.hazmat.primitives.asymmetric import ec
from cryptography.hazmat.primitives.ciphers.aead import AESGCM
from cryptography.hazmat.primitives.kdf.hkdf import HKDF

fixture = json.loads(Path(__file__).with_name("v1.json").read_text(encoding="utf-8"))
record = fixture["record"]
curve = ec.SECP256K1()
recipient = ec.derive_private_key(int(fixture["recipient_scalar"], 16), curve)
ephemeral = ec.derive_private_key(int(fixture["ephemeral_scalar"], 16), curve)
public = bytes.fromhex(record["ephemeral"])
nonce = bytes.fromhex(record["nonce"])
assert ephemeral.public_key().public_bytes(
    serialization.Encoding.X962, serialization.PublicFormat.CompressedPoint
) == public
x = recipient.public_key().public_numbers().x.to_bytes(32, "big")
lifted = ec.EllipticCurvePublicKey.from_encoded_point(curve, b"\x02" + x)
peer = ec.EllipticCurvePublicKey.from_encoded_point(curve, public)
shared = recipient.exchange(ec.ECDH(), peer)
assert ephemeral.exchange(ec.ECDH(), lifted) == shared
network = ["mainnet", "testnet3", "signet", "regtest"].index(record["network"])
aad = (
    b"BMP/v1/secp256k1-hkdf-sha256-aes256gcm\0"
    + bytes((record["version"], record["suite"], network))
    + bytes.fromhex(record["txid"])
    + record["vout"].to_bytes(4, "big")
    + public
    + nonce
)
key = HKDF(algorithm=hashes.SHA256(), length=32, salt=None, info=aad + x).derive(shared)
ciphertext = bytes.fromhex(record["ciphertext"])
plaintext = b"\x01" + fixture["message"].encode("utf-8")
assert AESGCM(key).decrypt(nonce, ciphertext, aad) == plaintext
assert AESGCM(key).encrypt(nonce, plaintext, aad) == ciphertext
assert hashlib.sha256(aad + ciphertext).hexdigest() == fixture["record_id"]
print("BMP v1 OpenSSL interoperability vector passed")
