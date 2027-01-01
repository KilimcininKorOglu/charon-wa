package handler

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

// accountState shows every account with its link and the sessions, so a test sees each
// change that a refused login made.
func accountState(t *testing.T) (state string) {
	t.Helper()
	if err := database.AppDB.QueryRow(`
		SELECT (SELECT string_agg(concat_ws(',', id, username, email, role, auth_provider, oauth_issuer, oauth_provider_id, password_hash, last_login_at), ';' ORDER BY id) FROM users)
			|| ' sessions: ' || (SELECT COUNT(*) FROM sessions)`).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

// sessionUser returns the user who is signed in after the answer.
func sessionUser(t *testing.T, rec *httptest.ResponseRecorder) *model.AuthSession {
	t.Helper()
	if target := rec.Header().Get("Location"); rec.Code != http.StatusFound || target != "/" {
		t.Fatalf("answer = %d to %q, want the web UI", rec.Code, target)
	}
	session, err := model.GetAuthSessionByToken(strings.TrimPrefix(cookiePair(t, rec, "session"), "session="))
	if err != nil {
		t.Fatal(err)
	}
	return session
}

func requireSSORefusal(t *testing.T, rec *httptest.ResponseRecorder, code string) {
	t.Helper()
	if target := rec.Header().Get("Location"); target != "/login?sso_error="+code {
		t.Errorf("answer = %d to %q, want the login page with %q", rec.Code, target, code)
	}
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == "session" {
			t.Error("a refused login got a session cookie")
		}
	}
}

// The first login connects the account with the same address. Later the provider's ID of
// the person counts, because an address can change.
func TestSSOSignsInTheOwnerOfTheAddress(t *testing.T) {
	useAuditData(t)
	setPassword(t, "target", "right-pw")
	p := useProvider(t, nil)

	first := p.start("person-2", "2@Example.com").finish()
	if user := sessionUser(t, first); user.UserID != 2 || user.Role != "user" {
		t.Errorf("signed in as %d (%s), want user 2 with the role user", user.UserID, user.Role)
	}
	for _, cookie := range first.Result().Cookies() {
		if cookie.Name == "session" && (!cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode) {
			t.Errorf("session cookie = %s, want HttpOnly and SameSite=Strict", cookie)
		}
	}
	if user := sessionUser(t, p.start("person-2", "new@example.com").finish()); user.UserID != 2 {
		t.Errorf("after a new address signed in as %d, want 2", user.UserID)
	}
	if status := login(t, "target", "right-pw"); status != http.StatusOK {
		t.Errorf("password of the connected account = %d, want 200", status)
	}
}

