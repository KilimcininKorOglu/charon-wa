package handler

import (
	"image/color"
	"net/http"
	"testing"

	"charon/database"

	"github.com/labstack/echo/v4"
)

// HTTP allows any byte above 0x7F in a header, and PostgreSQL refuses text that is not
// UTF-8. A client must not use this to hide an action, nor lose its login.
func TestInvalidUserAgentHidesNoAction(t *testing.T) {
	useAuditData(t)
	t.Chdir(t.TempDir())
	setPassword(t, "admin", "right-pw")
	const agent = "probe\xff"

	send := func(name string, handle echo.HandlerFunc, body string, signedIn bool) {
		t.Helper()
		if rec := (auditCall{handle: handle, body: body}).send(t, signedIn, agent); rec.Code != http.StatusOK {
			t.Errorf("%s: %d %s, want 200", name, rec.Code, rec.Body)
		}
	}
	upload := func(field string, handle echo.HandlerFunc) {
		t.Helper()
		c, rec := imageUpload(t, field, color.White)
		c.Request().Header.Set("User-Agent", agent)
		if err := handle(c); err != nil {
			t.Fatalf("%s: %v %s", field, err, rec.Body)
		}
	}
	send("login", LoginUser, `{"username":"admin","password":"right-pw"}`, false)
	upload("avatar", UploadAvatar)
	upload("logo", UpdateSystemIdentityFull)
	send("profile", UpdateCurrentUser, `{"full_name":"New"}`, true)
	send("password", ChangePassword, `{"old_password":"right-pw","new_password":"other-pw"}`, true)

	for _, action := range []string{"user.login", "avatar.upload", "system.identity.update_full", "user.update", "user.password_change"} {
		var count int
		if err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM audit_logs WHERE action = $1 AND user_id = 1 AND user_agent = 'probe'`, action).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Errorf("%s: %d audit entries of the user, want 1", action, count)
		}
	}
}
