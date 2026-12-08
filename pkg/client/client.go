// Package client provides a wallet-independent BMP relay client.
package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	bmp "github.com/buggysoullarry/bitcoin-memo-protocol/pkg/crypto"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
)

type Client struct {
	base    string
	network string
	http    *http.Client
}

type RelayError struct {
	Status int
	Code   string
}

func (e *RelayError) Error() string { return fmt.Sprintf("BMP relay HTTP %d: %s", e.Status, e.Code) }

func New(endpoint, network string, transport http.RoundTripper) (*Client, error) {
	u, err := url.Parse(endpoint)
	if err != nil || u.Host == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" || (u.Path != "" && u.Path != "/") || !protocol.ValidNetwork(network) {
		return nil, errors.New("invalid BMP relay configuration")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && (u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")) {
		return nil, errors.New("BMP relays require HTTPS outside loopback")
	}
	u.Path = ""
	return &Client{u.String(), network, &http.Client{
		Transport:     transport,
		Timeout:       20 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

func (c *Client) request(ctx context.Context, method, path string, value, result any) error {
	var body io.Reader
	if value != nil {
		data, err := json.Marshal(value)
		if err != nil {
			return err
		}
		body = bytes.NewReader(data)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+path, body)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")
	res, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, protocol.MaxResponse+1))
	if err != nil {
		return err
	}
	if len(data) > protocol.MaxResponse {
		return errors.New("BMP response exceeds size limit")
	}
	if res.StatusCode != 200 && res.StatusCode != 201 {
		var p protocol.Problem
		if json.Unmarshal(data, &p) != nil || len(p.Error) > 64 {
			p.Error = ""
		}
		return &RelayError{res.StatusCode, p.Error}
	}
	return json.Unmarshal(data, result)
}

func (c *Client) Info(ctx context.Context) (protocol.Info, error) {
	var info protocol.Info
	err := c.request(ctx, "GET", "/v1/info", nil, &info)
	if err == nil && info.Network != c.network {
		err = errors.New("BMP relay network mismatch")
	}
	return info, err
}

func (c *Client) PublishMemo(ctx context.Context, record bmp.Record) (string, error) {
	id, err := bmp.RecordID(record)
	if err != nil || record.Network != c.network {
		return "", bmp.ErrInvalid
	}
	var reply protocol.Publication
	if err = c.request(ctx, "POST", "/v1/memos", record, &reply); err != nil {
		return "", err
	}
	if reply.ID != id {
		return "", errors.New("BMP relay returned an incorrect record ID")
	}
	return id, nil
}

func (c *Client) FetchMemos(ctx context.Context, lookup protocol.Lookup) (protocol.Page, error) {
	if !lookup.Valid() {
		return protocol.Page{}, errors.New("invalid BMP lookup")
	}
	path := "/v1/memos/" + lookup.TxID
	if lookup.Vout != nil {
		path += "/" + strconv.FormatUint(uint64(*lookup.Vout), 10)
	}
	if lookup.After != "" {
		path += "?after=" + lookup.After
	}
	var page protocol.Page
	if err := c.request(ctx, "GET", path, nil, &page); err != nil {
		return protocol.Page{}, err
	}
	return page, c.validatePage(lookup, page)
}

func (c *Client) FetchMemosBatch(ctx context.Context, lookups []protocol.Lookup) ([]protocol.Page, error) {
	if len(lookups) == 0 || len(lookups) > protocol.MaxBatch {
		return nil, errors.New("invalid BMP batch size")
	}
	for _, lookup := range lookups {
		if !lookup.Valid() {
			return nil, errors.New("invalid BMP lookup")
		}
	}
	var reply protocol.Batch
	if err := c.request(ctx, "POST", "/v1/memos/query", protocol.Query{Lookups: lookups}, &reply); err != nil {
		return nil, err
	}
	if len(reply.Pages) != len(lookups) {
		return nil, errors.New("BMP response does not match request")
	}
	for i, page := range reply.Pages {
		if err := c.validatePage(lookups[i], page); err != nil {
			return nil, err
		}
	}
	return reply.Pages, nil
}

func (c *Client) validatePage(lookup protocol.Lookup, page protocol.Page) error {
	if page.Records == nil || len(page.Records) > protocol.PageSize {
		return errors.New("invalid BMP page")
	}
	previous := lookup.After
	for _, entry := range page.Records {
		id, err := bmp.RecordID(entry.Record)
		if err != nil || id != entry.ID || id <= previous || entry.Record.Network != c.network ||
			entry.Record.TxID != lookup.TxID || (lookup.Vout != nil && entry.Record.Vout != *lookup.Vout) {
			return errors.New("invalid BMP page entry")
		}
		previous = id
	}
	if page.Next != "" && (len(page.Records) != protocol.PageSize || page.Next != previous) {
		return errors.New("invalid BMP cursor")
	}
	return nil
}

// PublishToRelays reports one result per relay, in input order. Reuse the record
// for retries and across relays so recipients can deduplicate by record ID.
func PublishToRelays(ctx context.Context, relays []*Client, record bmp.Record) []error {
	results := make([]error, len(relays))
	for i, relay := range relays {
		_, results[i] = relay.PublishMemo(ctx, record)
	}
	return results
}

// MergePages deduplicates pages already validated by Client. Keep separate
// per-relay cursors when querying further pages.
func MergePages(pages ...protocol.Page) []protocol.Entry {
	seen := make(map[string]bool)
	var records []protocol.Entry
	for _, page := range pages {
		for _, entry := range page.Records {
			if !seen[entry.ID] {
				records = append(records, entry)
				seen[entry.ID] = true
			}
		}
	}
	return records
}
