package handler

import (
	"net/http"
	"strings"
	"sync"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
)

func loginAs(t *testing.T, username, password string) int {
	t.Helper()
	return auditCall{handle: LoginUser, body: `{"username":"` + username + `","password":"` + password + `"}`}.send(t, false, "test").Code
}

func failedLogins(t *testing.T, username string) (count int, locked bool) {
	t.Helper()
	if err := database.AppDB.QueryRow(`
		SELECT COALESCE(SUM(failures), 0), COALESCE(SUM(failures), 0) >= 5
		FROM login_failures JOIN users ON users.id = user_id
		WHERE username = $1 AND expires_at > NOW()`, username).Scan(&count, &locked); err != nil {
		t.Fatal(err)
	}
	return count, locked
}

func setPassword(t *testing.T, username, password string) {
	t.Helper()
	hash, err := helper.HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.MustExec(t, `UPDATE users SET password_hash = $1, auth_provider = 'local' WHERE username = $2`, hash, username)
}

// An account gets five attempts before the lock. Attempts that arrive together must
// share them, or an attacker with many addresses tests many passwords at once.
func TestParallelLoginsShareTheFiveAttempts(t *testing.T) {
	useAuditData(t)
	setPassword(t, "target", "right-pw")

	var logins sync.WaitGroup
	for range 30 {
		logins.Go(func() {
			if status := loginAs(t, "target", "wrong-pw"); status != http.StatusUnauthorized {
				t.Errorf("status = %d, want 401", status)
			}
		})
	}
	logins.Wait()

	checked := 0
	for _, row := range auditRows(t) {
		if !strings.Contains(row.details, errAccountLocked.Error()) {
			checked++
		}
	}
	if count, locked := failedLogins(t, "target"); checked != 5 || count != 5 || !locked {
		t.Errorf("%d passwords were checked, counter = %d, locked = %v, want 5 checks and a lock", checked, count, locked)
	}
}

// The attempt counts before the check, so a login that fails for another reason, or
// succeeds, must give it back.
func TestOnlyWrongPasswordsStayCounted(t *testing.T) {
	useAuditData(t)
	setPassword(t, "target", "right-pw")
	for range 4 {
		loginAs(t, "target", "wrong-pw")
	}
	if status := loginAs(t, "target", "right-pw"); status != http.StatusOK {
		t.Errorf("right password after 4 wrong ones: status = %d, want 200", status)
	}
	if count, locked := failedLogins(t, "target"); count != 0 || locked {
		t.Errorf("after the login: counter = %d, locked = %v, want 0 and open", count, locked)
	}

	for range 6 {
		loginAs(t, "inactive", "any")
	}
	if count, locked := failedLogins(t, "inactive"); count != 0 || locked {
		t.Errorf("disabled account: counter = %d, locked = %v, want no count, because no password was checked", count, locked)
	}
}
