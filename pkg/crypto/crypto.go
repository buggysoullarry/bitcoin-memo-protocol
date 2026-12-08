// Package crypto implements the experimental BMP v1 encrypted record.
package crypto

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/hkdf"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"unicode/utf8"

	"github.com/btcsuite/btcd/btcec/v2"
	"github.com/btcsuite/btcd/btcec/v2/schnorr"
	"github.com/btcsuite/btcd/btcutil"
	"github.com/btcsuite/btcd/btcutil/hdkeychain"
	"github.com/btcsuite/btcd/chaincfg"
	"github.com/btcsuite/btcd/chaincfg/chainhash"
	bip39 "github.com/tyler-smith/go-bip39"
	"golang.org/x/text/unicode/norm"
)

const MaxMemo = 4096
const domain = "BMP/v1/secp256k1-hkdf-sha256-aes256gcm"

var ErrInvalid = errors.New("invalid BMP v1 record or key")

type Context struct {
	Network string `json:"network"`
	TxID    string `json:"txid"`
	Vout    uint32 `json:"vout"`
}
type Record struct {
	Version uint8 `json:"version"`
	Suite   uint8 `json:"suite"`
	Context
	Ephemeral  string `json:"ephemeral"`
	Nonce      string `json:"nonce"`
	Ciphertext string `json:"ciphertext"`
}

func network(name string) (*chaincfg.Params, byte) {
	switch name {
	case "mainnet":
		return &chaincfg.MainNetParams, 0
	case "testnet3":
		return &chaincfg.TestNet3Params, 1
	case "signet":
		return &chaincfg.SigNetParams, 2
	case "regtest":
		return &chaincfg.RegressionNetParams, 3
	default:
		return nil, 0
	}
}

func hexBytes(value string, size int) ([]byte, error) {
	if len(value) != 2*size {
		return nil, ErrInvalid
	}
	data, err := hex.DecodeString(value)
	if err != nil || hex.EncodeToString(data) != value {
		return nil, ErrInvalid
	}
	return data, nil
}

func ExtractRecipientPublicKey(address, name string) (*btcec.PublicKey, error) {
	params, _ := network(name)
	if params == nil {
		return nil, ErrInvalid
	}
	decoded, err := btcutil.DecodeAddress(address, params)
	if err != nil || !decoded.IsForNet(params) {
		return nil, ErrInvalid
	}
	taproot, ok := decoded.(*btcutil.AddressTaproot)
	if !ok {
		return nil, ErrInvalid
	}
	return schnorr.ParsePubKey(taproot.ScriptAddress())
}

func DeriveRecipient(seed []byte, name string, account, change, index uint32) (*btcec.PrivateKey, string, error) {
	params, _ := network(name)
	const hardened = hdkeychain.HardenedKeyStart
	if params == nil || account >= hardened || change > 1 || index >= hardened {
		return nil, "", ErrInvalid
	}
	coin := uint32(1)
	if name == "mainnet" {
		coin = 0
	}
	key, err := hdkeychain.NewMaster(seed, params)
	if err != nil {
		return nil, "", err
	}
	for _, child := range []uint32{86 + hardened, coin + hardened, account + hardened, change, index} {
		key, err = key.Derive(child)
		if err != nil {
			return nil, "", err
		}
	}
	internal, err := key.ECPrivKey()
	if err != nil {
		return nil, "", err
	}
	output, err := tweak(internal)
	if err != nil {
		return nil, "", err
	}
	address, err := btcutil.NewAddressTaproot(schnorr.SerializePubKey(output.PubKey()), params)
	if err != nil {
		return nil, "", err
	}
	return output, address.EncodeAddress(), nil
}

func Seed(mnemonic, passphrase string) ([]byte, error) {
	return bip39.NewSeedWithErrorChecking(norm.NFKD.String(mnemonic), norm.NFKD.String(passphrase))
}

func tweak(internal *btcec.PrivateKey) (*btcec.PrivateKey, error) {
	pub := internal.PubKey()
	scalar := internal.Key
	if pub.SerializeCompressed()[0] == 3 {
		scalar.Negate()
	}
	hash := chainhash.TaggedHash(chainhash.TagTapTweak, schnorr.SerializePubKey(pub))
	return applyTweak(scalar, hash[:])
}

func applyTweak(scalar btcec.ModNScalar, hash []byte) (*btcec.PrivateKey, error) {
	var delta btcec.ModNScalar
	if delta.SetByteSlice(hash) || scalar.Add(&delta).IsZero() {
		return nil, ErrInvalid
	}
	return btcec.PrivKeyFromScalar(&scalar), nil
}

