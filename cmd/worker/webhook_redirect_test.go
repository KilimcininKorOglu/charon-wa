package main

import (
	"bytes"
	"database/sql"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The worker must not report a callback as sent when a redirect dropped its body.
func TestRedirectedCallbackIsNotReportedAsSent(t *testing.T) {
	methods := ""
	mux := http.NewServeMux()
	mux.Handle("/old", http.RedirectHandler("/new", http.StatusMovedPermanently))
	mux.HandleFunc("/new", func(_ http.ResponseWriter, r *http.Request) { methods += r.Method })
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)

	// The real client refuses the loopback address of the test server.
	previous, client := workerWebhookClient, *workerWebhookClient
	client.Transport = nil
	workerWebhookClient = &client
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() {
		workerWebhookClient = previous
		log.SetOutput(output)
	})

	NewWorkerInstance(WorkerConfig{
		WebhookURL: sql.NullString{String: server.URL + "/old", Valid: true},
	}, nil).sendWebhook(&OutboxMessage{ID: 1}, 1, "success", "", "")

	if methods != "" {
		t.Errorf("the target of the redirect got a %s without the callback", methods)
	}
	if line := logged.String(); !strings.Contains(line, "301") || strings.Contains(line, "successfully") {
		t.Errorf("log = %q, want the status and no success", line)
	}
}
