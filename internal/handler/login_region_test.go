package handler

import (
	"net/http"
	"strings"
	"testing"

	"charon/internal/dbtest"
)

// The web UI takes the user from the login answer and keeps it until the page is
// loaded again. The default country of the user must be in it, and in the user list.
func TestLoginAndUserListHoldTheDefaultCountry(t *testing.T) {
	useAuditData(t)
	setPassword(t, "target", "right-pw")
	dbtest.MustExec(t, `UPDATE users SET phone_default_region = 'DE' WHERE username = 'target'`)
	const want = `"phone_default_region":"DE"`

	login := auditCall{handle: LoginUser, body: `{"username":"target","password":"right-pw"}`}.send(t, false, "test")
	if login.Code != http.StatusOK || !strings.Contains(login.Body.String(), want) {
		t.Errorf("login = %d %s, want %s", login.Code, login.Body, want)
	}
	list := auditCall{handle: ListUsers}.send(t, true, "test")
	if list.Code != http.StatusOK || !strings.Contains(list.Body.String(), want) {
		t.Errorf("list = %d %s, want %s", list.Code, list.Body, want)
	}
}
