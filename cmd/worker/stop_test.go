package main

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

// holdSends starts an API that answers a send only after release. It reports the
// text of each send that arrived.
func holdSends(t *testing.T) (client *CharonClient, arrived <-chan string, release func()) {
	t.Helper()
	sends, held := make(chan string, 10), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := connectedList
		if strings.HasPrefix(r.URL.Path, "/api/send") {
			var send struct {
				Message string `json:"message"`
			}
			if err := json.NewDecoder(r.Body).Decode(&send); err != nil {
				t.Errorf("send body: %v", err)
			}
			sends <- send.Message
			<-held
			body = `{"success":true}`
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Logf("the worker did not wait for the answer: %v", err)
		}
	}))
	t.Cleanup(server.Close)
	release = sync.OnceFunc(func() { close(held) })
	t.Cleanup(release)
	return NewCharonClient(server.URL, "key"), sends, release
}

// seedCampaigns gives user 7 two applications with two messages each.
func seedCampaigns(t *testing.T) {
	t.Helper()
	useWorkerDatabase(t)
	if _, err := ConfigDB.Exec(`
		INSERT INTO users VALUES (7, 'user', true);
		INSERT INTO instances VALUES ('of-7', 'sales');
		INSERT INTO user_instances VALUES (7, 'of-7');
		INSERT INTO outbox (destination, messages, application, client_id, insertDateTime) VALUES
			('+905550000000', 'a1', 'a', 7, '2027-01-01'), ('+905550000000', 'a2', 'a', 7, '2027-01-02'),
			('+905550000000', 'b1', 'b', 7, '2027-01-01'), ('+905550000000', 'b2', 'b', 7, '2027-01-02')`); err != nil {
		t.Fatalf("seed: %v", err)
	}
}

func campaign(id int, application string) WorkerConfig {
	return WorkerConfig{ID: id, UserID: 7, WorkerName: application, Circle: "sales", Application: application, MessageType: "direct"}
}

// nextSend returns the text of the next send, or an empty text when none arrives.
func nextSend(arrived <-chan string, limit time.Duration) string {
	select {
	case text := <-arrived:
		return text
	case <-time.After(limit):
		return ""
	}
}

func requireStatus(t *testing.T, text string, want int) {
	t.Helper()
	var status int
	if err := OutboxDB.QueryRow(`SELECT status FROM outbox WHERE messages = $1`, text).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != want {
		t.Errorf("status of %s = %d, want %d", text, status, want)
	}
}

// waitFor fails the test when the channel is not closed in time.
func waitFor(t *testing.T, closed <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatalf("%s: no end after 10 seconds", what)
	}
}

// The API delivers a message whose send has begun. A stop of the service must
// store that result and claim nothing more. All workers stop at the same time,
// or their waits add up.
func TestShutdownStoresTheResultOfEveryRunningSend(t *testing.T) {
	seedCampaigns(t)
	client, arrived, release := holdSends(t)
	m := NewWorkerManager(client)
	m.applyConfig(campaign(1, "a"))
	m.applyConfig(campaign(2, "b"))
	first, second := m.workers[1], m.workers[2]
	for range 2 {
		if nextSend(arrived, 10*time.Second) == "" {
			t.Fatal("a worker does not send")
		}
	}

	stopped := make(chan struct{})
	go func() { defer close(stopped); m.Stop() }()
	waitFor(t, first.ctx.Done(), "stop signal of the first worker")
	waitFor(t, second.ctx.Done(), "stop signal of the second worker")
	release()
	waitFor(t, stopped, "shutdown")

	requireStatus(t, "a1", 1)
	requireStatus(t, "b1", 1)
	requireStatus(t, "a2", 0)
	requireStatus(t, "b2", 0)
}

// An edit of a config must not fail the message that is being sent. The worker
// with the new settings begins after that send, and other configs do not wait.
func TestEditedConfigWaitsForTheRunningSend(t *testing.T) {
	seedCampaigns(t)
	client, arrived, release := holdSends(t)
	m := NewWorkerManager(client)
	t.Cleanup(func() { release(); m.Stop() })
	m.applyConfig(campaign(1, "a"))
	if got := nextSend(arrived, 10*time.Second); got != "a1" {
		t.Fatalf("first send = %q, want a1", got)
	}

	edited := campaign(1, "a")
	edited.WorkerName = "renamed"
	m.applyConfig(edited)
	m.applyConfig(campaign(2, "b"))
	if got := nextSend(arrived, 10*time.Second); got != "b1" {
		t.Errorf("send during the wait = %q, want b1 of the other config", got)
	}
	if got := nextSend(arrived, 300*time.Millisecond); got != "" {
		t.Errorf("%s was sent before the running send ended", got)
	}

	release()
	sent := nextSend(arrived, 10*time.Second) + nextSend(arrived, 10*time.Second)
	if !strings.Contains(sent, "a2") {
		t.Errorf("sends after the wait = %q, want a2 of the edited config too", sent)
	}
	requireStatus(t, "a1", 1)
}
