package server

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/bitcoin"
	"github.com/buggysoullarry/bitcoin-memo-protocol/internal/storage"
	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
)

type Storage interface {
	Health(context.Context) error
	Put(context.Context, protocol.Entry, time.Duration, int) (bool, error)
	Fetch(context.Context, string, protocol.Lookup) (protocol.Page, error)
}
type Validator interface {
	Validate(context.Context, bmp.Record) error
}

type Config struct {
	Network           string
	Retention         time.Duration
	MaxRecords        int
	RequestsPerMinute int
}

type relay struct {
	config    Config
	store     Storage
	validator Validator
	window    sync.Mutex
	started   time.Time
	requests  map[string]int
	active    chan struct{}
}

func New(config Config, store Storage, validator Validator) http.Handler {
	r := &relay{config: config, store: store, validator: validator, requests: make(map[string]int), active: make(chan struct{}, 32)}
	return http.HandlerFunc(r.serveHTTP)
}

func send(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func problem(w http.ResponseWriter, status int, code string) {
	send(w, status, protocol.Problem{Error: code})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, protocol.MaxRequest))
	d.DisallowUnknownFields()
	err := d.Decode(v)
	if err == nil {
		err = d.Decode(new(any))
		if err == io.EOF {
			return true
		}
	}
	var limit *http.MaxBytesError
	if errors.As(err, &limit) {
		problem(w, 413, "request_too_large")
	} else {
		problem(w, 400, "invalid_json")
	}
	return false
}

func (s *relay) allow(peer string) bool {
	host, _, err := net.SplitHostPort(peer)
	if err != nil {
		host = peer
	}
	if ip := net.ParseIP(host); ip != nil && ip.To4() == nil {
		host = ip.Mask(net.CIDRMask(64, 128)).String()
	}
	s.window.Lock()
	defer s.window.Unlock()
	if time.Since(s.started) >= time.Minute {
		s.started = time.Now()
		clear(s.requests)
	}
	if (len(s.requests) >= 16384 && s.requests[host] == 0) || s.requests[host] >= s.config.RequestsPerMinute {
		return false
	}
	s.requests[host]++
	return true
}

func (s *relay) serveHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.allow(r.RemoteAddr) {
		w.Header().Set("Retry-After", "60")
		problem(w, 429, "rate_limit")
		return
	}
	select {
	case s.active <- struct{}{}:
		defer func() { <-s.active }()
	default:
		problem(w, 503, "busy")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	switch {
	case r.Method == "GET" && r.URL.Path == "/health":
		if err := s.store.Health(ctx); err != nil {
			problem(w, 503, "storage_unavailable")
			return
		}
		send(w, 200, map[string]string{"status": "ok"})
	case r.Method == "GET" && r.URL.Path == "/v1/info":
		send(w, 200, protocol.Info{
			Network: s.config.Network, Versions: []int{1}, Suites: []int{1}, MaxMemoBytes: bmp.MaxMemo,
			PageSize: protocol.PageSize, MaxBatch: protocol.MaxBatch, MaxRecords: s.config.MaxRecords,
			RetentionSeconds: int64(s.config.Retention / time.Second), BitcoinValidation: s.validator != nil,
			RequestsPerMinute: s.config.RequestsPerMinute,
		})
	case r.Method == "POST" && r.URL.Path == "/v1/memos":
		s.publish(ctx, w, r)
	case r.Method == "POST" && r.URL.Path == "/v1/memos/query":
		var body protocol.Query
		if !decode(w, r, &body) {
			return
		}
		if len(body.Lookups) == 0 || len(body.Lookups) > protocol.MaxBatch {
			problem(w, 400, "invalid_lookup")
			return
		}
		for _, query := range body.Lookups {
			if !query.Valid() {
				problem(w, 400, "invalid_lookup")
				return
			}
		}
		pages := make([]protocol.Page, 0, len(body.Lookups))
		for _, query := range body.Lookups {
			page, err := s.store.Fetch(ctx, s.config.Network, query)
			if err != nil {
				storageFailure(w, "batch")
				return
			}
			pages = append(pages, page)
		}
		send(w, 200, protocol.Batch{Pages: pages})
	default:
		mux := http.NewServeMux()
		mux.HandleFunc("GET /v1/memos/{txid}", func(w http.ResponseWriter, r *http.Request) { s.fetch(ctx, w, r) })
		mux.HandleFunc("GET /v1/memos/{txid}/{vout}", func(w http.ResponseWriter, r *http.Request) { s.fetch(ctx, w, r) })
		_, pattern := mux.Handler(r)
		if pattern == "" {
			problem(w, 404, "not_found")
			return
		}
		mux.ServeHTTP(w, r)
	}
}

func storageFailure(w http.ResponseWriter, operation string) {
	slog.Warn("relay storage operation failed", "operation", operation)
	problem(w, 503, "storage_unavailable")
}

func (s *relay) fetch(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	q := protocol.Lookup{TxID: r.PathValue("txid"), After: r.URL.Query().Get("after")}
	if raw := r.PathValue("vout"); raw != "" {
		n, err := strconv.ParseUint(raw, 10, 32)
		if err != nil || strconv.FormatUint(n, 10) != raw {
			problem(w, 400, "invalid_lookup")
			return
		}
		vout := uint32(n)
		q.Vout = &vout
	}
	if !q.Valid() {
		problem(w, 400, "invalid_lookup")
		return
	}
	page, err := s.store.Fetch(ctx, s.config.Network, q)
	if err != nil {
		storageFailure(w, "fetch")
		return
	}
	send(w, 200, page)
}

func (s *relay) publish(ctx context.Context, w http.ResponseWriter, r *http.Request) {
	var record bmp.Record
	if !decode(w, r, &record) {
		return
	}
	id, err := bmp.RecordID(record)
	if err != nil || record.Network != s.config.Network {
		problem(w, 400, "invalid_record")
		return
	}
	if s.validator != nil {
		err = s.validator.Validate(ctx, record)
		if errors.Is(err, bitcoin.ErrUnknown) {
			problem(w, 422, "unknown_output")
			return
		}
		if err != nil {
			problem(w, 503, "bitcoin_unavailable")
			return
		}
	}
	inserted, err := s.store.Put(ctx, protocol.Entry{ID: id, Record: record}, s.config.Retention, s.config.MaxRecords)
	if errors.Is(err, storage.ErrFull) {
		problem(w, 503, "storage_full")
		return
	}
	if err != nil {
		storageFailure(w, "publish")
		return
	}
	status := 200
	if inserted {
		status = 201
	}
	send(w, status, protocol.Publication{ID: id})
}
