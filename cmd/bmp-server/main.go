package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"time"

	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/bitcoin"
	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/server"
	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/storage"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
)

func setting(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func limits(name string, fallback, maximum int) (int, error) {
	n, err := strconv.Atoi(setting(name, strconv.Itoa(fallback)))
	if err != nil || n < 1 || n > maximum {
		return 0, fmt.Errorf("invalid %s", name)
	}
	return n, nil
}

func run() error {
	network := setting("BMP_NETWORK", "regtest")
	if !protocol.ValidNetwork(network) {
		return errors.New("invalid BMP_NETWORK")
	}
	hours, err := limits("BMP_RETENTION_HOURS", 168, 8760)
	if err != nil {
		return err
	}
	capacity, err := limits("BMP_MAX_RECORDS", 10000, 1000000)
	if err != nil {
		return err
	}
	requests, err := limits("BMP_REQUESTS_PER_MINUTE", 120, 100000)
	if err != nil {
		return err
	}
	if os.Getenv("BMP_DATABASE_URL") == "" {
		return errors.New("BMP_DATABASE_URL is required")
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	store, err := storage.Open(startup, os.Getenv("BMP_DATABASE_URL"))
	if err != nil {
		return errors.New("database startup failed")
	}
	defer store.Close()
	var validator server.Validator
	if url := os.Getenv("BMP_BITCOIN_RPC_URL"); url != "" {
		core := bitcoin.New(url, os.Getenv("BMP_BITCOIN_RPC_USER"), os.Getenv("BMP_BITCOIN_RPC_PASSWORD"))
		if err = core.CheckNetwork(startup, network); err != nil {
			return errors.New("Bitcoin Core startup check failed")
		}
		validator = core
	}
	go func() {
		ticker := time.NewTicker(time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				prune, done := context.WithTimeout(ctx, 10*time.Second)
				if store.Prune(prune) != nil {
					slog.Warn("relay pruning failed")
				}
				done()
			}
		}
	}()
	addr := setting("BMP_LISTEN", "127.0.0.1:8080")
	config := server.Config{Network: network, Retention: time.Duration(hours) * time.Hour, MaxRecords: capacity, RequestsPerMinute: requests}
	listener := &http.Server{Addr: addr, Handler: server.New(config, store, validator), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 30 * time.Second}
	result := make(chan error, 1)
	go func() { result <- listener.ListenAndServe() }()
	slog.Info("relay starting", "network", network, "listen", addr)
	select {
	case err := <-result:
		return err
	case <-ctx.Done():
		shutdown, done := context.WithTimeout(context.Background(), 10*time.Second)
		defer done()
		return listener.Shutdown(shutdown)
	}
}

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stderr, nil)))
	if err := run(); err != nil {
		slog.Error("relay stopped", "error", err)
		os.Exit(1)
	}
}
