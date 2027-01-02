package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"

	"charon/config"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// SSOBackchannelPath is where the provider reports that a person signed out there.
const SSOBackchannelPath = "/auth/sso/backchannel-logout"

// ssoBackchannelURL and ssoSignedOutURL are registered at the provider like ssoCallbackURL.
func ssoBackchannelURL() string { return config.PublicURL + SSOBackchannelPath }
func ssoSignedOutURL() string   { return config.PublicURL + "/login" }

// ssoLogoutURL returns where the person ends the session at the provider, or an empty text.
// The session here has already ended, so a problem goes only to the log.
func ssoLogoutURL(c echo.Context, session model.SSOSession) string {
	if session.IDToken == "" {
		return ""
	}
	cfg, err := model.GetSSOConfig()
	if err != nil {
		log.Printf("Failed to read the SSO settings for a logout: %v", err)
		return ""
	}
	target, err := service.SSOLogoutURL(c.Request().Context(), *cfg, session, ssoSignedOutURL())
	if err != nil {
		log.Printf("No logout at the SSO provider: %s", helper.SanitizeLogValue(err.Error()))
	}
	return target
}

// SSOBackchannelLogout ends the sessions of a person who signed out at the provider. The
// signature of the token is the only proof of the sender.
// POST /auth/sso/backchannel-logout
func SSOBackchannelLogout(c echo.Context) error {
	cfg, err := model.GetSSOConfig()
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the SSO settings", "DB_ERROR", err.Error())
	}
	// PostFormValue ignores the query, because an address ends up in logs.
	ended, err := service.EndSSOSessions(c.Request().Context(), *cfg, c.Request().PostFormValue("logout_token"))
	if errors.Is(err, service.ErrSSOLogoutToken) {
		return ErrorResponse(c, http.StatusBadRequest, "The logout token is not valid", "INVALID_LOGOUT_TOKEN", helper.SanitizeLogValue(err.Error()))
	}
	if err != nil {
		return ErrorResponse(c, http.StatusServiceUnavailable, "The sessions could not be ended. Send the request again", "LOGOUT_FAILED", helper.SanitizeLogValue(err.Error()))
	}
	for _, session := range ended {
		writeAuditAs(c, sql.NullInt64{Int64: session.UserID, Valid: true},
			auditEvent{"user.logout", "user", session.Username, map[string]any{"method": "sso"}})
	}
	return SuccessResponse(c, http.StatusOK, "Sessions ended", nil)
}