func TestSSORefusesEveryoneElse(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, func(cfg *model.SSOConfig) { cfg.AutoCreate, cfg.AllowedDomains = true, []string{"corp.example"} })
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, role, is_active, auth_provider, oauth_issuer, oauth_provider_id)
		VALUES (5, 'linked', 'linked@example.com', 'user', true, 'oidc', $1, 'person-5'), (6, 'kim', 'kim@example.com', 'admin', true, 'local', NULL, NULL)`, p.URL)
	foreignKey := newKey(t)

	claim := func(name string, value any) func(*ssoAttempt) {
		return func(a *ssoAttempt) { a.claims[name] = value }
	}
	for name, tc := range map[string]struct {
		change func(*ssoAttempt)
		code   string
	}{
		"ID token of another login":      {claim("nonce", "other"), "failed"},
		"ID token of another client":     {claim("aud", "other"), "failed"},
		"ID token of another issuer":     {claim("iss", "https://evil.example"), "failed"},
		"expired ID token":               {claim("exp", time.Now().Add(-time.Hour).Unix()), "failed"},
		"foreign signature":              {func(a *ssoAttempt) { a.key = foreignKey }, "failed"},
		"no subject":                     {claim("sub", ""), "failed"},
		"address not verified":           {claim("email_verified", false), "email_not_verified"},
		"verification not mentioned":     {func(a *ssoAttempt) { delete(a.claims, "email_verified") }, "email_not_verified"},
		"verification is another text":   {claim("email_verified", "no"), "email_not_verified"},
		"foreign letter in the address":  {claim("email", "\u212Aim@example.com"), "email_not_verified"}, // LOWER makes a k of it
		"address of a connected account": {claim("email", "linked@example.com"), "email_taken"},
		"deactivated account":            {claim("email", "4@example.com"), "account_disabled"},
		"domain is not allowed":          {claim("email", "new@example.com"), "no_account"},
		"allowed domain in front":        {claim("email", "new@corp.example.evil.example"), "no_account"},
		"allowed domain at the end":      {claim("email", "new@evilcorp.example"), "no_account"},
		"subdomain":                      {claim("email", "new@sub.corp.example"), "no_account"},
		"two @":                          {claim("email", "new@corp.example@evil.example"), "no_account"},
		"state of another login":         {func(a *ssoAttempt) { a.query.Set("state", "other") }, "expired"},
		"no state":                       {func(a *ssoAttempt) { a.query.Del("state") }, "expired"},
		"another browser":                {func(a *ssoAttempt) { a.cookie = "" }, "expired"},
		"empty cookie values":            {func(a *ssoAttempt) { a.cookie = "sso_flow=.."; a.query.Del("state") }, "expired"},
		"person said no":                 {func(a *ssoAttempt) { a.query.Set("error", "access_denied") }, "denied"},
	} {
		t.Run(name, func(t *testing.T) {
			before := accountState(t)
			attempt := p.start("stranger", "2@example.com")
			tc.change(attempt)
			requireSSORefusal(t, attempt.finish(), tc.code)
			if after := accountState(t); after != before {
				t.Errorf("accounts changed:\n%s\n%s", before, after)
			}
		})
	}
}

// Somebody who finds the address of a finished login must not get a second session.
func TestSSOLoginWorksOnce(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, nil)
	attempt := p.start("person-2", "2@example.com")
	sessionUser(t, attempt.finish())
	before := accountState(t)
	requireSSORefusal(t, attempt.returnToCharon(), "failed")
	if after := accountState(t); after != before {
		t.Errorf("accounts changed:\n%s\n%s", before, after)
	}
}

// An admin switches SSO off while a person is at the provider.
func TestSSOSwitchHoldsAtOnce(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, nil)
	attempt := p.start("person-2", "2@example.com")
	p.configure(func(cfg *model.SSOConfig) { cfg.Enabled = false })
	before := accountState(t)
	requireSSORefusal(t, attempt.finish(), "disabled")
	requireSSORefusal(t, serveSSO("/auth/sso/login", ""), "disabled")
	if after := accountState(t); after != before {
		t.Errorf("accounts changed:\n%s\n%s", before, after)
	}
}

// Microsoft does not say that an address is verified. The admin can trust the provider.
func TestTrustedProviderNeedsNoVerifiedAddress(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, func(cfg *model.SSOConfig) { cfg.TrustEmail = true })
	attempt := p.start("person-2", "2@example.com")
	delete(attempt.claims, "email_verified")
	if user := sessionUser(t, attempt.finish()); user.UserID != 2 {
		t.Errorf("signed in as %d, want 2", user.UserID)
	}
}

// Some providers give the address only at the userinfo address, whose answer must be
// about the same person.
func TestSSOReadsTheAddressFromTheUserInfo(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, nil)
	p.userInfo = map[string]any{"sub": "somebody-else", "email": "2@example.com", "email_verified": true}
	before := accountState(t)
	requireSSORefusal(t, p.start("person-2", "").finish(), "failed")
	if after := accountState(t); after != before {
		t.Errorf("accounts changed:\n%s\n%s", before, after)
	}

	p.userInfo["sub"] = "person-2"
	if user := sessionUser(t, p.start("person-2", "").finish()); user.UserID != 2 {
		t.Errorf("signed in as %d, want 2", user.UserID)
	}
}

// A new account never is an admin, and its name never is one that exists. The startup
// makes an account with the name admin an admin when no other admin is left.
func TestSSOCreatesAnAccountWithoutRights(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, role, is_active) VALUES (50, 'taken', 'taken@example.com', 'admin', true)`)
	p := useProvider(t, nil)
	for i, tc := range []struct{ stored, name, want string }{
		{"viewer", "fresh", "viewer"}, {"", "admin", "user"}, {"admin", "Taken", "user"},
	} {
		p.configure(func(cfg *model.SSOConfig) {
			cfg.AutoCreate, cfg.AllowedDomains, cfg.DefaultRole = true, []string{"corp.example"}, tc.stored
		})
		attempt := p.start("new-"+tc.name, tc.name+"@corp.example")
		user := sessionUser(t, attempt.finish())
		if user.Role != tc.want {
			t.Errorf("%d: role = %s, want %s", i, user.Role, tc.want)
		}
		if user.UserID == 50 || (tc.name != "fresh" && (user.Username == "admin" || user.Username == "taken")) {
			t.Errorf("%d: account %d with the name %q, want a new name", i, user.UserID, user.Username)
		}
	}
}