func header(r Record) ([]byte, *btcec.PublicKey, []byte, error) {
	params, id := network(r.Network)
	txid, err := hexBytes(r.TxID, 32)
	if params == nil || err != nil || r.Version != 1 || r.Suite != 1 {
		return nil, nil, nil, ErrInvalid
	}
	eph, err := hexBytes(r.Ephemeral, 33)
	if err != nil || (eph[0] != 2 && eph[0] != 3) {
		return nil, nil, nil, ErrInvalid
	}
	pub, err := btcec.ParsePubKey(eph)
	if err != nil {
		return nil, nil, nil, ErrInvalid
	}
	nonce, err := hexBytes(r.Nonce, 12)
	if err != nil {
		return nil, nil, nil, err
	}
	aad := append([]byte(domain), 0, r.Version, r.Suite, id)
	aad = append(aad, txid...)
	aad = binary.BigEndian.AppendUint32(aad, r.Vout)
	aad = append(aad, eph...)
	return append(aad, nonce...), pub, nonce, nil
}

func recordBytes(r Record) ([]byte, error) {
	aad, _, _, err := header(r)
	if err != nil || len(r.Ciphertext) < 36 || len(r.Ciphertext) > 2*(MaxMemo+17) {
		return nil, ErrInvalid
	}
	ct, err := hexBytes(r.Ciphertext, len(r.Ciphertext)/2)
	if err != nil {
		return nil, err
	}
	return append(aad, ct...), nil
}

func ValidateMemoRecord(r Record) error {
	_, err := recordBytes(r)
	return err
}

func RecordID(r Record) (string, error) {
	data, err := recordBytes(r)
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func aead(private *btcec.PrivateKey, public *btcec.PublicKey, recipient, aad []byte) (cipher.AEAD, error) {
	secret := btcec.GenerateSharedSecret(private, public)
	defer clear(secret)
	key, err := hkdf.Key(sha256.New, secret, nil, string(aad)+string(recipient), 32)
	if err != nil {
		return nil, err
	}
	defer clear(key)
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

func EncryptMemo(address string, context Context, memo string) (Record, error) {
	ephemeral, err := btcec.NewPrivateKey()
	if err != nil {
		return Record{}, err
	}
	defer ephemeral.Zero()
	nonce := make([]byte, 12)
	if _, err = rand.Read(nonce); err != nil {
		return Record{}, err
	}
	return seal(address, context, memo, ephemeral, nonce)
}

func seal(address string, context Context, memo string, ephemeral *btcec.PrivateKey, nonce []byte) (Record, error) {
	if len(memo) == 0 || len(memo) > MaxMemo || !utf8.ValidString(memo) {
		return Record{}, ErrInvalid
	}
	recipient, err := ExtractRecipientPublicKey(address, context.Network)
	if err != nil {
		return Record{}, err
	}
	r := Record{Version: 1, Suite: 1, Context: context, Ephemeral: hex.EncodeToString(ephemeral.PubKey().SerializeCompressed()), Nonce: hex.EncodeToString(nonce)}
	aad, _, _, err := header(r)
	if err != nil {
		return Record{}, err
	}
	box, err := aead(ephemeral, recipient, schnorr.SerializePubKey(recipient), aad)
	if err != nil {
		return Record{}, err
	}
	plaintext := append([]byte{1}, memo...)
	defer clear(plaintext)
	r.Ciphertext = hex.EncodeToString(box.Seal(nil, nonce, plaintext, aad))
	return r, nil
}

func DecryptMemo(output *btcec.PrivateKey, expected Context, r Record) (string, error) {
	if output == nil || output.Key.IsZero() || expected != r.Context {
		return "", ErrInvalid
	}
	if err := ValidateMemoRecord(r); err != nil {
		return "", err
	}
	aad, eph, nonce, err := header(r)
	if err != nil {
		return "", err
	}
	box, err := aead(output, eph, schnorr.SerializePubKey(output.PubKey()), aad)
	if err != nil {
		return "", err
	}
	ct, _ := hex.DecodeString(r.Ciphertext)
	plaintext, err := box.Open(nil, nonce, ct, aad)
	if err != nil {
		return "", ErrInvalid
	}
	defer clear(plaintext)
	if len(plaintext) < 2 || plaintext[0] != 1 || !utf8.Valid(plaintext[1:]) {
		return "", ErrInvalid
	}
	return string(plaintext[1:]), nil
}
