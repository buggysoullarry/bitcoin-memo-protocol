package crypto

import (
	"bytes"
	"encoding/json"
	"io"
)

// UnmarshalJSON requires each public envelope field exactly once, including vout.
func (r *Record) UnmarshalJSON(data []byte) error {
	var value Record
	fields := map[string]any{
		"version": &value.Version, "suite": &value.Suite, "network": &value.Network,
		"txid": &value.TxID, "vout": &value.Vout, "ephemeral": &value.Ephemeral,
		"nonce": &value.Nonce, "ciphertext": &value.Ciphertext,
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	if token, err := decoder.Token(); err != nil || token != json.Delim('{') {
		return ErrInvalid
	}
	for decoder.More() {
		token, err := decoder.Token()
		name, ok := token.(string)
		target, known := fields[name]
		if err != nil || !ok || !known {
			return ErrInvalid
		}
		var raw json.RawMessage
		if err := decoder.Decode(&raw); err != nil || bytes.Equal(raw, []byte("null")) {
			return ErrInvalid
		}
		if err := json.Unmarshal(raw, target); err != nil {
			return ErrInvalid
		}
		delete(fields, name)
	}
	if token, err := decoder.Token(); err != nil || token != json.Delim('}') || len(fields) != 0 {
		return ErrInvalid
	}
	if _, err := decoder.Token(); err != io.EOF {
		return ErrInvalid
	}
	*r = value
	return nil
}
