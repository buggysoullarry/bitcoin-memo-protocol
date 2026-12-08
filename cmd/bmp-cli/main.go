// bmp-cli handles public records only. Use bmp-poc for local encryption and decryption.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/client"
	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
)

func run() error {
	endpoint := flag.String("relay", "http://127.0.0.1:8080", "BMP relay URL")
	network := flag.String("network", "regtest", "Bitcoin network")
	flag.Parse()
	relay, err := client.New(*endpoint, *network, nil)
	if err != nil {
		return err
	}
	ctx := context.Background()
	out := json.NewEncoder(os.Stdout)
	switch {
	case flag.NArg() == 1 && flag.Arg(0) == "info":
		info, err := relay.Info(ctx)
		if err != nil {
			return err
		}
		return out.Encode(info)
	case flag.NArg() == 1 && flag.Arg(0) == "publish":
		var record bmp.Record
		d := json.NewDecoder(io.LimitReader(os.Stdin, protocol.MaxRequest+1))
		d.DisallowUnknownFields()
		if err := d.Decode(&record); err != nil {
			return err
		}
		if d.Decode(new(any)) != io.EOF {
			return errors.New("expected one record")
		}
		id, err := relay.PublishMemo(ctx, record)
		if err != nil {
			return err
		}
		return out.Encode(protocol.Publication{ID: id})
	case flag.NArg() == 2 && flag.Arg(0) == "fetch":
		page, err := relay.FetchMemos(ctx, protocol.Lookup{TxID: flag.Arg(1)})
		if err != nil {
			return err
		}
		return out.Encode(page)
	default:
		return errors.New("usage: bmp-cli [-relay URL] [-network NETWORK] info | publish < record.json | fetch TXID")
	}
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
