package tests

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/bitcoin"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/client"
	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
)

const mnemonic = "abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon abandon about"

func portableWallet(t *testing.T) (string, func(bmp.Context, bmp.Record) (string, error)) {
	t.Helper()
	seed, err := bmp.Seed(mnemonic, "")
	if err != nil {
		t.Fatal(err)
	}
	key, address, err := bmp.DeriveRecipient(seed, "regtest", 0, 0, 0)
	clear(seed)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(key.Zero)
	return address, func(ctx bmp.Context, r bmp.Record) (string, error) { return bmp.DecryptMemo(key, ctx, r) }
}

func TestRelay(t *testing.T) {
	endpoint := os.Getenv("BMP_TEST_RELAY")
	if endpoint == "" {
		t.Skip("set BMP_TEST_RELAY to a local regtest relay")
	}
	ctx := context.Background()
	relay, err := client.New(endpoint, "regtest", nil)
	if err != nil {
		t.Fatal(err)
	}
	info, err := relay.Info(ctx)
	if err != nil || info.PageSize != protocol.PageSize {
		t.Fatal(info, err)
	}
	address, decrypt := portableWallet(t)
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		t.Fatal(err)
	}
	outpoint := bmp.Context{Network: "regtest", TxID: hex.EncodeToString(random[:]), Vout: 1}
	ids := map[string]bool{}
	for i := 0; i < protocol.PageSize+1; i++ {
		record, err := bmp.EncryptMemo(address, outpoint, "relay round trip")
		if err != nil {
			t.Fatal(err)
		}
		id, err := relay.PublishMemo(ctx, record)
		if err != nil {
			t.Fatal(err)
		}
		ids[id] = true
		if i == 0 {
			again, err := relay.PublishMemo(ctx, record)
			if err != nil || again != id {
				t.Fatal("duplicate publish", err)
			}
		}
	}
	q := protocol.Lookup{TxID: outpoint.TxID, Vout: &outpoint.Vout}
	first, err := relay.FetchMemos(ctx, q)
	if err != nil || len(first.Records) != protocol.PageSize || first.Next == "" {
		t.Fatal("first page", err)
	}
	q.After = first.Next
	second, err := relay.FetchMemos(ctx, q)
	if err != nil || len(second.Records) != 1 || second.Next != "" {
		t.Fatal("second page", err)
	}
	for _, entry := range client.MergePages(first, second, first) {
		memo, err := decrypt(outpoint, entry.Record)
		if err != nil || memo != "relay round trip" || !ids[entry.ID] {
			t.Fatal("record mismatch", err)
		}
		delete(ids, entry.ID)
	}
	if len(ids) != 0 {
		t.Fatal("missing records")
	}
	pages, err := relay.FetchMemosBatch(ctx, []protocol.Lookup{q, {TxID: strings.Repeat("0", 64)}})
	if err != nil || len(pages) != 2 || len(pages[0].Records) != 1 || len(pages[1].Records) != 0 {
		t.Fatal("batch", err)
	}
	if res, err := http.Get(endpoint + "/health"); err != nil {
		t.Fatal(err)
	} else {
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatal(res.Status)
		}
	}
	res, err := http.Post(endpoint+"/v1/memos", "application/json", strings.NewReader(`{"ciphertext":"`+strings.Repeat("a", protocol.MaxRequest)+`"}`))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.StatusCode != 413 {
		t.Fatal(res.Status)
	}
}

func TestBitcoinCore(t *testing.T) {
	endpoint := os.Getenv("BMP_TEST_RPC")
	txid := os.Getenv("BMP_TEST_TXID")
	if endpoint == "" || txid == "" {
		t.Skip("run tests/regtest.ps1 for Bitcoin Core integration")
	}
	core := bitcoin.New(endpoint, "bmp", "bmp-local-test")
	ctx := context.Background()
	if err := core.CheckNetwork(ctx, "regtest"); err != nil {
		t.Fatal(err)
	}
	if err := core.CheckNetwork(ctx, "signet"); err == nil {
		t.Fatal("accepted wrong chain")
	}
	address, decrypt := portableWallet(t)
	context := bmp.Context{Network: "regtest", TxID: txid}
	record, err := bmp.EncryptMemo(address, context, "regtest coinbase memo")
	if err != nil {
		t.Fatal(err)
	}
	if err = core.Validate(ctx, record); err != nil {
		t.Fatal(err)
	}
	if memo, err := decrypt(context, record); err != nil || memo != "regtest coinbase memo" {
		t.Fatal(memo, err)
	}
	record.Vout = 500
	if err = core.Validate(ctx, record); !errors.Is(err, bitcoin.ErrUnknown) {
		t.Fatal("missing vout", err)
	}
	record.TxID = strings.Repeat("0", 64)
	if err = core.Validate(ctx, record); !errors.Is(err, bitcoin.ErrUnknown) {
		t.Fatal("missing transaction", err)
	}
}
