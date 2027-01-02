package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

const (
	connectedList    = `{"success":true,"data":{"instances":[{"instanceId":"of-7","circle":"sales","used":true,"isConnected":true}]}}`
	disconnectedList = `{"success":true,"data":{"instances":[{"instanceId":"of-7","circle":"sales","used":true,"isConnected":false}]}}`
)

// answer is what the API stub returns for one path.
type answer struct {
	status int
	body   string
}

// serveAPI starts an API stub with one answer for the instance list and one for
// every send. A send without a status drops the connection after the request
// arrived, so the worker cannot know whether the message was sent.
func serveAPI(t *testing.T, list, send answer) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply := list
		if strings.HasPrefix(r.URL.Path, "/api/send") {
			reply = send
		}
		if reply.status == 0 {
			panic(http.ErrAbortHandler)
		}
		w.WriteHeader(reply.status)
		if _, err := io.WriteString(w, reply.body); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// serveCallback starts the webhook receiver of a customer and returns its URL
// and the status texts that it received.
func serveCallback(t *testing.T) (string, <-chan string) {
	t.Helper()
	received := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		var payload struct {
			Data struct {
				StatusText string `json:"status_text"`
			} `json:"data"`
		}
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("callback body: %v", err)
		}
		received <- payload.Data.StatusText
	}))
	t.Cleanup(server.Close)

	// The real client refuses the loopback address of the receiver.
	previous := workerWebhookClient
	workerWebhookClient = server.Client()
	t.Cleanup(func() { workerWebhookClient = previous })
	return server.URL, received
}

// checkCallback expects one "failed" callback for a failed message and none for
// a message that waits.
func checkCallback(t *testing.T, received <-chan string, failed bool) {
	t.Helper()
	want, limit := "", 100*time.Millisecond
	if failed {
		want, limit = "failed", 3*time.Second
	}

	got := ""
	select {
	case got = <-received:
	case <-time.After(limit):
	}
	if got != want {
		t.Errorf("callback = %q, want %q", got, want)
	}
}

// A temporary problem must not lose a message: it stays pending (0). A problem
// that a second attempt cannot solve, or that could deliver the message twice,
// fails it (2), and the customer's system gets a callback.
func TestOnlyPermanentProblemsFailAMessage(t *testing.T) {
	list := answer{http.StatusOK, connectedList}
	refusal := func(status int, code string) answer {
		return answer{status, fmt.Sprintf(`{"success":false,"message":"m","error":{"code":%q}}`, code)}
	}
	cases := map[string]struct {
		list, send  answer
		destination string
		apiDown     bool
		want        int
	}{
		"API is down":                {apiDown: true, want: 0},
		"instance list answers 503":  {list: answer{http.StatusServiceUnavailable, `{}`}, want: 0},
		"instance list answers 401":  {list: answer{http.StatusUnauthorized, `{"success":false}`}, want: 0},
		"no instance is connected":   {list: answer{http.StatusOK, disconnectedList}, want: 0},
		"instance just disconnected": {list: list, send: refusal(http.StatusBadRequest, "NOT_CONNECTED"), want: 0},
		"session just ended":         {list: list, send: refusal(http.StatusNotFound, "SESSION_NOT_FOUND"), want: 0},
		"send is rate limited":       {list: list, send: refusal(http.StatusTooManyRequests, "RATE_LIMITED"), want: 0},
		"number is not on WhatsApp":  {list: list, send: refusal(http.StatusBadRequest, "PHONE_NOT_REGISTERED"), want: 2},
		"WhatsApp refuses the send":  {list: list, send: refusal(http.StatusInternalServerError, "SEND_FAILED"), want: 2},
		"connection drops mid-send":  {list: list, want: 2},
		"number is invalid":          {list: list, destination: "12", want: 2},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			useWorkerDatabase(t)
			callbackURL, callbacks := serveCallback(t)
			api := serveAPI(t, tc.list, tc.send)
			if tc.apiDown {
				api.Close()
			}
			if tc.destination == "" {
				tc.destination = "+905550000000"
			}
			if _, err := ConfigDB.Exec(`
				INSERT INTO users VALUES (7, 'user', true);
				INSERT INTO instances VALUES ('of-7', 'sales');
				INSERT INTO user_instances VALUES (7, 'of-7');`); err != nil {
				t.Fatalf("seed: %v", err)
			}
			if _, err := OutboxDB.Exec(`INSERT INTO outbox (destination, messages, application, client_id) VALUES ($1, 'm', 'crm', 7)`, tc.destination); err != nil {
				t.Fatalf("seed message: %v", err)
			}

			w := NewWorkerInstance(WorkerConfig{
				UserID: 7, Circle: "sales", Application: "*", MessageType: "direct",
				WebhookURL: sql.NullString{String: callbackURL, Valid: true},
			}, NewCharonClient(api.URL, "key"))
			w.runCycle()

			var status int
			if err := OutboxDB.QueryRow(`SELECT status FROM outbox`).Scan(&status); err != nil {
				t.Fatal(err)
			}
			if status != tc.want {
				t.Errorf("status = %d, want %d", status, tc.want)
			}
			checkCallback(t, callbacks, tc.want == 2)
		})
	}
}

