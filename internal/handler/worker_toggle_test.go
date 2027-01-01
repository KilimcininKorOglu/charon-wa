package handler

import (
	"testing"

	"charon/internal/dbtest"
)

// A page can show an old state, because somebody else stopped the worker in the
// meantime. "Disable" must then not start it, and two clicks must not cancel each other.
func TestWorkerGetsTheRequestedState(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin');
		INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application, enabled) VALUES (1, 1, 'w', 'c', '*', false)`)

	for _, step := range []struct {
		body string
		want bool
	}{
		{`{"enabled":false}`, false},
		{`{"enabled":false}`, false},
		{`{"enabled":true}`, true},
		{`{"enabled":true}`, true},
		{``, false}, // a client that names no state inverts it
		{``, true},
	} {
		answer := callWorkerConfig(t, ToggleWorkerConfig, "1", step.body)
		if answer["enabled"] != step.want {
			t.Errorf("after %q: enabled = %v, want %v", step.body, answer["enabled"], step.want)
		}
	}
}
