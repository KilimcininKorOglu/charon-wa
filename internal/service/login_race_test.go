package service

import (
	"errors"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/model"
)

// loginDuring creates a session while the change is stored but not committed yet, and
// returns the result of the login.
func loginDuring(t *testing.T, checked *model.User, change string) error {
	t.Helper()
	tx, err := database.AppDB.Begin()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(change); err != nil {
		t.Fatal(err)
	}
	login := make(chan error, 1)
	go func() {
		_, err := CreateUserSession(checked, "192.0.2.1", "test")
		login <- err
	}()
	time.Sleep(200 * time.Millisecond)
	if err := tx.Commit(); err != nil {
		t.Fatal(err)
	}
	return <-login
}

// An owner changes the password because somebody else knows it. A login that was
// checked with the old password must not get a session after the change, also when the
// change is still being stored. The same holds for a deactivated account.
func TestOldPasswordGetsNoSessionAfterTheChange(t *testing.T) {
	for name, change := range map[string]string{
		"new password": `UPDATE users SET password_hash = 'new'`,
		"deactivated":  `UPDATE users SET is_active = false`,
	} {
		t.Run(name, func(t *testing.T) {
			dbtest.UseSchema(t)
			dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES (7, 'u', 'u@example.com', 'old', 'user', true)`)
			checked, err := model.GetUserByID(7)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := CreateUserSession(checked, "192.0.2.1", "test"); err != nil {
				t.Fatalf("login before the change: %v", err)
			}

			if err := loginDuring(t, checked, change); !errors.Is(err, model.ErrInvalidCredentials) {
				t.Errorf("login during the change: error = %v, want a refusal", err)
			}
			if err := DestroyAllUserSessions(7); err != nil {
				t.Fatal(err)
			}
			if _, err := CreateUserSession(checked, "192.0.2.1", "test"); !errors.Is(err, model.ErrInvalidCredentials) {
				t.Errorf("login after the change: error = %v, want a refusal", err)
			}
			if n := countRows(t, `SELECT COUNT(*) FROM sessions`); n != 0 {
				t.Errorf("%d sessions of the old login, want none", n)
			}
		})
	}
}