// The enqueue API accepts a message without an application and stores NULL. A
// worker for all applications sends it.
func TestMessageWithoutApplicationIsSent(t *testing.T) {
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7');
		INSERT INTO outbox (destination, messages, client_id) VALUES ('+905550000000', 'm', 7)`); err != nil {
		t.Fatalf("seed: %v", err)
	}
	client, sends := recordSends(t)
	NewWorkerInstance(WorkerConfig{UserID: 7, Circle: "sales", Application: "*", MessageType: "direct"}, client).runCycle()

	var status int
	if err := OutboxDB.QueryRow(`SELECT status FROM outbox`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != 1 || len(*sends) != 1 {
		t.Errorf("status %d after %d sends, want 1 after one send", status, len(*sends))
	}
}

// The worker repeats an attempt every few seconds, so the operator sees the
// reason of the wait once.
func TestWaitReasonIsReportedOnce(t *testing.T) {
	useWorkerDatabase(t)
	if _, err := OutboxDB.Exec(`INSERT INTO outbox (destination, messages, application, client_id) VALUES ('+905550000000', 'm', 'crm', 7)`); err != nil {
		t.Fatalf("seed message: %v", err)
	}
	api := serveAPI(t, answer{http.StatusOK, disconnectedList}, answer{})
	w := NewWorkerInstance(WorkerConfig{UserID: 7, Circle: "sales", Application: "*", MessageType: "direct"}, NewCharonClient(api.URL, "key"))
	logged := captureLog(t)
	for range 3 {
		w.runCycle()
	}

	if lines := strings.Count(logged.String(), "no connected and used instance in circle: sales"); lines != 1 {
		t.Errorf("the log names the reason %d times, want 1: %q", lines, logged)
	}
}

// The API returns at most 500 instances per page, and the worker needs all.
func TestInstanceListIsReadToTheEnd(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		var page, limit int
		if _, err := fmt.Sscan(query.Get("page")+" "+query.Get("limit"), &page, &limit); err != nil {
			page, limit = 1, 100 // the defaults of the API
		}
		limit = min(limit, 500)

		entries := make([]instanceEntry, 0, limit)
		for i := (page - 1) * limit; i < min(page*limit, 600); i++ {
			entries = append(entries, instanceEntry{InstanceID: fmt.Sprint(i), Circle: "sales", Used: true, IsConnected: true})
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"success": true, "data": map[string]any{"instances": entries}}); err != nil {
			t.Errorf("write API answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	instances, err := NewCharonClient(server.URL, "key").GetInstances(context.Background(), "sales")
	if err != nil {
		t.Fatal(err)
	}
	if len(instances) != 600 {
		t.Errorf("%d instances, want 600", len(instances))
	}
}
