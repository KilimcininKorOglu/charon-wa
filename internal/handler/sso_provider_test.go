package handler

import (
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"math/big"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"charon/config"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// fakeProvider is an OpenID Connect provider. It checks the client, the redirect address,
// the PKCE verifier and the single use of a code, as RFC 6749 and RFC 7636 demand.
type fakeProvider struct {
	*httptest.Server
	t        *testing.T
	key      *rsa.PrivateKey
	mu       sync.Mutex
	codes    map[string]fakeCode
	userInfo map[string]any // nil when the provider has no answer there
	signOut  string         // the published sign-out address
}

// fakeCode is a login that the person finished at the provider.
type fakeCode struct {
	challenge string
	idToken   string
}

func newKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

// useProvider starts a provider and stores it as the SSO configuration.
func useProvider(t *testing.T, change func(*model.SSOConfig)) *fakeProvider {
	t.Helper()
	p := &fakeProvider{t: t, key: newKey(t), codes: map[string]fakeCode{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		p.answer(w, http.StatusOK, map[string]any{
			"issuer": p.URL, "authorization_endpoint": p.URL + "/authorize", "token_endpoint": p.URL + "/token",
			"jwks_uri": p.URL + "/keys", "userinfo_endpoint": p.URL + "/userinfo", "end_session_endpoint": p.signOut,
			"id_token_signing_alg_values_supported": []string{"RS256"},
		})
	})
	mux.HandleFunc("GET /keys", func(w http.ResponseWriter, _ *http.Request) {
		p.answer(w, http.StatusOK, map[string]any{"keys": []any{map[string]any{
			"kty": "RSA", "use": "sig", "alg": "RS256", "kid": "k",
			"n": encode(p.key.N.Bytes()), "e": encode(big.NewInt(int64(p.key.E)).Bytes()),
		}}})
	})
	mux.HandleFunc("POST /token", p.token)
	mux.HandleFunc("GET /userinfo", func(w http.ResponseWriter, _ *http.Request) {
		p.answer(w, http.StatusOK, p.userInfo)
	})
	p.Server = httptest.NewTLSServer(mux)
	t.Cleanup(p.Close)

	previousClient, previousURL := service.SSOHTTPClient, config.PublicURL
	service.SSOHTTPClient, config.PublicURL = p.Client(), "https://charon.example.com"
	t.Cleanup(func() { service.SSOHTTPClient, config.PublicURL = previousClient, previousURL })

	p.configure(change)
	return p
}

// configure stores the settings of this provider with the given change.
func (p *fakeProvider) configure(change func(*model.SSOConfig)) {
	p.t.Helper()
	_, err := model.ChangeSSOConfig(func(cfg *model.SSOConfig) error {
		*cfg = model.SSOConfig{Enabled: true, IssuerURL: p.URL, ClientID: "charon", ClientSecret: "synthetic-secret"}
		if change != nil {
			change(cfg)
		}
		return nil
	})
	if err != nil {
		p.t.Fatal(err)
	}
}

func encode(raw []byte) string { return base64.RawURLEncoding.EncodeToString(raw) }

func (p *fakeProvider) answer(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(body); err != nil {
		p.t.Errorf("answer of the provider: %v", err)
	}
}

func (p *fakeProvider) token(w http.ResponseWriter, r *http.Request) {
	id, secret, basic := r.BasicAuth()
	if !basic {
		id, secret = r.FormValue("client_id"), r.FormValue("client_secret")
	}
	p.mu.Lock()
	code, known := p.codes[r.FormValue("code")]
	delete(p.codes, r.FormValue("code"))
	p.mu.Unlock()

	challenge := sha256.Sum256([]byte(r.FormValue("code_verifier")))
	if !known || id != "charon" || secret != "synthetic-secret" || encode(challenge[:]) != code.challenge ||
		r.FormValue("redirect_uri") != "https://charon.example.com/auth/sso/callback" {
		p.answer(w, http.StatusBadRequest, map[string]any{"error": "invalid_grant"})
		return
	}
	p.answer(w, http.StatusOK, map[string]any{"access_token": "a", "token_type": "Bearer", "id_token": code.idToken})
}

func sign(t *testing.T, key *rsa.PrivateKey, claims map[string]any) string {
	t.Helper()
	body, err := json.Marshal(claims)
	if err != nil {
		t.Fatal(err)
	}
	signed := encode([]byte(`{"alg":"RS256","kid":"k"}`)) + "." + encode(body)
	digest := sha256.Sum256([]byte(signed))
	signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return signed + "." + encode(signature)
}

// ssoAttempt is one login in a browser. A test changes it before the browser returns.
type ssoAttempt struct {
	p      *fakeProvider
	claims map[string]any
	key    *rsa.PrivateKey
	query  url.Values
	cookie string
}

func serveSSO(path, cookie string) *httptest.ResponseRecorder {
	e := echo.New()
	e.GET("/auth/sso/login", StartSSOLogin)
	e.GET(SSOCallbackPath, FinishSSOLogin)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	if cookie != "" {
		req.Header.Set("Cookie", cookie)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec
}

// start opens the login and returns the attempt of a person with the address.
func (p *fakeProvider) start(subject, email string) *ssoAttempt {
	p.t.Helper()
	rec := serveSSO("/auth/sso/login", "")
	target, err := url.Parse(rec.Header().Get("Location"))
	if err != nil || !strings.HasPrefix(target.String(), p.URL+"/authorize?") {
		p.t.Fatalf("login leads to %q (%v), want the provider", rec.Header().Get("Location"), err)
	}
	asked := target.Query()
	return &ssoAttempt{
		p: p, key: p.key,
		claims: map[string]any{
			"iss": p.URL, "aud": "charon", "sub": subject, "email": email, "email_verified": true,
			"nonce": asked.Get("nonce"), "iat": time.Now().Unix(), "exp": time.Now().Add(time.Minute).Unix(),
		},
		query:  url.Values{"state": {asked.Get("state")}, "code": {asked.Get("code_challenge")}},
		cookie: cookiePair(p.t, rec, "sso_flow"),
	}
}

// cookiePair returns the cookie as the browser sends it back.
func cookiePair(t *testing.T, rec *httptest.ResponseRecorder, name string) string {
	t.Helper()
	for _, cookie := range rec.Result().Cookies() {
		if cookie.Name == name && cookie.Value != "" {
			return cookie.Name + "=" + cookie.Value
		}
	}
	t.Fatalf("no cookie %s in the answer", name)
	return ""
}

// finish lets the provider send the browser back.
func (a *ssoAttempt) finish() *httptest.ResponseRecorder {
	a.p.t.Helper()
	challenge := a.query.Get("code")
	a.p.mu.Lock()
	a.p.codes[challenge] = fakeCode{challenge: challenge, idToken: sign(a.p.t, a.key, a.claims)}
	a.p.mu.Unlock()
	return a.returnToCharon()
}

func (a *ssoAttempt) returnToCharon() *httptest.ResponseRecorder {
	return serveSSO(SSOCallbackPath+"?"+a.query.Encode(), a.cookie)
}
