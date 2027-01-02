package service

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"charon/internal/helper"
	"charon/internal/model"

	"github.com/coreos/go-oidc/v3/oidc"
	"golang.org/x/oauth2"
)

// SSOHTTPClient reaches the SSO provider. An admin names its address, so the client
// refuses private networks like every other client for outside hosts.
var SSOHTTPClient = &http.Client{
	Timeout:   10 * time.Second,
	Transport: limitedBody{helper.NewExternalTransport()},
}

// maxSSOAnswer bounds an answer of the provider, because the OIDC library reads each
// answer as a whole.
const maxSSOAnswer = 1 << 20

type limitedBody struct{ next http.RoundTripper }

func (l limitedBody) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := l.next.RoundTrip(req)
	if err == nil {
		resp.Body = http.MaxBytesReader(nil, resp.Body, maxSSOAnswer)
	}
	return resp, err
}

// ssoProviderLifetime is how long the addresses that a provider published are reused.
const ssoProviderLifetime = time.Hour

// ssoProviders holds the provider of the last login, so a login does not load its
// description each time.
var ssoProviders struct {
	sync.Mutex
	issuer   string
	provider *oidc.Provider
	loadedAt time.Time
}

// DiscoverSSOProvider loads the description of the provider and keeps it for the next
// logins. An error means that nobody could sign in with this issuer.
func DiscoverSSOProvider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	provider, err := oidc.NewProvider(oidc.ClientContext(ctx, SSOHTTPClient), issuer)
	if err != nil {
		return nil, err
	}
	ssoProviders.Lock()
	defer ssoProviders.Unlock()
	ssoProviders.issuer, ssoProviders.provider, ssoProviders.loadedAt = issuer, provider, time.Now()
	return provider, nil
}

func ssoProvider(ctx context.Context, issuer string) (*oidc.Provider, error) {
	ssoProviders.Lock()
	provider := ssoProviders.provider
	known := ssoProviders.issuer == issuer && time.Since(ssoProviders.loadedAt) < ssoProviderLifetime
	ssoProviders.Unlock()
	if known {
		return provider, nil
	}
	return DiscoverSSOProvider(ctx, issuer)
}

// SSOFlow holds the random values that tie the answer of the provider to one browser.
type SSOFlow struct{ State, Nonce, Verifier string }

// NewSSOFlow returns the values for one login.
func NewSSOFlow() SSOFlow {
	return SSOFlow{State: oauth2.GenerateVerifier(), Nonce: oauth2.GenerateVerifier(), Verifier: oauth2.GenerateVerifier()}
}

func ssoOAuthConfig(provider *oidc.Provider, cfg model.SSOConfig, redirectURL string) oauth2.Config {
	return oauth2.Config{
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		Endpoint:     provider.Endpoint(),
		RedirectURL:  redirectURL,
		Scopes:       []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail},
	}
}

// SSOLoginURL returns the address of the provider at which the person signs in.
func SSOLoginURL(ctx context.Context, cfg model.SSOConfig, redirectURL string, flow SSOFlow) (string, error) {
	provider, err := ssoProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return "", err
	}
	oauth := ssoOAuthConfig(provider, cfg, redirectURL)
	return oauth.AuthCodeURL(flow.State, oidc.Nonce(flow.Nonce), oauth2.S256ChallengeOption(flow.Verifier)), nil
}

// ssoClaims are the claims that Charon reads. Some providers send email_verified as text.
type ssoClaims struct {
	Email             string `json:"email"`
	EmailVerified     any    `json:"email_verified"`
	Name              string `json:"name"`
	PreferredUsername string `json:"preferred_username"`
}

// SSOIdentity exchanges the code of the provider for the identity of the person. The
// signature, the issuer, the audience, the expiry and the nonce must be right.
func SSOIdentity(ctx context.Context, cfg model.SSOConfig, redirectURL, code string, flow SSOFlow) (model.SSOIdentity, error) {
	ctx = oidc.ClientContext(ctx, SSOHTTPClient)
	provider, err := ssoProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return model.SSOIdentity{}, err
	}
	oauth := ssoOAuthConfig(provider, cfg, redirectURL)
	token, err := oauth.Exchange(ctx, code, oauth2.VerifierOption(flow.Verifier))
	if err != nil {
		return model.SSOIdentity{}, fmt.Errorf("exchange the code: %w", err)
	}
	rawIDToken, _ := token.Extra("id_token").(string)
	idToken, err := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).Verify(ctx, rawIDToken)
	if err != nil {
		return model.SSOIdentity{}, fmt.Errorf("check the ID token: %w", err)
	}
	if idToken.Nonce != flow.Nonce {
		return model.SSOIdentity{}, errors.New("the ID token belongs to another login")
	}
	if idToken.Subject == "" {
		return model.SSOIdentity{}, errors.New("the ID token names no user")
	}
	claims, err := readSSOClaims(ctx, provider, idToken, token)
	if err != nil {
		return model.SSOIdentity{}, err
	}
	// Only the signed token names the session, never the user info.
	var session struct {
		ID string `json:"sid"`
	}
	if err := idToken.Claims(&session); err != nil {
		return model.SSOIdentity{}, fmt.Errorf("read the session of the ID token: %w", err)
	}
	verified := claims.EmailVerified == true || claims.EmailVerified == "true"
	return model.SSOIdentity{
		Issuer:       idToken.Issuer,
		Subject:      idToken.Subject,
		Email:        normalizeSSOEmail(claims.Email),
		EmailTrusted: verified || cfg.TrustEmail,
		Username:     claims.PreferredUsername,
		FullName:     firstRunes(helper.SanitizeLogValue(claims.Name), 100),
		SessionID:    session.ID,
		IDToken:      rawIDToken,
	}, nil
}

// readSSOClaims reads the claims from the ID token. A provider may leave the address out
// of it and give it only at the userinfo address.
func readSSOClaims(ctx context.Context, provider *oidc.Provider, idToken *oidc.IDToken, token *oauth2.Token) (ssoClaims, error) {
	var claims ssoClaims
	if err := idToken.Claims(&claims); err != nil {
		return claims, fmt.Errorf("read the ID token: %w", err)
	}
	if claims.Email != "" || provider.UserInfoEndpoint() == "" {
		return claims, nil
	}
	info, err := provider.UserInfo(ctx, oauth2.StaticTokenSource(token))
	if err != nil {
		return claims, fmt.Errorf("read the user info: %w", err)
	}
	// The user info is not signed for this login, so it must name the same person.
	if info.Subject != idToken.Subject {
		return claims, errors.New("the user info belongs to another user")
	}
	var more ssoClaims
	if err := info.Claims(&more); err != nil {
		return claims, fmt.Errorf("read the user info: %w", err)
	}
	more.Name = cmp.Or(claims.Name, more.Name)
	more.PreferredUsername = cmp.Or(claims.PreferredUsername, more.PreferredUsername)
	return more, nil
}

// normalizeSSOEmail returns the address in lower case, or an empty text when Charon cannot
// compare it safely. In the database, LOWER turns some foreign letters into ASCII ones,
// so such an address could match the account of somebody else.
func normalizeSSOEmail(email string) string {
	at := strings.LastIndex(email, "@")
	if at < 1 || at == len(email)-1 || len(email) > 255 {
		return ""
	}
	if strings.ContainsFunc(email, func(r rune) bool { return r <= ' ' || r > '~' }) {
		return ""
	}
	return strings.ToLower(email)
}

func firstRunes(text string, limit int) string {
	runes := []rune(text)
	return string(runes[:min(len(runes), limit)])
}
