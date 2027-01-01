package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/ws"
)

// socketRecorder stands in for the hub. It holds open sockets and removes those that
// the service closes.
type socketRecorder struct {
	ws.RealtimePublisher
	mu   sync.Mutex
	open map[string]bool // session IDs
}

func (r *socketRecorder) Disconnect(match func(*ws.Client) bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for sessionID := range r.open {
		if match(&ws.Client{SessionID: sessionID}) {
			delete(r.open, sessionID)
		}
	}
}

func (r *socketRecorder) isOpen(sessionID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.open[sessionID]
}

// Expired sessions are deleted at startup and then on every interval, also after a
// failed run. Their sockets close with them, because a socket checks its login only
// when it opens. A session that has not expired keeps its row and its socket.
func TestSessionCleanupRunsAtStartupAndRepeats(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u', 'u@example.com', 'x', 'user');
		INSERT INTO sessions (session_id, user_id, username, role, expires_at) VALUES
			('first', 7, 'u', 'user', NOW() - INTERVAL '1 second'), ('later', 7, 'u', 'user', NOW() + INTERVAL '1 day'), ('live', 7, 'u', 'user', NOW() + INTERVAL '1 day');
		ALTER TABLE sessions RENAME TO unreachable`)
	// The empty ID is a socket that an API key opened.
	sockets := &socketRecorder{open: map[string]bool{"first": true, "later": true, "live": true, "": true}}
	previous := Realtime
	Realtime = sockets

	ctx, cancel := context.WithCancel(context.Background())
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		runSessionCleanup(ctx, 20*time.Millisecond)
	}()
	t.Cleanup(func() { // before the database closes
		cancel()
		<-finished
		Realtime = previous
	})

	time.Sleep(100 * time.Millisecond) // the first runs fail
	dbtest.MustExec(t, `ALTER TABLE unreachable RENAME TO sessions`)
	waitForRow(t, database.AppDB, `SELECT CASE WHEN COUNT(*) = 2 THEN 1 ELSE 0 END FROM sessions`)
	dbtest.MustExec(t, `UPDATE sessions SET expires_at = NOW() - INTERVAL '1 second' WHERE session_id = 'later'`)
	waitForRow(t, database.AppDB, `SELECT CASE WHEN COUNT(*) = 1 THEN 1 ELSE 0 END FROM sessions`)
	time.Sleep(100 * time.Millisecond)

	for sessionID, want := range map[string]bool{"first": false, "later": false, "live": true, "": true} {
		if got := sockets.isOpen(sessionID); got != want {
			t.Errorf("socket of session %q open = %v, want %v", sessionID, got, want)
		}
	}
	if n := countRows(t, `SELECT COUNT(*) FROM sessions WHERE session_id = 'live'`); n != 1 {
		t.Error("the live session is gone")
	}

	cancel()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("cleanup kept running after the cancellation")
	}
}
