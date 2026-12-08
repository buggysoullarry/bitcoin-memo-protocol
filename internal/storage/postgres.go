package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/buggysoullarry/bitcoin-memo-protocol/migrations"
	"github.com/buggysoullarry/bitcoin-memo-protocol/pkg/protocol"
	_ "github.com/jackc/pgx/v5/stdlib"
)

var ErrFull = errors.New("relay storage is full")

type Store struct{ db *sql.DB }

func Open(ctx context.Context, dsn string) (*Store, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(12)
	tx, err := db.BeginTx(ctx, nil)
	if err == nil {
		defer tx.Rollback()
		_, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(43471731)")
		if err == nil {
			_, err = tx.ExecContext(ctx, migrations.Initial)
		}
		if err == nil {
			err = tx.Commit()
		}
	}
	if err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error                     { return s.db.Close() }
func (s *Store) Health(ctx context.Context) error { return s.db.PingContext(ctx) }
func (s *Store) Prune(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM bmp_records WHERE expires_at <= clock_timestamp()")
	return err
}

func (s *Store) Put(ctx context.Context, entry protocol.Entry, retention time.Duration, capacity int) (bool, error) {
	data, err := json.Marshal(entry.Record)
	if err != nil {
		return false, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer tx.Rollback()
	// Serialize the capacity check and insert across processes using this database.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock(43471731)"); err != nil {
		return false, err
	}
	var exists bool
	err = tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM bmp_records WHERE id=$1 AND expires_at > clock_timestamp())", entry.ID).Scan(&exists)
	if err != nil || exists {
		return false, err
	}
	var count int
	err = tx.QueryRowContext(ctx, "SELECT count(*) FROM bmp_records WHERE expires_at > clock_timestamp()").Scan(&count)
	if err != nil {
		return false, err
	}
	if count >= capacity {
		return false, ErrFull
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO bmp_records (id, network, txid, vout, expires_at, record)
  VALUES ($1,$2,$3,$4,clock_timestamp()+($5::bigint * interval '1 second'),$6)
  ON CONFLICT (id) DO UPDATE SET expires_at=EXCLUDED.expires_at`,
		entry.ID, entry.Record.Network, entry.Record.TxID, int64(entry.Record.Vout), int64(retention/time.Second), data)
	if err != nil {
		return false, err
	}
	return true, tx.Commit()
}

func (s *Store) Fetch(ctx context.Context, network string, lookup protocol.Lookup) (protocol.Page, error) {
	args := []any{network, lookup.TxID, lookup.After, protocol.PageSize + 1}
	query := "SELECT id, record FROM bmp_records WHERE network=$1 AND txid=$2 AND id>$3 AND expires_at > clock_timestamp()"
	if lookup.Vout != nil {
		query += " AND vout=$5"
		args = append(args, int64(*lookup.Vout))
	}
	rows, err := s.db.QueryContext(ctx, query+" ORDER BY id LIMIT $4", args...)
	if err != nil {
		return protocol.Page{}, err
	}
	defer rows.Close()
	page := protocol.Page{Records: make([]protocol.Entry, 0)}
	for rows.Next() {
		var entry protocol.Entry
		var data []byte
		if err = rows.Scan(&entry.ID, &data); err != nil {
			return protocol.Page{}, err
		}
		if len(page.Records) == protocol.PageSize {
			page.Next = page.Records[len(page.Records)-1].ID
			break
		}
		if err = json.Unmarshal(data, &entry.Record); err != nil {
			return protocol.Page{}, err
		}
		page.Records = append(page.Records, entry)
	}
	return page, rows.Err()
}
