package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// brokenSends starts an API with one connected instance. A send gets the answer, or
// none at all when it is empty.
func brokenSends(t *testing.T, answer string) *httptest.Server {
	t.Helper()
	ended := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := answer
		if !strings.HasPrefix(r.URL.Path, "/api/send") {
			body = connectedList
		}
		if body == "" {
			<-ended
			return
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(ended) })
	return server
}

// errorTexts starts the webhook receiver of a customer and returns its URL and the
// error texts that it received.
func errorTexts(t *testing.T) (string, <-chan string) {
	t.Helper()
	texts := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var payload struct {
			Data struct {
				Error string `json:"error_msg"`
			} `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("callback body: %v", err)
		}
		texts <- payload.Data.Error
	}))
	t.Cleanup(server.Close)
	previous := workerWebhookClient
	workerWebhookClient = server.Client()
	t.Cleanup(func() { workerWebhookClient = previous })
	return server.URL, texts
}

// The owner of a message and the receiver of the webhook have no business with the
// internal address of the API. The operator still finds it in the log.
func TestMessageErrorNamesNoInternalAddress(t *testing.T) {
	previous := sendHTTPClient
	sendHTTPClient = &http.Client{Timeout: 200 * time.Millisecond}
	t.Cleanup(func() { sendHTTPClient = previous })

	for name, sendAnswer := range map[string]string{"no answer in time": "", "no JSON": "<html>"} {
		t.Run(name, func(t *testing.T) {
			useWorkerDatabase(t)
			api := brokenSends(t, sendAnswer)
			callbackURL, texts := errorTexts(t)
			if _, err := ConfigDB.Exec(`
				INSERT INTO users VALUES (7, 'user', true);
				INSERT INTO instances VALUES ('of-7', 'sales');
				INSERT INTO user_instances VALUES (7, 'of-7');
				INSERT INTO outbox (destination, messages, application, client_id) VALUES ('+905550000000', 'm', 'crm', 7)`); err != nil {
				t.Fatal(err)
			}
			logged := captureLog(t)
			NewWorkerInstance(WorkerConfig{
				UserID: 7, Circle: "sales", Application: "*", MessageType: "direct",
				WebhookURL: sql.NullString{String: callbackURL, Valid: true},
			}, NewCharonClient(api.URL, "key")).runCycle()

			var status int
			var stored string
			if err := OutboxDB.QueryRow(`SELECT status, msg_error FROM outbox`).Scan(&status, &stored); err != nil {
				t.Fatal(err)
			}
			callback := <-texts
			for where, text := range map[string]string{"stored": stored, "webhook": callback} {
				if text == "" || strings.Contains(text, "127.0.0.1") || strings.Contains(text, "invalid character") {
					t.Errorf("%s error = %q, want a text without internal details", where, text)
				}
			}
			if status != 2 || !strings.Contains(logged.String(), "Error calling API (Instance of-7)") {
				t.Errorf("status = %d, log = %q, want 2 and the details for the operator", status, logged)
			}
		})
	}
}
