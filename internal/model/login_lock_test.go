package model

import (
	"testing"

	"charon/internal/dbtest"
)

// Five failed logins lock an account for 15 minutes. After that time the user
// has five new attempts, or one wrong request keeps the account locked forever.
func TestExpiredLockGivesFiveNewAttempts(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user')`)

	failSixTimes := func(round string) {
		t.Helper()
		for attempt := 1; attempt <= 6; attempt++ {
			allowed, err := ReserveLoginAttempt(7)
			if err != nil {
				t.Fatal(err)
			}
			if want := attempt <= 5; allowed != want {
				t.Errorf("%s, attempt %d: allowed = %v, want %v", round, attempt, allowed, want)
			}
		}
	}

	failSixTimes("new account")
	dbtest.MustExec(t, `UPDATE users SET locked_until = NOW() - INTERVAL '1 second' WHERE id = 7`)
	failSixTimes("after the lock")
}
