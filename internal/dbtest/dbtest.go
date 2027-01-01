// Package dbtest provides database/sql stubs for tests that need a database
// failure which a real server does not produce on demand.
package dbtest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"strings"
	"testing"

	"charon/database"
)

// ErrInterrupted is the read error of an interrupted query.
var ErrInterrupted = errors.New("connection lost while reading rows")

// InterruptReads replaces database.AppDB until the test ends. A query whose
// text contains the fragment starts well and then loses its connection while
// the rows are read. Every other query returns no rows.
func InterruptReads(t *testing.T, fragment string) {
	t.Helper()
	replaceAppDB(t, connector{fragment: fragment})
}

// RefuseWrites replaces database.AppDB until the test ends. Every read returns
// no rows, and every write or transaction fails the test.
func RefuseWrites(t *testing.T) {
	t.Helper()
	replaceAppDB(t, connector{onWrite: func(query string) {
		t.Errorf("unexpected write: %s", strings.Join(strings.Fields(query), " "))
	}})
}

func replaceAppDB(t *testing.T, c connector) {
	t.Helper()
	previous := database.AppDB
	stub := sql.OpenDB(c)
	database.AppDB = stub
	t.Cleanup(func() {
		database.AppDB = previous
		if err := stub.Close(); err != nil {
			t.Errorf("close stub database: %v", err)
		}
	})
}

type connector struct {
	fragment string
	onWrite  func(query string) // nil when the test does not watch writes
}

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn(c), nil }
func (c connector) Driver() driver.Driver                        { return nil }

type conn connector

// reportWrite passes a statement that can change data to the watching test.
func (c conn) reportWrite(query string) {
	if c.onWrite != nil && !strings.HasPrefix(strings.ToUpper(strings.TrimSpace(query)), "SELECT") {
		c.onWrite(query)
	}
}

func (c conn) Close() error { return nil }

// Prepare also receives every Exec, because the stub has no Exec of its own.
func (c conn) Prepare(query string) (driver.Stmt, error) {
	c.reportWrite(query)
	return nil, errors.New("prepare is not supported by the stub")
}
func (c conn) Begin() (driver.Tx, error) {
	c.reportWrite("BEGIN")
	return nil, errors.New("transactions are not supported by the stub")
}

func (c conn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	c.reportWrite(query)
	if c.fragment != "" && strings.Contains(query, c.fragment) {
		return rows{ErrInterrupted}, nil
	}
	return rows{io.EOF}, nil
}

type rows struct{ end error }

func (r rows) Columns() []string         { return nil }
func (r rows) Close() error              { return nil }
func (r rows) Next([]driver.Value) error { return r.end }
