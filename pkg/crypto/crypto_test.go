package crypto

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/btcsuite/btcd/btcec/v2"
)

const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"
const message = "Coffee ☕ — 東京 🔑"

func wallet(t *testing.T, network string, index uint32) (*btcec.PrivateKey, string) {
	t.Helper()
	seed, err := Seed(mnemonic, "")
	if err != nil {
		t.Fatal(err)
	}
	key, address, err := DeriveRecipient(seed, network, 0, 0, index)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(key.Zero)
	return key, address
}

func TestMemo(t *testing.T) {
	key, address := wallet(t, "regtest", 0)
	other, otherAddress := wallet(t, "regtest", 1)
	restored, _ := wallet(t, "regtest", 0)
	context := Context{"regtest", strings.Repeat("12", 32), 3}
	r, err := EncryptMemo(address, context, message)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecryptMemo(restored, context, r); err != nil || got != message {
		t.Fatalf("%q %v", got, err)
	}
	if _, err := DecryptMemo(other, context, r); err == nil {
		t.Fatal("accepted incorrect key")
	}
	for title, change := range map[string]func(*Record){
		"txid":          func(r *Record) { r.TxID = strings.Repeat("22", 32) },
		"vout":          func(r *Record) { r.Vout++ },
		"network":       func(r *Record) { r.Network = "signet" },
		"version":       func(r *Record) { r.Version++ },
		"suite":         func(r *Record) { r.Suite++ },
		"invalid point": func(r *Record) { r.Ephemeral = "02" + strings.Repeat("ff", 32) },
		"ephemeral parity": func(r *Record) {
			if r.Ephemeral[:2] == "02" {
				r.Ephemeral = "03" + r.Ephemeral[2:]
			} else {
				r.Ephemeral = "02" + r.Ephemeral[2:]
			}
		},
		"nonce":      func(r *Record) { r.Nonce = flip(r.Nonce) },
		"ciphertext": func(r *Record) { r.Ciphertext = flip(r.Ciphertext) },
	} {
		t.Run(title, func(t *testing.T) {
			modified := r
			change(&modified)
			if _, err := DecryptMemo(key, modified.Context, modified); err == nil {
				t.Fatal("accepted modification")
			}
		})
	}
	for _, bad := range []string{"garbage", address[:len(address)-1], "bc1p5cyxnuxmeuwuvkwfem96lqzszd02n6xdcjrs20cac6yqjjwudpxqkedrcr"} {
		if _, err := EncryptMemo(bad, context, message); err == nil {
			t.Fatalf("accepted %q", bad)
		}
	}
	repeated, err := EncryptMemo(address, context, message)
	if err != nil || repeated.Ciphertext == r.Ciphertext {
		t.Fatal("repeated encryption", err)
	}
	context.Vout++
	max := strings.Repeat("🚀", MaxMemo/4)
	second, err := EncryptMemo(otherAddress, context, max)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecryptMemo(other, context, second); got != max || err != nil {
		t.Fatal("maximum-length round trip", err)
	}
	if _, err := DecryptMemo(key, context, second); err == nil {
		t.Fatal("cross-output decryption")
	}
	for _, bad := range []string{"", max + "x", "\xff"} {
		if _, err := EncryptMemo(address, context, bad); err == nil {
			t.Fatal("accepted invalid payload")
		}
	}
}

func flip(s string) string {
	value, _ := hex.DecodeString(s)
	value[0] ^= 1
	return hex.EncodeToString(value)
}

func TestTaproot(t *testing.T) {
	_, addr := wallet(t, "mainnet", 0)
	if addr != "bc1p5cyxnuxmeuwuvkwfem96lqzszd02n6xdcjrs20cac6yqjjwudpxqkedrcr" {
		t.Fatal(addr)
	}
	var one, minusOne btcec.ModNScalar
	one.SetInt(1)
	minusOne.SetInt(1).Negate()
	even, _ := tweak(btcec.PrivKeyFromScalar(&one))
	odd, _ := tweak(btcec.PrivKeyFromScalar(&minusOne))
	if !even.Key.Equals(&odd.Key) {
		t.Fatal("internal parity normalization")
	}
	cancels := minusOne.Bytes()
	if _, err := applyTweak(one, cancels[:]); err == nil {
		t.Fatal("accepted zero output scalar")
	}
	order := btcec.S256().Params().N.Bytes()
	if _, err := applyTweak(one, order); err == nil {
		t.Fatal("accepted tweak >= order")
	}
	parities := map[byte]bool{}
	for i := uint32(0); i < 16; i++ {
		key, address := wallet(t, "regtest", i)
		parities[key.PubKey().SerializeCompressed()[0]] = true
		ctx := Context{"regtest", strings.Repeat("12", 32), i}
		r, err := EncryptMemo(address, ctx, message)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := DecryptMemo(key, ctx, r); err != nil || got != message {
			t.Fatal(i, err)
		}
	}
	if len(parities) != 2 {
		t.Fatal("missing output parity coverage")
	}
}

func TestVector(t *testing.T) {
	key, address := wallet(t, "regtest", 0)
	ephemeral, _ := btcec.PrivKeyFromBytes([]byte{42})
	record, err := seal(address, Context{"regtest", strings.Repeat("ab", 32), 7}, message, ephemeral, []byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11})
	if err != nil {
		t.Fatal(err)
	}
	id, err := RecordID(record)
	if err != nil {
		t.Fatal(err)
	}
	data, err := json.MarshalIndent(map[string]any{"address": address, "recipient_scalar": hex.EncodeToString(key.Serialize()), "ephemeral_scalar": hex.EncodeToString(ephemeral.Serialize()), "record": record, "record_id": id, "message": message, "mnemonic": mnemonic, "derivation": "m/86'/1'/0'/0/0"}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	path := "../../testvectors/v1.json"
	if os.Getenv("BMP_GENERATE_VECTOR") == "1" {
		if err := os.WriteFile(path, append(data, '\n'), 0644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil || strings.TrimSpace(string(want)) != string(data) {
		t.Fatal("vector mismatch", err)
	}
}

func TestRecordJSONRequiresExactFields(t *testing.T) {
	base := `{"version":1,"suite":1,"network":"regtest","txid":"test","vout":0,"ephemeral":"test","nonce":"test","ciphertext":"test"}`
	var record Record
	if err := json.Unmarshal([]byte(base), &record); err != nil {
		t.Fatal(err)
	}
	for _, input := range []string{
		strings.Replace(base, `,"vout":0`, "", 1),
		strings.Replace(base, `"vout":0`, `"vout":null`, 1),
		strings.Replace(base, `"vout":0`, `"Vout":0`, 1),
		strings.Replace(base, `"vout":0`, `"vout":0,"vout":0`, 1),
	} {
		if err := json.Unmarshal([]byte(input), &record); err == nil {
			t.Fatal("accepted invalid envelope", input)
		}
	}
}
