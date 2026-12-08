package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
	bip39 "github.com/tyler-smith/go-bip39"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}

func run() error {
	wallet := func() ([]byte, error) {
		entropy, err := bip39.NewEntropy(256)
		if err != nil {
			return nil, err
		}
		mnemonic, err := bip39.NewMnemonic(entropy)
		if err != nil {
			return nil, err
		}
		return bmp.Seed(mnemonic, "")
	}
	sender, err := wallet()
	if err != nil {
		return err
	}
	defer clear(sender)
	recipient, err := wallet()
	if err != nil {
		return err
	}
	defer clear(recipient)
	senderKey, senderAddress, err := bmp.DeriveRecipient(sender, "regtest", 0, 0, 0)
	if err != nil {
		return err
	}
	defer senderKey.Zero()
	recipientKey, address, err := bmp.DeriveRecipient(recipient, "regtest", 0, 0, 0)
	if err != nil {
		return err
	}
	defer recipientKey.Zero()
	context := bmp.Context{Network: "regtest", TxID: strings.Repeat("01", 32), Vout: 1}
	record, err := bmp.EncryptMemo(address, context, "Coffee ☕")
	if err != nil {
		return err
	}
	memo, err := bmp.DecryptMemo(recipientKey, context, record)
	if err != nil {
		return err
	}
	return json.NewEncoder(os.Stdout).Encode(map[string]any{"sender": senderAddress, "recipient": address, "record": record, "decrypted": memo})
}
