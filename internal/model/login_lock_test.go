package model

import (
	"fmt"
	"testing"

	"charon/internal/dbtest"
)

// requireAttempt checks whether the client may try a password for user 7.
func requireAttempt(t *testing.T, when, client string, want bool) {
	t.Helper()
	allowed, err := ReserveLoginAttempt(7, client)
	if err != nil {
		t.Fatal(err)
	}
	if allowed != want {
		t.Errorf("%s: %s may try = %v, want %v", when, client, allowed, want)
	}
}

func useLockedOutUser(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user')`)
}

func failFiveTimes(t *testing.T, when, client string) {
	t.Helper()
	for range 5 {
		requireAttempt(t, when, client, true)
	}
	requireAttempt(t, when+", after five failures", client, false)
}

// Five wrong passwords lock the account for 15 minutes for the client that sent
// them. After that time the client has five new attempts.
func TestExpiredLockGivesFiveNewAttempts(t *testing.T) {
	useLockedOutUser(t)
	failFiveTimes(t, "new account", "192.0.2.1")
	dbtest.MustExec(t, `UPDATE login_failures SET expires_at = NOW() - INTERVAL '1 second'`)
	failFiveTimes(t, "after the lock", "192.0.2.1")
}

// A stranger who knows the username must not keep the owner out. The login of the
// owner must not give the stranger new attempts either.
func TestFailuresOfAStrangerDoNotLockTheOwnerOut(t *testing.T) {
	useLockedOutUser(t)
	failFiveTimes(t, "stranger", "192.0.2.66")

	requireAttempt(t, "owner", "192.0.2.1", true)
	if err := ResetFailedLogin(7, "192.0.2.1"); err != nil {
		t.Fatal(err)
	}
	requireAttempt(t, "stranger after the login of the owner", "192.0.2.66", false)
}

// Many addresses together must not get an unlimited number of attempts.
func TestManyAddressesShareFiftyAttempts(t *testing.T) {
	useLockedOutUser(t)
	for n := range 10 {
		for range 5 {
			requireAttempt(t, "attack", fmt.Sprintf("198.51.100.%d", n), true)
		}
	}
	requireAttempt(t, "attempt 51", "198.51.100.200", false)
	dbtest.MustExec(t, `UPDATE login_failures SET expires_at = NOW() - INTERVAL '1 second'`)
	requireAttempt(t, "after 15 minutes", "198.51.100.200", true)
}

// The table must not keep the addresses of visitors after they stop to count.
func TestOldLoginFailuresAreDeleted(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO login_failures (user_id, client, failures, expires_at) VALUES
			(7, 'old', 5, NOW() - INTERVAL '1 second'), (7, 'new', 5, NOW() + INTERVAL '1 minute')`)
	if err := CleanupLoginFailures(); err != nil {
		t.Fatal(err)
	}
	var left string
	if err := db.QueryRow(`SELECT string_agg(client, ',') FROM login_failures`).Scan(&left); err != nil {
		t.Fatal(err)
	}
	if left != "new" {
		t.Errorf("entries of %q are left, want only the one that counts", left)
	}
}
