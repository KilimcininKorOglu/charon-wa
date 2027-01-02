package main

import (
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// sendRequest is one send call that reached the API stub.
type sendRequest struct {
	path string
	body map[string]string
}

// recordSends starts an API stub that accepts every send and records it.
func recordSends(t *testing.T) (*CharonClient, *[]sendRequest) {
	t.Helper()
	var sends []sendRequest
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := connectedList
		if strings.HasPrefix(r.URL.Path, "/api/send") {
			reply = `{"success":true}`
			request := sendRequest{path: r.URL.Path}
			if err := json.NewDecoder(r.Body).Decode(&request.body); err != nil {
				t.Errorf("send body: %v", err)
			}
			sends = append(sends, request)
		}
		if _, err := io.WriteString(w, reply); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return NewCharonClient(server.URL, "key"), &sends
}

// deliverFile runs one cycle for a message with a file and returns its stored
// status and error.
func deliverFile(t *testing.T, config WorkerConfig, client *CharonClient) (int, string) {
	t.Helper()
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7');`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	destination := "+905550000000"
	if config.MessageType == "group" {
		destination = "120363000000000000@g.us"
	}
	if _, err := OutboxDB.Exec(`INSERT INTO outbox (destination, messages, application, client_id, file)
		VALUES ($1, 'invoice text', 'crm', 7, 'https://example.com/invoice.pdf')`, destination); err != nil {
		t.Fatalf("seed message: %v", err)
	}
	config.UserID, config.Circle, config.Application = 7, "sales", "*"
	NewWorkerInstance(config, client).runCycle()

	var status int
	var reason string
	if err := OutboxDB.QueryRow(`SELECT status, COALESCE(msg_error, '') FROM outbox`).Scan(&status, &reason); err != nil {
		t.Fatal(err)
	}
	return status, reason
}

// Both media endpoints of the API read the text of the message from "caption".
func TestFileIsSentWithItsText(t *testing.T) {
	for messageType, path := range map[string]string{
		"direct": "/api/send/of-7/media-url",
		"group":  "/api/send-group/of-7/media-url",
	} {
		client, sends := recordSends(t)
		if status, reason := deliverFile(t, WorkerConfig{MessageType: messageType, AllowMedia: true}, client); status != 1 {
			t.Errorf("%s: status %d with error %q, want 1", messageType, status, reason)
		}
		if len(*sends) != 1 {
			t.Fatalf("%s: %d sends, want 1", messageType, len(*sends))
		}
		got := (*sends)[0]
		if got.path != path || got.body["caption"] != "invoice text" || got.body["mediaUrl"] != "https://example.com/invoice.pdf" {
			t.Errorf("%s: sent %v, want the file and its caption to %s", messageType, got, path)
		}
	}
}

// A message whose file may not be sent fails with a reason. Its text must not
// go out alone, because the sender would see "sent".
func TestFileIsNeverDroppedSilently(t *testing.T) {
	client, sends := recordSends(t)
	callbackURL, callbacks := serveCallback(t)
	status, reason := deliverFile(t, WorkerConfig{
		MessageType: "direct",
		WebhookURL:  sql.NullString{String: callbackURL, Valid: true},
	}, client)
	if len(*sends) != 0 {
		t.Errorf("sent %v, want nothing", *sends)
	}
	if status != 2 || !strings.Contains(reason, "media is not allowed") {
		t.Errorf("status %d with error %q, want 2 with the reason", status, reason)
	}
	checkCallback(t, callbacks, true)
}
