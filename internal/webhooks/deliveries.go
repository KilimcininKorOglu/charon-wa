// Package webhooks keeps the webhook deliveries that have no result yet in the
// database, so that the end of a process does not lose them. The API and the outbox
// worker both use it, each with its own kind.
package webhooks

import (
	"context"
	"database/sql"
	"time"
)

// Kinds of a delivery. Each process sends only its own kind.
const (
	KindIncoming = "incoming" // the API sends it, and Source is the instance ID
	KindCallback = "callback" // the worker sends it, and Source is the worker config ID
)

// hold is how long a delivery belongs to the process that touched it last. It is longer
// than the longest pause between two attempts plus one attempt.
const hold = time.Minute

// resumeLimit bounds how many deliveries one call of Abandoned returns.
const resumeLimit = 100

const queryTimeout = 5 * time.Second

// Delivery is a message for a receiver. It holds no address and no secret, because both
// can change before the next attempt.
type Delivery struct {
	ID       int64 // 0 when the database did not take it
	Source   string
	Body     []byte
	Attempts int // finished attempts
}

// Store reads and writes the deliveries of one kind.
type Store struct {
	DB   *sql.DB
	Kind string
}

// Add stores a delivery before its first attempt.
func (s Store) Add(source string, body []byte) (int64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	var id int64
	err := s.DB.QueryRowContext(ctx, `
		INSERT INTO webhook_deliveries (kind, source, body, held_until)
		VALUES ($1, $2, $3, NOW() + $4 * INTERVAL '1 second') RETURNING id
	`, s.Kind, source, string(body), hold.Seconds()).Scan(&id)
	return id, err
}

// Failed counts an attempt and keeps the delivery for this process.
func (s Store) Failed(id int64) error {
	return s.exec(`
		UPDATE webhook_deliveries SET attempts = attempts + 1, held_until = NOW() + $2 * INTERVAL '1 second'
		WHERE id = $1
	`, id, hold.Seconds())
}

// Remove deletes a delivery that has its result.
func (s Store) Remove(id int64) error {
	return s.exec(`DELETE FROM webhook_deliveries WHERE id = $1`, id)
}

func (s Store) exec(query string, args ...any) error {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	_, err := s.DB.ExecContext(ctx, query, args...)
	return err
}

// Abandoned takes over the deliveries whose process ended, oldest first. No two
// processes get the same one.
func (s Store) Abandoned() ([]Delivery, error) {
	ctx, cancel := context.WithTimeout(context.Background(), queryTimeout)
	defer cancel()
	rows, err := s.DB.QueryContext(ctx, `
		WITH taken AS (
			UPDATE webhook_deliveries SET held_until = NOW() + $2 * INTERVAL '1 second'
			WHERE id IN (
				SELECT id FROM webhook_deliveries WHERE kind = $1 AND held_until < NOW()
				ORDER BY id LIMIT $3 FOR UPDATE SKIP LOCKED
			)
			RETURNING id, source, body, attempts
		)
		SELECT id, source, body, attempts FROM taken ORDER BY id
	`, s.Kind, hold.Seconds(), resumeLimit)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var deliveries []Delivery
	for rows.Next() {
		var d Delivery
		if err := rows.Scan(&d.ID, &d.Source, &d.Body, &d.Attempts); err != nil {
			return nil, err
		}
		deliveries = append(deliveries, d)
	}
	return deliveries, rows.Err()
}