// A person opens the web UI in several tabs for the first time.
func TestParallelFirstLoginsGetOneAccount(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, func(cfg *model.SSOConfig) { cfg.AutoCreate, cfg.AllowedDomains = true, []string{"corp.example"} })
	for round := range 15 {
		person := fmt.Sprintf("new%d", round)
		attempts := make([]*ssoAttempt, 8)
		for i := range attempts {
			attempts[i] = p.start(person, person+"@corp.example")
		}
		answers := make([]*httptest.ResponseRecorder, len(attempts))
		var wg sync.WaitGroup
		for i, attempt := range attempts {
			wg.Go(func() { answers[i] = attempt.finish() })
		}
		wg.Wait()
		first := sessionUser(t, answers[0]).UserID
		for _, answer := range answers[1:] {
			if id := sessionUser(t, answer).UserID; id != first {
				t.Errorf("accounts %d and %d for one person", first, id)
			}
		}
	}
}

// login signs in with a password and returns the status.
func login(t *testing.T, username, password string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/login", strings.NewReader(`{"username":"`+username+`","password":"`+password+`"}`))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	if err := LoginUser(echo.New().NewContext(req, rec)); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

// With the password login off, only an admin can use a password. It must not stay off
// without SSO, because nobody else could sign in then.
func TestPasswordLoginCanBeSwitchedOff(t *testing.T) {
	useAuditData(t)
	setPassword(t, "admin", "admin-pw")
	setPassword(t, "target", "right-pw")
	p := useProvider(t, func(cfg *model.SSOConfig) { cfg.PasswordLoginDisabled = true })

	if status := login(t, "target", "right-pw"); status != http.StatusForbidden {
		t.Errorf("login of a user = %d, want 403", status)
	}
	if status := login(t, "target", "wrong-pw"); status != http.StatusUnauthorized {
		t.Errorf("wrong password = %d, want 401", status)
	}
	if state := accountState(t); !strings.HasSuffix(state, "sessions: 0") {
		t.Errorf("state = %s, want no session", state)
	}
	if status := login(t, "admin", "admin-pw"); status != http.StatusOK {
		t.Errorf("login of the admin = %d, want 200", status)
	}
	p.configure(func(cfg *model.SSOConfig) { cfg.Enabled, cfg.PasswordLoginDisabled = false, true })
	if status := login(t, "target", "right-pw"); status != http.StatusOK {
		t.Errorf("login of a user without SSO = %d, want 200", status)
	}
}

// An installation from before SSO has a check that refuses the new kind of account.
func TestOldUsersTableAcceptsSSOAccounts(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		ALTER TABLE users DROP CONSTRAINT chk_auth_provider;
		ALTER TABLE users ADD CONSTRAINT chk_auth_provider CHECK (auth_provider IN ('local', 'google'));
		ALTER TABLE users DROP COLUMN oauth_issuer;
		INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'old', 'old@example.com', 'x', 'admin')`)
	helper.InitCustomSchema()
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, role, auth_provider, oauth_issuer, oauth_provider_id) VALUES (2, 'new', 'new@example.com', 'user', 'oidc', 'i', 's')`)
	if _, err := database.AppDB.Exec(`INSERT INTO users (id, username, email, role, auth_provider) VALUES (3, 'bad', 'bad@example.com', 'user', 'other')`); err == nil {
		t.Error("an unknown kind of account was stored")
	}
	if state := accountState(t); !strings.HasPrefix(state, "1,old,old@example.com,admin,local,x;") {
		t.Errorf("state = %s, want the old account unchanged", state)
	}
}
