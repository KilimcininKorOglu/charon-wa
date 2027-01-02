package handler

import (
	"crypto/subtle"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"charon/config"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// SSOCallbackPath is where the provider sends the browser back to.
const SSOCallbackPath = "/auth/sso/callback"

// ssoCallbackURL is the address that the admin registers at the provider. It never comes
// from the Host header, which the client chooses.
func ssoCallbackURL() string { return config.PublicURL + SSOCallbackPath }

// GetSSOStatus tells the login page which ways to sign in exist.
// GET /auth/sso
func GetSSOStatus(c echo.Context) error {
	cfg, err := model.GetSSOConfig()
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the SSO settings", "DB_ERROR", err.Error())
	}
	return SuccessResponse(c, http.StatusOK, "SSO status retrieved", map[string]any{
		"enabled":        cfg.Enabled,
		"password_login": cfg.PasswordLoginAllowed("user"),
	})
}

const ssoFlowCookie = "sso_flow"

// setSSOFlowCookie keeps the values of a running login in the browser that started it. An
// empty value deletes them. The provider sends the browser back from another site, and
// SameSite=Strict would hold the cookie back then.
func setSSOFlowCookie(c echo.Context, value string) {
	maxAge := 600
	if value == "" {
		maxAge = -1
	}
	// Same COOKIE_SECURE reasoning as setSessionCookie.
	// #nosec G124
	cookie := &http.Cookie{ // nosemgrep: go.lang.security.audit.net.cookie-missing-secure.cookie-missing-secure
		Name:     ssoFlowCookie,
		Value:    value,
		Path:     SSOCallbackPath,
		HttpOnly: true,
		Secure:   config.CookieSecure,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   maxAge,
	}
	c.SetCookie(cookie)
}

// takeSSOFlow returns the running login of this browser and deletes it. It reports false
// when there is none or when the state of the provider does not belong to it.
func takeSSOFlow(c echo.Context) (service.SSOFlow, bool) {
	cookie, err := c.Cookie(ssoFlowCookie)
	setSSOFlowCookie(c, "")
	if err != nil {
		return service.SSOFlow{}, false
	}
	parts := strings.Split(cookie.Value, ".")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" {
		return service.SSOFlow{}, false
	}
	flow := service.SSOFlow{State: parts[0], Nonce: parts[1], Verifier: parts[2]}
	return flow, subtle.ConstantTimeCompare([]byte(flow.State), []byte(c.QueryParam("state"))) == 1
}

// refuseSSO sends the browser to the login page, which shows a text for the code. The
// reason goes only to the log and to the audit log.
func refuseSSO(c echo.Context, code string, reason error) error {
	text := helper.SanitizeLogValue(reason.Error())
	log.Printf("SSO login refused: %s: %s", code, text)
	writeAudit(c, auditEvent{"user.login_failed", "user", "", map[string]any{"method": "sso", "reason": text}})
	return c.Redirect(http.StatusFound, "/login?sso_error="+code)
}

var errSSODisabled = errors.New("SSO is switched off")

// enabledSSOConfig returns errSSODisabled while SSO is off.
func enabledSSOConfig() (*model.SSOConfig, error) {
	cfg, err := model.GetSSOConfig()
	if err == nil && !cfg.Enabled {
		err = errSSODisabled
	}
	return cfg, err
}

// StartSSOLogin sends the browser to the provider.
// GET /auth/sso/login
func StartSSOLogin(c echo.Context) error {
	cfg, err := enabledSSOConfig()
	if err != nil {
		return refuseSSO(c, ssoErrorCode(err), err)
	}
	flow := service.NewSSOFlow()
	target, err := service.SSOLoginURL(c.Request().Context(), *cfg, ssoCallbackURL(), flow)
	if err != nil {
		return refuseSSO(c, "unavailable", err)
	}
	setSSOFlowCookie(c, flow.State+"."+flow.Nonce+"."+flow.Verifier)
	return c.Redirect(http.StatusFound, target)
}

// FinishSSOLogin signs the person in whom the provider sends back.
// GET /auth/sso/callback
func FinishSSOLogin(c echo.Context) error {
	flow, ok := takeSSOFlow(c)
	if !ok {
		return refuseSSO(c, "expired", errors.New("the login was not started in this browser"))
	}
	if reason := c.QueryParam("error"); reason != "" {
		return refuseSSO(c, "denied", errors.New("the provider answered "+reason))
	}
	user, session, err := ssoUser(c, flow)
	if err != nil {
		return refuseSSO(c, ssoErrorCode(err), err)
	}
	rawToken, err := service.CreateSSOSession(user, session, c.RealIP(), userAgent(c))
	if err != nil {
		return refuseSSO(c, ssoErrorCode(err), err)
	}
	setSessionCookie(c, rawToken)
	if err := model.UpdateLastLogin(user.ID); err != nil {
		log.Printf("Failed to store the login time of user %d: %v", user.ID, err)
	}
	auditSSO(c, user, "user.login", map[string]any{})
	return c.Redirect(http.StatusFound, "/")
}

// ssoUser finds, connects or creates the account of the person, and returns it with the
// session at the provider. It reads the settings again, because an admin can switch SSO off
// while a person is at the provider.
func ssoUser(c echo.Context, flow service.SSOFlow) (*model.User, model.SSOSession, error) {
	cfg, err := enabledSSOConfig()
	if err != nil {
		return nil, model.SSOSession{}, err
	}
	identity, err := service.SSOIdentity(c.Request().Context(), *cfg, ssoCallbackURL(), c.QueryParam("code"), flow)
	if err != nil {
		return nil, model.SSOSession{}, err
	}
	user, created, err := model.FindOrCreateSSOUser(identity, *cfg)
	if err == nil && created {
		auditSSO(c, user, "user.create", map[string]any{"user_id": user.ID, "role": user.Role})
	}
	return user, model.SSOSession{Issuer: identity.Issuer, SessionID: identity.SessionID, IDToken: identity.IDToken}, err
}

func auditSSO(c echo.Context, user *model.User, action string, details map[string]any) {
	details["method"] = "sso"
	writeAuditAs(c, sql.NullInt64{Int64: user.ID, Valid: true}, auditEvent{action, "user", user.Username, details})
}

// ssoErrorCode names a refusal for the login page.
func ssoErrorCode(err error) string {
	for _, known := range []struct {
		err  error
		code string
	}{
		{errSSODisabled, "disabled"},
		{model.ErrSSOEmailNotTrusted, "email_not_verified"},
		{model.ErrSSONoAccount, "no_account"},
		{model.ErrSSOEmailTaken, "email_taken"},
		{model.ErrUserInactive, "account_disabled"},
	} {
		if errors.Is(err, known.err) {
			return known.code
		}
	}
	return "failed"
}
