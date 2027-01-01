package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"charon/config"
	"charon/database"
	"charon/internal/dbtest"
)

// receiveWebhooks gives instance "a" a receiver with the secret "s", turns webhooks on
// and returns each message that arrives. The receiver answers with the status.
func receiveWebhooks(t *testing.T, status int) <-chan string {
	t.Helper()
	dbtest.UseSchema(t)
	received := make(chan string, 8)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read body: %v", err)
		}
		if r.Header.Get("X-Charon-Signature") == "" {
			t.Error("the message has no signature")
		}
		w.WriteHeader(status)
		received <- string(body)
	}))
	t.Cleanup(server.Close)
	// The real client refuses the loopback address of the test server.
	previousClient, previousFlag, previousPauses := webhookHTTPClient, config.EnableWebhook, webhookRetryBackoffs
	webhookHTTPClient, config.EnableWebhook = server.Client(), true
	webhookRetryBackoffs = []time.Duration{time.Millisecond, time.Millisecond, time.Millisecond}
	InvalidateWebhookCache("a")
	t.Cleanup(func() {
		webhookHTTPClient, config.EnableWebhook, webhookRetryBackoffs = previousClient, previousFlag, previousPauses
		InvalidateWebhookCache("a")
		InvalidateWebhookCache("silent")
	})
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, status, webhook_url, webhook_secret) VALUES ('a', 'online', $1, 's'), ('silent', 'online', NULL, NULL)`, server.URL)
	return received
}

// collect returns what arrives until nothing comes for half a second.
func collect(received <-chan string) map[string]int {
	got := map[string]int{}
	for {
		select {
		case body := <-received:
			got[body]++
		case <-time.After(500 * time.Millisecond):
			return got
		}
	}
}

// An update of Charon ends the process while messages wait for a retry. The next
// process must deliver them, or the system of the customer never gets them.
func TestWebhookOfAnEndedProcessIsDelivered(t *testing.T) {
	received := receiveWebhooks(t, http.StatusOK)
	dbtest.MustExec(t, `INSERT INTO webhook_deliveries (kind, source, body, attempts, held_until) VALUES
		('incoming', 'a', 'waiting', 2, NOW() - INTERVAL '1 second'),
		('incoming', 'silent', 'no receiver', 0, NOW() - INTERVAL '1 second'),
		('incoming', 'deleted', 'no instance', 0, NOW() - INTERVAL '1 second'),
		('incoming', 'a', 'of a running process', 0, NOW() + INTERVAL '1 minute'),
		('callback', 'a', 'of the worker', 0, NOW() - INTERVAL '1 second')`)

	resumeWebhooks()
	resumeWebhooks()
	if got := collect(received); len(got) != 1 || got["waiting"] != 1 {
		t.Errorf("delivered = %v, want the waiting message once", got)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM webhook_deliveries WHERE body IN ('of a running process', 'of the worker')`); n != 2 {
		t.Errorf("%d deliveries of others remain, want 2", n)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM webhook_deliveries`); n != 2 {
		t.Errorf("%d deliveries remain, want 2", n)
	}
}

// A restart must not give a dead receiver all attempts again.
func TestContinuedWebhookHasOnlyItsRemainingAttempts(t *testing.T) {
	received := receiveWebhooks(t, http.StatusServiceUnavailable)
	dbtest.MustExec(t, `INSERT INTO webhook_deliveries (kind, source, body, attempts, held_until) VALUES ('incoming', 'a', 'x', 2, NOW() - INTERVAL '1 second')`)
	resumeWebhooks()
	if got := collect(received); got["x"] != 2 {
		t.Errorf("%d attempts, want the 2 that are left of 4", got["x"])
	}
	if n := countRows(t, `SELECT COUNT(*) FROM webhook_deliveries`); n != 0 {
		t.Errorf("%d deliveries remain after the last attempt", n)
	}
}

// A message must be in the database while it waits for its next attempt.
func TestWaitingWebhookIsStored(t *testing.T) {
	received := receiveWebhooks(t, http.StatusServiceUnavailable)
	webhookRetryBackoffs = []time.Duration{2 * time.Second}
	SendIncomingMessageWebhook("a", map[string]any{"message": "hi"})
	<-received
	waitForRow(t, database.AppDB, `SELECT COUNT(*) FROM webhook_deliveries WHERE source = 'a' AND attempts = 1 AND held_until > NOW() + INTERVAL '30 seconds'`)
	<-received
	waitForRow(t, database.AppDB, `SELECT CASE WHEN COUNT(*) = 0 THEN 1 ELSE 0 END FROM webhook_deliveries`)
}

// Messages wait in the database, so a webhook that is switched off must not keep them.
func TestSwitchedOffWebhookKeepsNoMessages(t *testing.T) {
	received := receiveWebhooks(t, http.StatusOK)
	config.EnableWebhook = false
	dbtest.MustExec(t, `INSERT INTO webhook_deliveries (kind, source, body, held_until) VALUES ('incoming', 'a', 'x', NOW() - INTERVAL '1 second')`)
	resumeWebhooks()
	if got := collect(received); len(got) != 0 {
		t.Errorf("delivered = %v, want nothing", got)
	}
	if n := countRows(t, `SELECT COUNT(*) FROM webhook_deliveries`); n != 0 {
		t.Errorf("%d messages are kept", n)
	}
}
