package service

import (
	"bytes"
	"database/sql"
	"log"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"charon/database"
	"charon/internal/webhooks"
)

// captureLog returns what is logged until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(output) })
	return logged
}

// serveWebhook answers each delivery with the status and returns the URL.
func serveWebhook(t *testing.T, status int) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(status) }))
	t.Cleanup(server.Close)
	// The real client refuses the loopback address of the test server.
	previous := webhookHTTPClient
	webhookHTTPClient = server.Client()
	t.Cleanup(func() { webhookHTTPClient = previous })
	return server.URL
}

// A refused message is lost for the customer system. Only the log can tell the
// operator that, and a delivered message must not look refused.
func TestRefusedWebhookIsLogged(t *testing.T) {
	for status, refused := range map[int]bool{401: true, 404: true, 304: true, 200: false, 204: false} {
		url := serveWebhook(t, status)
		logged := captureLog(t)
		deliverWebhook(&WebhookConfig{URL: url}, webhooks.Delivery{Source: "inst-1", Body: []byte("{}")})

		line := logged.String()
		if !refused && line != "" {
			t.Errorf("status %d: log = %q, want nothing", status, line)
		}
		if refused && (!strings.Contains(line, "inst-1") || !strings.Contains(line, strconv.Itoa(status))) {
			t.Errorf("status %d: log = %q, want the instance and the status", status, line)
		}
	}
}

// The log reports a delivery only when one started, and names an unreadable
// config, because the message is lost then.
func TestWebhookLogFollowsTheDelivery(t *testing.T) {
	closed, err := sql.Open("postgres", "")
	if err != nil {
		t.Fatal(err)
	}
	if err := closed.Close(); err != nil {
		t.Fatal(err)
	}
	previous := database.AppDB
	database.AppDB = closed
	t.Cleanup(func() { database.AppDB = previous })

	logged := captureLog(t)
	SendIncomingMessageWebhook("unreadable", map[string]any{})
	if line := logged.String(); !strings.Contains(line, "unreadable") || !strings.Contains(line, "database is closed") || strings.Contains(line, "started") {
		t.Errorf("unreadable config: log = %q, want the instance and the error", line)
	}

	webhookCacheMutex.Lock()
	webhookCache["without-url"] = &WebhookConfig{ExpiresAt: time.Now().Add(time.Minute)}
	webhookCacheMutex.Unlock()
	t.Cleanup(func() { InvalidateWebhookCache("without-url") })
	logged.Reset()
	SendIncomingMessageWebhook("without-url", map[string]any{})
	if line := logged.String(); line != "" {
		t.Errorf("no webhook URL: log = %q, want nothing", line)
	}
}
