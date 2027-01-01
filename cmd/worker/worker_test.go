package main

import (
	"database/sql"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"slices"
	"testing"
)

// useWorkerDatabase points both worker databases at TEST_DATABASE_URL with empty
// temporary tables, which shadow real ones, so no stored data is touched. The
// test is skipped without that variable.
func useWorkerDatabase(t *testing.T) {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db, err := sql.Open("postgres", url)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	// Temporary tables exist on one connection only.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	previousConfig, previousOutbox := ConfigDB, OutboxDB
	ConfigDB, OutboxDB = db, db
	t.Cleanup(func() {
		ConfigDB, OutboxDB = previousConfig, previousOutbox
		if err := db.Close(); err != nil {
			t.Errorf("close test database: %v", err)
		}
	})

	if _, err := db.Exec(`
		CREATE TEMP TABLE users (id INT, role TEXT, is_active BOOLEAN);
		CREATE TEMP TABLE instances (instance_id TEXT, circle TEXT);
		CREATE TEMP TABLE user_instances (user_id INT, instance_id TEXT);
		CREATE TEMP TABLE webhook_deliveries (id BIGSERIAL, kind TEXT, source TEXT, body TEXT, attempts INT DEFAULT 0, held_until TIMESTAMPTZ);
		CREATE TEMP TABLE outbox_worker_config (id INT, worker_name TEXT, webhook_url TEXT, webhook_secret TEXT, user_id INT, application TEXT, message_type TEXT DEFAULT 'direct', enabled BOOLEAN DEFAULT true, allow_media BOOLEAN DEFAULT false);
		CREATE TEMP TABLE worker_system_logs (worker_id INT, worker_name TEXT, level TEXT, message TEXT);
		CREATE TEMP TABLE outbox (
			id_outbox BIGSERIAL, destination TEXT, messages TEXT, status INT DEFAULT 0, application TEXT,
			table_id TEXT, file TEXT, client_id INT, from_number TEXT, msg_error TEXT, error_count INT DEFAULT 0,
			insertDateTime TIMESTAMPTZ DEFAULT NOW(), sendingDateTime TIMESTAMPTZ, claimed_at TIMESTAMPTZ);`); err != nil {
		t.Fatalf("create tables: %v", err)
	}
}

// serveInstances starts an API that answers every request with the given body.
func serveInstances(t *testing.T, body string) *CharonClient {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if _, err := io.WriteString(w, body); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return NewCharonClient(server.URL, "key")
}

// Two users can name their circles alike. A message must leave only from an
// instance that is assigned to the owner of the worker config. A user must not
// join the pool of an admin by giving their own circle the same name.
func TestWorkerUsesOnlyInstancesOfTheConfigOwner(t *testing.T) {
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (1, 'admin', true), (2, 'admin', true), (3, 'admin', false),
			(7, 'user', true), (8, 'user', true), (9, 'viewer', true), (10, 'user', false);
		INSERT INTO instances VALUES ('of-1', 'sales'), ('of-7', 'sales'), ('of-8', 'sales');
		INSERT INTO user_instances VALUES (1, 'of-1'), (3, 'of-1'), (7, 'of-7'), (8, 'of-8'), (9, 'of-7'), (10, 'of-7');`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	client := serveInstances(t, `{"success":true,"data":{"instances":[
		{"instanceId":"of-1","circle":"sales","used":true,"status":"online","isConnected":true},
		{"instanceId":"of-7","circle":"sales","used":true,"status":"online","isConnected":true},
		{"instanceId":"of-8","circle":"sales","used":true,"status":"online","isConnected":true}]}}`)

	for owner, want := range map[int][]string{
		1:  {"of-1"},
		2:  nil, // an admin without an assigned account
		3:  nil, // an inactive admin may not send
		7:  {"of-7"},
		8:  {"of-8"},
		9:  nil, // a viewer may not send
		10: nil, // an inactive account may not send
	} {
		w := NewWorkerInstance(WorkerConfig{UserID: owner, Circle: "sales"}, client)
		var used []string
		for range 4 {
			if inst, err := w.pickInstance(); err == nil && !slices.Contains(used, inst.InstanceID) {
				used = append(used, inst.InstanceID)
			}
		}
		slices.Sort(used)
		if !slices.Equal(used, want) {
			t.Errorf("owner %d sends from %v, want %v", owner, used, want)
		}
	}
}
