package main

import (
	"database/sql"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// serveUncheckedNumber starts an API whose number check always fails and counts
// the sends.
func serveUncheckedNumber(t *testing.T) (*CharonClient, *atomic.Int32) {
	t.Helper()
	var sends atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := connectedList
		if strings.HasPrefix(r.URL.Path, "/api/send") {
			sends.Add(1)
			w.WriteHeader(http.StatusInternalServerError)
			body = `{"success":false,"message":"Failed to verify phone number","error":{"code":"VERIFICATION_FAILED"}}`
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return NewCharonClient(server.URL, "key"), &sends
}

func outboxStatus(t *testing.T) int {
	t.Helper()
	var status int
	if err := OutboxDB.QueryRow(`SELECT status FROM outbox`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	return status
}

// WhatsApp did not check the number, so nothing was sent and the number can be
// right. The message waits, the worker gives WhatsApp time, and a number whose
// check never works does not hold back the queue for good.
func TestUncheckedNumberIsTriedAgainWithALimit(t *testing.T) {
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7');
		INSERT INTO outbox (destination, messages, application, client_id) VALUES ('+905550000000', 'm', 'crm', 7)`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	callbackURL, callbacks := serveCallback(t)
	client, sends := serveUncheckedNumber(t)
	w := NewWorkerInstance(WorkerConfig{
		UserID: 7, Circle: "sales", Application: "*", MessageType: "direct",
		WebhookURL: sql.NullString{String: callbackURL, Valid: true},
	}, client)

	w.runCycle()
	w.runCycle()
	if status := outboxStatus(t); status != 0 || sends.Load() != 1 {
		t.Fatalf("status = %d after %d sends, want a waiting message and a pause after one send", status, sends.Load())
	}
	checkCallback(t, callbacks, false)

	for range 20 {
		w.pauseUntil = time.Time{}
		w.runCycle()
	}
	if status := outboxStatus(t); status != 2 || sends.Load() != 10 {
		t.Errorf("status = %d after %d sends, want failed after 10", status, sends.Load())
	}
	checkCallback(t, callbacks, true)
}
