package handler

import (
	"net/http"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
)

// requireChange asks for a new password as user 1 and checks the answer.
func requireChange(t *testing.T, oldPassword string, wantStatus int, wantText string) {
	t.Helper()
	body := `{"old_password":"` + oldPassword + `","new_password":"another-pw"}`
	rec := auditCall{handle: ChangePassword, body: body}.send(t, true, "test")
	if rec.Code != wantStatus || !strings.Contains(rec.Body.String(), wantText) {
		t.Errorf("change with %q: %d %s, want %d with %q", oldPassword, rec.Code, rec.Body, wantStatus, wantText)
	}
}

// A person with a stolen session or API key must not find the password by trying.
// Five wrong current passwords lock the account as five wrong logins do, and then
// the right password is refused too.
func TestPasswordChangeCannotGuessThePassword(t *testing.T) {
	useAuditData(t)
	hash, err := helper.HashPassword("right-pw")
	if err != nil {
		t.Fatal(err)
	}
	dbtest.MustExec(t, `UPDATE users SET password_hash = $1, auth_provider = 'local' WHERE id = 1`, hash)

	for range 5 {
		requireChange(t, "wrong-pw", http.StatusUnauthorized, "Invalid old password")
	}
	requireChange(t, "right-pw", http.StatusUnauthorized, "15 minutes")
	// The web UI signs the user out on every other code of a 401.
	requireChange(t, "right-pw", http.StatusUnauthorized, "INVALID_OLD_PASSWORD")
	login := auditCall{handle: LoginUser, body: `{"username":"admin","password":"right-pw"}`}.send(t, false, "test")
	if login.Code != http.StatusUnauthorized {
		t.Errorf("login to the locked account = %d, want 401", login.Code)
	}

	var stored string
	if err := database.AppDB.QueryRow(`SELECT password_hash FROM users WHERE id = 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != hash {
		t.Error("the password is changed")
	}
	if rows := auditRows(t); len(rows) != 8 || rows[0].action != "user.password_change_failed" {
		t.Errorf("audit entries: %+v, want each refused password", rows)
	}

	dbtest.MustExec(t, `UPDATE login_failures SET expires_at = NOW() - INTERVAL '1 second' WHERE user_id = 1`)
	requireChange(t, "right-pw", http.StatusOK, "changed")
}
