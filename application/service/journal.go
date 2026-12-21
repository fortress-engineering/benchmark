// A journal is scoped to one test installation (one database). Each row
// contains the complete response for byte-exact request-key retries.
package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

const schema = `
CREATE TABLE IF NOT EXISTS order_requests (
 seq bigint PRIMARY KEY CHECK(seq>0),
 request_key text UNIQUE NOT NULL,
 body bytea NOT NULL,
 reply bytea NOT NULL
);
ALTER TABLE order_requests ADD COLUMN IF NOT EXISTS revision int NOT NULL DEFAULT 1;`

var errConflict = errors.New("request key already used")

type service struct {
	url      string
	profile  string
	gate     chan struct{}
	process  *processor
	position int64
}

func (s *service) reset() {
	if s.process != nil {
		s.process.stop()
	}
	s.process = nil
	s.position = 0
}

func (s *service) transact(ctx context.Context, key string, body []byte) (out []byte, err error) {
	select {
	case s.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-s.gate }()
	db, err := pgx.Connect(ctx, s.url)
	if err != nil {
		return nil, err
	}
	defer db.Close(context.Background())
	tx, err := db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	// Serialize across replicas as well as within this process.
	if _, err = tx.Exec(ctx, "LOCK TABLE order_requests IN EXCLUSIVE MODE"); err != nil {
		return nil, err
	}
	// Any error from here can leave the child ahead of durable storage.
	defer func() {
		if err != nil {
			s.reset()
		}
	}()
	if s.process == nil {
		s.process, err = start(s.profile)
		if err != nil {
			return nil, err
		}
	}
	if err = s.replay(ctx, tx); err != nil {
		return nil, err
	}
	var old []byte
	err = tx.QueryRow(ctx, "SELECT body,reply FROM order_requests WHERE request_key=$1", key).Scan(&old, &out)
	if err == nil {
		if !bytes.Equal(old, body) {
			return nil, errConflict
		}
		return out, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	out, err = s.process.call(ctx, body)
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, "INSERT INTO order_requests(seq,request_key,body,reply,revision) VALUES($1,$2,$3,$4,1)", s.position+1, key, body, out)
	if err != nil {
		return nil, err
	}
	if err = tx.Commit(ctx); err != nil {
		return nil, err
	}
	s.position++
	return out, nil
}

func (s *service) replay(ctx context.Context, tx pgx.Tx) error {
	rows, err := tx.Query(ctx, "SELECT seq,body,reply,revision FROM order_requests WHERE seq>$1 ORDER BY seq", s.position)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var n int64
		var revision int
		var body, expected []byte
		if err := rows.Scan(&n, &body, &expected, &revision); err != nil {
			return err
		}
		if revision != 1 || n != s.position+1 {
			return fmt.Errorf("unsupported journal at %d", n)
		}
		actual, err := s.process.call(ctx, body)
		if err != nil {
			return err
		}
		if !bytes.Equal(expected, actual) {
			return fmt.Errorf("replay divergence at %d", n)
		}
		s.position = n
	}
	return rows.Err()
}
