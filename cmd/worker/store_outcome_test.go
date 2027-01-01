package main

import (
	"testing"
	"time"
)

// A message that left must not go back to the queue, or the recipient gets it twice. A
// short failure of the database must therefore only delay the result.
func TestOutcomeIsStoredAfterAShortDatabaseFailure(t *testing.T) {
	previous := outcomeRetryPause
	outcomeRetryPause = 20 * time.Millisecond
	t.Cleanup(func() { outcomeRetryPause = previous })
	message := &OutboxMessage{ID: 1}

	for name, tc := range map[string]struct {
		record func(*WorkerInstance)
		want   int
	}{
		"delivered": {func(w *WorkerInstance) { w.recordSuccess(message, InstanceInfo{InstanceID: "i", PhoneNumber: "1"}) }, 1},
		"failed":    {func(w *WorkerInstance) { w.markFailed(message, "reason") }, 2},
	} {
		t.Run(name, func(t *testing.T) {
			useWorkerDatabase(t)
			if _, err := OutboxDB.Exec(`INSERT INTO outbox (id_outbox, status) VALUES (1, 3); ALTER TABLE outbox RENAME TO unreachable`); err != nil {
				t.Fatal(err)
			}
			stored := make(chan struct{})
			go func() {
				defer close(stored)
				tc.record(NewWorkerInstance(WorkerConfig{}, nil))
			}()
			time.Sleep(200 * time.Millisecond)
			if _, err := OutboxDB.Exec(`ALTER TABLE unreachable RENAME TO outbox`); err != nil {
				t.Fatal(err)
			}
			waitFor(t, stored, "the result")
			requireRowStatus(t, tc.want)
		})
	}
}

// requireRowStatus checks the status of the only message.
func requireRowStatus(t *testing.T, want int) {
	t.Helper()
	var status int
	if err := OutboxDB.QueryRow(`SELECT status FROM outbox`).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != want {
		t.Errorf("status = %d, want %d", status, want)
	}
}

// Somebody can delete a message while it is sent. The worker must not wait for it.
func TestOutcomeOfADeletedMessageEnds(t *testing.T) {
	useWorkerDatabase(t)
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		NewWorkerInstance(WorkerConfig{}, nil).markFailed(&OutboxMessage{ID: 1}, "reason")
	}()
	waitFor(t, ended, "the worker")
}
