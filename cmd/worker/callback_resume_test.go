package main

import (
	"context"
	"testing"
	"time"
)

// requireCallbacks waits until the table holds the wanted number of callbacks.
func requireCallbacks(t *testing.T, want int) {
	t.Helper()
	n := -1
	for range 60 {
		if err := ConfigDB.QueryRow(`SELECT COUNT(*) FROM webhook_deliveries`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if n == want {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Errorf("%d callbacks are stored, want %d", n, want)
}

// The worker can end directly after it stored a result. The next worker must send the
// callback, or the system of the customer never learns what happened to the message.
func TestCallbackOfAnEndedWorkerIsSent(t *testing.T) {
	useWorkerDatabase(t)
	url, received := serveCallback(t)
	if _, err := ConfigDB.Exec(`INSERT INTO outbox_worker_config (id, worker_name, webhook_url, enabled) VALUES (1, 'w', $1, false), (2, 'silent', NULL, true)`, url); err != nil {
		t.Fatal(err)
	}
	if _, err := ConfigDB.Exec(`INSERT INTO webhook_deliveries (kind, source, body, held_until) VALUES
		('callback', '1', '{"data":{"status_text":"failed"}}', NOW() - INTERVAL '1 second'),
		('callback', '2', '{"data":{"status_text":"no receiver"}}', NOW() - INTERVAL '1 second'),
		('callback', '3', '{"data":{"status_text":"no config"}}', NOW() - INTERVAL '1 second'),
		('callback', '1', '{"data":{"status_text":"of a running worker"}}', NOW() + INTERVAL '1 minute'),
		('incoming', '1', '{"data":{"status_text":"of the API"}}', NOW() - INTERVAL '1 second')`); err != nil {
		t.Fatal(err)
	}

	resumeCallbacks(context.Background())
	checkCallback(t, received, true)
	requireCallbacks(t, 2)
	resumeCallbacks(context.Background())
	checkCallback(t, received, false)
}

// The callback must be in the database before its result is known, and only until then.
func TestCallbackIsStoredWhileItIsSent(t *testing.T) {
	useWorkerDatabase(t)
	url, received := serveCallback(t)
	worker := NewWorkerInstance(WorkerConfig{ID: 1}, nil)
	worker.config.WebhookURL.String = url
	previous := workerWebhookClient.Transport
	release := make(chan struct{})
	workerWebhookClient.Transport = waitingTransport{release}
	t.Cleanup(func() { workerWebhookClient.Transport = previous })

	worker.sendWebhook(&OutboxMessage{ID: 1}, 2, "failed", "", "reason")
	requireCallbacks(t, 1)
	close(release)
	checkCallback(t, received, true)
	requireCallbacks(t, 0)
}
