// Package protocol defines the BMP relay API's shared data types.
package protocol

import (
	"encoding/hex"

	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
)

const PageSize = 32
const MaxBatch = 16
const MaxRequest = 16384
const MaxResponse = 5 << 20

type Lookup struct {
	TxID  string  `json:"txid"`
	Vout  *uint32 `json:"vout,omitempty"`
	After string  `json:"after,omitempty"`
}
type Query struct {
	Lookups []Lookup `json:"lookups"`
}
type Entry struct {
	ID     string     `json:"id"`
	Record bmp.Record `json:"record"`
}
type Page struct {
	Records []Entry `json:"records"`
	Next    string  `json:"next,omitempty"`
}
type Batch struct {
	Pages []Page `json:"pages"`
}
type Publication struct {
	ID string `json:"id"`
}
type Problem struct {
	Error string `json:"error"`
}
type Info struct {
	Network              string `json:"network"`
	Versions             []int  `json:"versions"`
	Suites               []int  `json:"suites"`
	MaxMemoBytes         int    `json:"max_memo_bytes"`
	PageSize             int    `json:"page_size"`
	MaxBatch             int    `json:"max_batch"`
	MaxRecords           int    `json:"max_records"`
	RetentionSeconds     int64  `json:"retention_seconds"`
	BitcoinValidation    bool   `json:"bitcoin_validation"`
	RequestsPerMinute    int    `json:"requests_per_minute"`
	SenderAuthentication bool   `json:"sender_authentication"`
}

func ValidNetwork(s string) bool {
	switch s {
	case "mainnet", "testnet3", "signet", "regtest":
		return true
	}
	return false
}

func ValidID(s string) bool {
	if len(s) != 64 {
		return false
	}
	raw, err := hex.DecodeString(s)
	return err == nil && hex.EncodeToString(raw) == s
}

func (q Lookup) Valid() bool {
	return ValidID(q.TxID) && (q.After == "" || ValidID(q.After))
}

// SenderAuthentication reports the only authentication state defined in v1.
func SenderAuthentication(_ bmp.Record) string { return "unauthenticated" }
