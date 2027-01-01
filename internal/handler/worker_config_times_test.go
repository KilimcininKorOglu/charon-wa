package handler

import (
	"fmt"
	"testing"
	"time"

	"charon/internal/dbtest"
)

// answerTime reads a time of the answer.
func answerTime(t *testing.T, config map[string]any, field string) time.Time {
	t.Helper()
	value, err := time.Parse(time.RFC3339Nano, fmt.Sprint(config[field]))
	if err != nil {
		t.Fatalf("%s: %v", field, err)
	}
	return value
}

// The answer shows the stored config, also its times.
func TestWorkerConfigAnswerHoldsTheStoredTimes(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin')`)
	const body = `{"worker_name":"w","circle":"c","application":"*"}`

	created := callWorkerConfig(t, CreateWorkerConfig, "", body)
	for _, field := range []string{"created_at", "updated_at"} {
		if age := time.Since(answerTime(t, created, field)); age.Abs() > time.Minute {
			t.Errorf("new config: %s = %v, want now", field, created[field])
		}
	}

	dbtest.MustExec(t, `UPDATE outbox_worker_config SET updated_at = '2020-01-01'`)
	updated := callWorkerConfig(t, UpdateWorkerConfig, fmt.Sprint(created["id"]), body)
	if age := time.Since(answerTime(t, updated, "updated_at")); age.Abs() > time.Minute {
		t.Errorf("changed config: updated_at = %v, want now", updated["updated_at"])
	}
}
