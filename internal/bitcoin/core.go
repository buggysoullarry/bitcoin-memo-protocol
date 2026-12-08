package bitcoin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
)

var ErrUnknown = errors.New("transaction or Taproot output unavailable")

type Core struct {
	URL      string
	User     string
	Password string
	Client   *http.Client
}

func New(url, user, password string) *Core {
	return &Core{url, user, password, &http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}

func (c *Core) call(ctx context.Context, method string, args []any, result any) error {
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": "bmp", "method": method, "params": args})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL, bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.SetBasicAuth(c.User, c.Password)
	res, err := c.Client.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return fmt.Errorf("Bitcoin RPC HTTP %d", res.StatusCode)
	}
	var envelope struct {
		Result json.RawMessage
		Error  *struct{ Code int }
	}
	if err = json.NewDecoder(io.LimitReader(res.Body, 16<<20)).Decode(&envelope); err != nil {
		return err
	}
	if envelope.Error != nil {
		if method == "getrawtransaction" && envelope.Error.Code == -5 {
			return ErrUnknown
		}
		return fmt.Errorf("Bitcoin RPC error %d", envelope.Error.Code)
	}
	return json.Unmarshal(envelope.Result, result)
}

func (c *Core) CheckNetwork(ctx context.Context, network string) error {
	var result struct{ Chain string }
	if err := c.call(ctx, "getblockchaininfo", []any{}, &result); err != nil {
		return err
	}
	expected := map[string]string{"mainnet": "main", "testnet3": "test", "signet": "signet", "regtest": "regtest"}[network]
	if expected == "" || result.Chain != expected {
		return errors.New("Bitcoin RPC chain mismatch")
	}
	return nil
}

func (c *Core) Validate(ctx context.Context, record bmp.Record) error {
	var result struct {
		Txid string
		Vout []struct {
			N            uint32
			ScriptPubKey struct {
				Type    string
				Address string
			}
		}
	}
	if err := c.call(ctx, "getrawtransaction", []any{record.TxID, true}, &result); err != nil {
		return err
	}
	if result.Txid != record.TxID || uint64(record.Vout) >= uint64(len(result.Vout)) {
		return ErrUnknown
	}
	output := result.Vout[record.Vout]
	if output.N != record.Vout || output.ScriptPubKey.Type != "witness_v1_taproot" {
		return ErrUnknown
	}
	if _, err := bmp.ExtractRecipientPublicKey(output.ScriptPubKey.Address, record.Network); err != nil {
		return ErrUnknown
	}
	return nil
}
