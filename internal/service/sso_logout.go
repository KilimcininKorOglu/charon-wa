package service

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"time"

	"charon/internal/model"
	"charon/internal/ws"

	"github.com/coreos/go-oidc/v3/oidc"
)

// ssoLogoutTimeout bounds how long a person waits for the provider. The own session has
// already ended then.
const ssoLogoutTimeout = 3 * time.Second

// SSOLogoutURL returns the address at which the person ends the session at the provider. It
// is empty when the session did not come from the provider in cfg, or when the provider has
// no such address. The provider sends the browser to returnURL afterwards.
func SSOLogoutURL(ctx context.Context, cfg model.SSOConfig, session model.SSOSession, returnURL string) (string, error) {
	if session.IDToken == "" || !cfg.Enabled || session.Issuer != cfg.IssuerURL {
		return "", nil
	}
	ctx, cancel := context.WithTimeout(ctx, ssoLogoutTimeout)
	defer cancel()
	provider, err := ssoProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return "", err
	}
	var published struct {
		EndSession string `json:"end_session_endpoint"`
	}
	if err := provider.Claims(&published); err != nil {
		return "", fmt.Errorf("read the description of the provider: %w", err)
	}
	if published.EndSession == "" {
		return "", nil
	}
	target, err := url.Parse(published.EndSession)
	if err != nil {
		return "", fmt.Errorf("read the sign-out address: %w", err)
	}
	// The browser opens this address, so a javascript: address must not get through.
	if target.Scheme != "https" || target.Host == "" {
		return "", errors.New("the sign-out address of the provider does not use https")
	}
	query := target.Query()
	query.Set("id_token_hint", session.IDToken)
	query.Set("client_id", cfg.ClientID)
	query.Set("post_logout_redirect_uri", returnURL)
	target.RawQuery = query.Encode()
	return target.String(), nil
}

// ErrSSOLogoutToken reports a notice that does not come from the provider or is not valid.
var ErrSSOLogoutToken = errors.New("the logout token is not valid")

// EndSSOSessions ends the sessions that the logout token of the provider names and closes
// their WebSockets. It also works while SSO is switched off, because the sessions go on then.
func EndSSOSessions(ctx context.Context, cfg model.SSOConfig, rawToken string) ([]model.EndedSession, error) {
	if cfg.IssuerURL == "" || cfg.ClientID == "" {
		return nil, fmt.Errorf("%w: no provider is configured", ErrSSOLogoutToken)
	}
	ctx = oidc.ClientContext(ctx, SSOHTTPClient)
	provider, err := ssoProvider(ctx, cfg.IssuerURL)
	if err != nil {
		return nil, err
	}
	token, err := provider.Verifier(&oidc.Config{ClientID: cfg.ClientID}).VerifyLogout(ctx, rawToken)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrSSOLogoutToken, err)
	}
	ended, err := model.DeleteSSOSessions(token.Issuer, token.Subject, token.SessionID)
	CloseSockets(func(client *ws.Client) bool {
		return slices.ContainsFunc(ended, func(session model.EndedSession) bool { return session.SessionID == client.SessionID })
	})
	return ended, err
}
