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
	previous := database.AppDB
	stub := sql.OpenDB(connector{fragment})
	database.AppDB = stub
	t.Cleanup(func() {
		database.AppDB = previous
		if err := stub.Close(); err != nil {
			t.Errorf("close stub database: %v", err)
		}
	})
}

type connector struct{ fragment string }

func (c connector) Connect(context.Context) (driver.Conn, error) { return conn(c), nil }
func (c connector) Driver() driver.Driver                        { return nil }

type conn struct{ fragment string }

func (c conn) Close() error { return nil }
func (c conn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("prepare is not supported by the stub")
}
func (c conn) Begin() (driver.Tx, error) {
	return nil, errors.New("transactions are not supported by the stub")
}

func (c conn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	if strings.Contains(query, c.fragment) {
		return rows{ErrInterrupted}, nil
	}
	return rows{io.EOF}, nil
}

type rows struct{ end error }

func (r rows) Columns() []string         { return nil }
func (r rows) Close() error              { return nil }
func (r rows) Next([]driver.Value) error { return r.end }
