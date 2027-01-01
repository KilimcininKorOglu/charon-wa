package handler

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"

	"github.com/labstack/echo/v4"
)

func signOut(t *testing.T, session string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("Cookie", "session="+session)
	rec := httptest.NewRecorder()
	if err := LogoutUser(echo.New().NewContext(req, rec)); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

// checkSessions compares the number of sessions and whether admin has the old password.
func checkSessions(t *testing.T, step string, want int, oldHash string, kept bool) {
	t.Helper()
	var count int
	if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM sessions`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != want {
		t.Errorf("%s: %d sessions, want %d", step, count, want)
	}
	if same := storedPassword(t, database.AppDB, "admin") == oldHash; same != kept {
		t.Errorf("%s: the old password is stored = %v, want %v", step, same, kept)
	}
}

// A user changes the password because somebody else uses the account. The server must
// not report a success while the other session still works.
func TestSessionsThatDoNotEndAreNoSuccess(t *testing.T) {
	useAuditData(t)
	setPassword(t, "admin", "right-pw")
	session := newSession(t, 1)
	oldHash := storedPassword(t, database.AppDB, "admin")
	change := auditCall{handle: ChangePassword, body: `{"old_password":"right-pw","new_password":"new-right-pw"}`}

	dbtest.MustExec(t, `CREATE FUNCTION refuse_deletion() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'refused'; END $$;
		CREATE TRIGGER refuse_deletion BEFORE DELETE ON sessions FOR EACH ROW EXECUTE FUNCTION refuse_deletion()`)
	if status := change.send(t, true, "test").Code; status != http.StatusInternalServerError {
		t.Errorf("password change: status = %d, want 500", status)
	}
	checkSessions(t, "failed password change", 1, oldHash, true)
	rec := signOut(t, session)
	if cookie := rec.Header().Get("Set-Cookie"); rec.Code != http.StatusInternalServerError || strings.Contains(cookie, "session=") {
		t.Errorf("logout: status = %d, Set-Cookie = %q, want 500 and the kept cookie", rec.Code, cookie)
	}
	checkSessions(t, "failed logout", 1, oldHash, true)

	dbtest.MustExec(t, `DROP TRIGGER refuse_deletion ON sessions`)
	if status := signOut(t, session).Code; status != http.StatusOK {
		t.Errorf("second logout: status = %d, want 200", status)
	}
	checkSessions(t, "logout", 0, oldHash, true)
	newSession(t, 1)
	if status := change.send(t, true, "test").Code; status != http.StatusOK {
		t.Errorf("second password change: status = %d, want 200", status)
	}
	checkSessions(t, "password change", 0, oldHash, false)
}
