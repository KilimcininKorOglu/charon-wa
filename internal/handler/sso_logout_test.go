package handler

import (
	"cmp"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// ssoSignOut sends the logout of the web UI and returns where the browser must go next.
func ssoSignOut(t *testing.T, cookie string) string {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/logout", nil)
	req.Header.Set("Cookie", cookie)
	rec := httptest.NewRecorder()
	if err := LogoutUser(echo.New().NewContext(req, rec)); err != nil {
		t.Fatal(err)
	}
	var answer struct {
		Data struct {
			Target string `json:"sso_logout_url"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil || rec.Code != http.StatusOK {
		t.Fatalf("logout = %d %s (%v)", rec.Code, rec.Body, err)
	}
	return answer.Data.Target
}

// openSessions lists the sessions by their label in user_agent.
func openSessions(t *testing.T) (labels string) {
	t.Helper()
	if err := database.AppDB.QueryRow(`SELECT COALESCE(string_agg(user_agent, ',' ORDER BY user_agent), '') FROM sessions`).Scan(&labels); err != nil {
		t.Fatal(err)
	}
	return labels
}

// OpenID Connect RP-Initiated Logout 1.0 names these parameters.
func TestLogoutLeadsAnSSOUserToTheProvider(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, nil)
	p.signOut = p.URL + "/logout?tenant=a"
	attempt := p.start("person-2", "2@example.com")
	attempt.claims["sid"] = "s-1"
	cookie := cookiePair(t, attempt.finish(), "session")

	target, err := url.Parse(ssoSignOut(t, cookie))
	if err != nil {
		t.Fatal(err)
	}
	query := target.Query()
	hint := strings.Split(query.Get("id_token_hint"), ".")
	query.Del("id_token_hint")
	want := url.Values{"tenant": {"a"}, "client_id": {"charon"}, "post_logout_redirect_uri": {"https://charon.example.com/login"}}
	if target.Host != strings.TrimPrefix(p.URL, "https://") || target.Path != "/logout" || query.Encode() != want.Encode() || len(hint) != 3 {
		t.Errorf("logout leads to %s", target)
	}
	if left := openSessions(t); left != "" {
		t.Errorf("sessions after the logout = %q", left)
	}
}

// The own session must end in every case, also when the provider has a problem.
func TestLogoutStaysHereWithoutTheProvider(t *testing.T) {
	useAuditData(t)
	user, err := model.GetUserByID(2)
	if err != nil {
		t.Fatal(err)
	}
	for name, tc := range map[string]struct {
		address  string // {p} stands for the provider
		password bool
		issuer   string // of the session, when it is not the provider
		change   func(*model.SSOConfig)
		stop     bool
	}{
		"login with a password":      {address: "{p}/logout", password: true},
		"no sign-out address":        {},
		"script as the address":      {address: "javascript:alert(1)"},
		"address without encryption": {address: "http://id.example.com/logout"},
		"login at an old provider":   {address: "{p}/logout", issuer: "https://old.example.com"},
		"SSO is off":                 {address: "{p}/logout", change: func(cfg *model.SSOConfig) { cfg.Enabled = false }},
		"provider does not answer":   {address: "{p}/logout", stop: true},
	} {
		t.Run(name, func(t *testing.T) {
			p := useProvider(t, tc.change)
			p.signOut = strings.Replace(tc.address, "{p}", p.URL, 1)
			session := model.SSOSession{Issuer: cmp.Or(tc.issuer, p.URL), SessionID: "s", IDToken: "a.b.c"}
			if tc.password {
				session = model.SSOSession{}
			}
			token, err := service.CreateSSOSession(user, session, "", "browser")
			if err != nil {
				t.Fatal(err)
			}
			if tc.stop {
				p.Close()
			}
			if target := ssoSignOut(t, "session="+token); target != "" {
				t.Errorf("logout leads to %s, want the own login page", target)
			}
			if left := openSessions(t); left != "" {
				t.Errorf("sessions after the logout = %q", left)
			}
		})
	}
}

// notify sends a notice of the provider and returns the status.
func notify(t *testing.T, path, body string) int {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationForm)
	rec := httptest.NewRecorder()
	if err := SSOBackchannelLogout(echo.New().NewContext(req, rec)); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec.Code
}

func logoutToken(token string) string { return url.Values{"logout_token": {token}}.Encode() }

// logoutClaims returns a valid notice by OpenID Connect Back-Channel Logout 1.0.
func (p *fakeProvider) logoutClaims(change map[string]any) map[string]any {
	claims := map[string]any{
		"iss": p.URL, "aud": "charon", "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(), "jti": "j",
		"events": map[string]any{"http://schemas.openid.net/event/backchannel-logout": map[string]any{}},
	}
	maps.Copy(claims, change)
	maps.DeleteFunc(claims, func(_ string, value any) bool { return value == nil })
	return claims
}

// openSSOSessions opens two sessions of user 2 and one of user 3 with SSO, one of user 2
// with a password, and one of user 2 with an earlier provider that used the same sid.
func openSSOSessions(t *testing.T) *fakeProvider {
	t.Helper()
	useAuditData(t)
	p := useProvider(t, nil)
	dbtest.MustExec(t, `UPDATE users SET oauth_issuer = $1, oauth_provider_id = 'person-' || id WHERE id IN (2, 3)`, p.URL)
	for label, session := range map[string]struct {
		userID int64
		sso    model.SSOSession
	}{
		"laptop":   {2, model.SSOSession{Issuer: p.URL, SessionID: "s-laptop", IDToken: "a"}},
		"phone":    {2, model.SSOSession{Issuer: p.URL, SessionID: "s-phone", IDToken: "a"}},
		"other":    {3, model.SSOSession{Issuer: p.URL, SessionID: "s-other", IDToken: "a"}},
		"password": {2, model.SSOSession{}},
		"earlier":  {2, model.SSOSession{Issuer: "https://old.example.com", SessionID: "s-laptop", IDToken: "a"}},
	} {
		user, err := model.GetUserByID(session.userID)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := service.CreateSSOSession(user, session.sso, "", label); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

const allSSOSessions = "earlier,laptop,other,password,phone"

func TestProviderEndsOnlyTheNamedSessions(t *testing.T) {
	for name, tc := range map[string]struct {
		claims map[string]any
		left   string
	}{
		"session":              {map[string]any{"sid": "s-laptop"}, "earlier,other,password,phone"},
		"session of a person":  {map[string]any{"sid": "s-laptop", "sub": "person-2"}, "earlier,other,password,phone"},
		"person":               {map[string]any{"sub": "person-2"}, "earlier,other,password"},
		"unknown session":      {map[string]any{"sid": "s-unknown"}, allSSOSessions},
		"session of another":   {map[string]any{"sid": "s-laptop", "sub": "person-3"}, allSSOSessions},
		"wildcard as the name": {map[string]any{"sid": "%"}, allSSOSessions},
	} {
		t.Run(name, func(t *testing.T) {
			p := openSSOSessions(t)
			token := sign(t, p.key, p.logoutClaims(tc.claims))
			for range 2 { // the provider repeats a notice whose answer it lost
				if status := notify(t, SSOBackchannelPath, logoutToken(token)); status != http.StatusOK {
					t.Errorf("status = %d, want 200", status)
				}
			}
			if left := openSessions(t); left != tc.left {
				t.Errorf("sessions = %s, want %s", left, tc.left)
			}
		})
	}
}

// Everybody can reach the address, and only the provider may end a session there.
func TestForgedLogoutTokenEndsNoSession(t *testing.T) {
	p := openSSOSessions(t)
	foreignKey := newKey(t)
	signed := func(change map[string]any) string {
		claims := map[string]any{"sid": "s-laptop", "sub": "person-2"}
		maps.Copy(claims, change)
		return sign(t, p.key, p.logoutClaims(claims))
	}
	valid := signed(nil)
	parts := strings.Split(valid, ".")
	for name, body := range map[string]string{
		"nothing":            "",
		"no token":           logoutToken("x"),
		"foreign signature":  logoutToken(sign(t, foreignKey, p.logoutClaims(map[string]any{"sid": "s-laptop"}))),
		"no signature":       logoutToken(encode([]byte(`{"alg":"none"}`)) + "." + parts[1] + "."),
		"another issuer":     logoutToken(signed(map[string]any{"iss": "https://old.example.com"})),
		"another client":     logoutToken(signed(map[string]any{"aud": "other"})),
		"expired":            logoutToken(signed(map[string]any{"exp": time.Now().Add(-time.Hour).Unix()})),
		"ID token":           logoutToken(signed(map[string]any{"events": nil, "nonce": "n"})),
		"nonce":              logoutToken(signed(map[string]any{"nonce": "n"})),
		"no event":           logoutToken(signed(map[string]any{"events": nil})),
		"no token ID":        logoutToken(signed(map[string]any{"jti": nil})),
		"nobody named":       logoutToken(signed(map[string]any{"sid": nil, "sub": nil})),
		"empty names":        logoutToken(signed(map[string]any{"sid": "", "sub": ""})),
		"two tokens, one ok": logoutToken("x") + "&" + logoutToken(valid),
	} {
		if status := notify(t, SSOBackchannelPath, body); status != http.StatusBadRequest {
			t.Errorf("%s = %d, want 400", name, status)
		}
		if left := openSessions(t); left != allSSOSessions {
			t.Fatalf("%s: sessions = %s", name, left)
		}
	}
	if status := notify(t, SSOBackchannelPath+"?"+logoutToken(valid), ""); status != http.StatusBadRequest || openSessions(t) != allSSOSessions {
		t.Errorf("token in the address = %d, want 400 and no change", status)
	}

	// An admin removed the provider.
	p.configure(func(cfg *model.SSOConfig) { *cfg = model.SSOConfig{} })
	if status := notify(t, SSOBackchannelPath, logoutToken(valid)); status != http.StatusBadRequest || openSessions(t) != allSSOSessions {
		t.Errorf("without a provider = %d, want 400 and no change", status)
	}
	// With SSO off the sessions go on, so their end must still arrive.
	p.configure(func(cfg *model.SSOConfig) { cfg.Enabled = false })
	if status := notify(t, SSOBackchannelPath, logoutToken(valid)); status != http.StatusOK || openSessions(t) == allSSOSessions {
		t.Errorf("with SSO off = %d, want 200 and an ended session", status)
	}
}

// The provider sends a notice again only after a failure, so a problem here must be one.
func TestFailedNoticeIsSentAgain(t *testing.T) {
	p := openSSOSessions(t)
	token := sign(t, p.key, p.logoutClaims(map[string]any{"sid": "s-laptop"}))
	p.configure(func(cfg *model.SSOConfig) { cfg.IssuerURL = "https://127.0.0.1:1" })
	if status := notify(t, SSOBackchannelPath, logoutToken(token)); status != http.StatusServiceUnavailable || openSessions(t) != allSSOSessions {
		t.Errorf("status = %d, want 503 and no change", status)
	}
}

// An open page receives the messages of the account until its socket closes.
func TestProviderLogoutClosesTheSockets(t *testing.T) {
	f := openSockets(t)
	p := useProvider(t, nil)
	dbtest.MustExec(t, `UPDATE sessions SET sso_issuer = $1, sso_session_id = 's-laptop' WHERE id = (SELECT MIN(id) FROM sessions WHERE user_id = 7)`, p.URL)
	token := sign(t, p.key, p.logoutClaims(map[string]any{"sid": "s-laptop"}))
	if status := notify(t, SSOBackchannelPath, logoutToken(token)); status != http.StatusOK {
		t.Fatalf("status = %d, want 200", status)
	}
	if closed := f.closedSockets(t); !slices.Equal(closed, []string{"laptop", "laptop listen"}) {
		t.Errorf("closed = %v, want the two sockets of the laptop", closed)
	}
	var user int64
	if err := database.AppDB.QueryRow(`SELECT user_id FROM audit_logs WHERE action = 'user.logout' AND details->>'method' = 'sso'`).Scan(&user); err != nil || user != 7 {
		t.Errorf("audit names user %d (%v), want 7", user, err)
	}
}

// The login stores the session of the provider, or a later notice would find nothing.
func TestSSOLoginCanBeEndedByTheProvider(t *testing.T) {
	useAuditData(t)
	p := useProvider(t, nil)
	attempt := p.start("person-2", "2@example.com")
	attempt.claims["sid"] = "s-1"
	sessionUser(t, attempt.finish())
	notify(t, SSOBackchannelPath, logoutToken(sign(t, p.key, p.logoutClaims(map[string]any{"sid": "s-1", "sub": "person-2"}))))
	if state := accountState(t); !strings.HasSuffix(state, "sessions: 0") {
		t.Errorf("state = %s, want no session", state)
	}
}

// An update must not end the sessions that are open.
func TestOldSessionsSurviveTheUpdate(t *testing.T) {
	useAuditData(t)
	token := newSession(t, 2)
	dbtest.MustExec(t, `ALTER TABLE sessions DROP COLUMN sso_issuer, DROP COLUMN sso_session_id, DROP COLUMN sso_id_token`)
	helper.InitCustomSchema()
	if _, err := model.GetAuthSessionByToken(token); err != nil {
		t.Errorf("old session: %v", err)
	}
	if target := ssoSignOut(t, "session="+token); target != "" {
		t.Errorf("logout of an old session leads to %s", target)
	}
}
