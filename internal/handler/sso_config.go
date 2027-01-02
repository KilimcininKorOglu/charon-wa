package handler

import (
	"cmp"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// ssoConfigResponse shows the settings without the client secret.
func ssoConfigResponse(cfg *model.SSOConfig) map[string]any {
	return map[string]any{
		"enabled":                 cfg.Enabled,
		"issuer_url":              cfg.IssuerURL,
		"client_id":               cfg.ClientID,
		"client_secret_set":       cfg.ClientSecret != "",
		"trust_email":             cfg.TrustEmail,
		"auto_create":             cfg.AutoCreate,
		"allowed_domains":         append([]string{}, cfg.AllowedDomains...), // never null
		"default_role":            cmp.Or(cfg.DefaultRole, "user"),
		"password_login_disabled": cfg.PasswordLoginDisabled,
		"redirect_url":            ssoCallbackURL(),
		"signed_out_url":          ssoSignedOutURL(),
		"backchannel_logout_url":  ssoBackchannelURL(),
	}
}

// GetSSOConfigHandler returns the SSO settings.
// GET /api/system/sso
func GetSSOConfigHandler(c echo.Context) error {
	cfg, err := model.GetSSOConfig()
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the SSO settings", "DB_ERROR", err.Error())
	}
	return SuccessResponse(c, http.StatusOK, "SSO settings retrieved", ssoConfigResponse(cfg))
}

var errSSOSecretMissing = errors.New("the client secret is missing")

// storeSSOConfig replaces the settings. An empty secret keeps the stored one, but only for
// the same provider and client. A secret must not go to another address than the one it
// was entered for.
func storeSSOConfig(next model.SSOConfig) (*model.SSOConfig, error) {
	return model.ChangeSSOConfig(func(stored *model.SSOConfig) error {
		if next.ClientSecret == "" && stored.IssuerURL == next.IssuerURL && stored.ClientID == next.ClientID {
			next.ClientSecret = stored.ClientSecret
		}
		if next.Enabled && next.ClientSecret == "" {
			return errSSOSecretMissing
		}
		*stored = next
		return nil
	})
}

// UpdateSSOConfigHandler replaces the SSO settings. They hold from the next login on.
// POST /api/system/sso
func UpdateSSOConfigHandler(c echo.Context) error {
	var req model.SSOConfig
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "INVALID_REQUEST", err.Error())
	}
	normalizeSSOConfig(&req)
	if problem := ssoConfigProblem(req); problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}
	if req.Enabled {
		if _, err := service.DiscoverSSOProvider(c.Request().Context(), req.IssuerURL); err != nil {
			return ssoDiscoveryError(c, err)
		}
	}

	cfg, err := storeSSOConfig(req)
	if errors.Is(err, errSSOSecretMissing) {
		return ErrorResponse(c, http.StatusBadRequest, "Enter the client secret", "VALIDATION_ERROR", "")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to save the SSO settings", "DB_ERROR", err.Error())
	}

	saved := ssoConfigResponse(cfg)
	writeAudit(c, auditEvent{"system.sso_update", "system", "sso", saved})
	return SuccessResponse(c, http.StatusOK, "SSO settings updated", saved)
}

func normalizeSSOConfig(cfg *model.SSOConfig) {
	cfg.IssuerURL = strings.TrimSpace(cfg.IssuerURL)
	cfg.ClientID = strings.TrimSpace(cfg.ClientID)
	cfg.ClientSecret = strings.TrimSpace(cfg.ClientSecret)
	cfg.DefaultRole = cmp.Or(cfg.DefaultRole, "user")
	domains := []string{}
	for _, domain := range cfg.AllowedDomains {
		domain = strings.ToLower(strings.TrimPrefix(strings.TrimSpace(domain), "@"))
		if domain != "" && !slices.Contains(domains, domain) {
			domains = append(domains, domain)
		}
	}
	cfg.AllowedDomains = domains
}

// mailDomain matches a domain in the form of an address, with at least one dot.
var mailDomain = regexp.MustCompile(`^[a-z0-9-]+(\.[a-z0-9-]+)+$`)

// ssoConfigProblem names the first setting that cannot be stored, or returns an empty text.
func ssoConfigProblem(cfg model.SSOConfig) string {
	problem := tooLong(textField{"issuer_url", cfg.IssuerURL, 500}, textField{"client_id", cfg.ClientID, 255},
		textField{"client_secret", cfg.ClientSecret, 1000}, textField{"allowed_domains", strings.Join(cfg.AllowedDomains, ","), 2000})
	if problem == "" {
		problem = ssoProviderProblem(cfg)
	}
	if problem == "" {
		problem = ssoAccountProblem(cfg)
	}
	return problem
}

func ssoProviderProblem(cfg model.SSOConfig) string {
	if cfg.IssuerURL != "" && !isIssuerURL(cfg.IssuerURL) {
		return "The issuer address must start with https:// and have no query"
	}
	if cfg.Enabled && (cfg.IssuerURL == "" || cfg.ClientID == "") {
		return "Enter the issuer address and the client ID"
	}
	// PostgreSQL refuses this character inside of a JSON value.
	if strings.ContainsRune(cfg.ClientID+cfg.ClientSecret, 0) {
		return "The client ID or the client secret has an invalid character"
	}
	return ""
}

func ssoAccountProblem(cfg model.SSOConfig) string {
	if cfg.DefaultRole != "user" && cfg.DefaultRole != "viewer" {
		return "The role of new accounts must be user or viewer"
	}
	if cfg.AutoCreate && len(cfg.AllowedDomains) == 0 {
		return "Enter at least one allowed email domain"
	}
	if slices.ContainsFunc(cfg.AllowedDomains, func(domain string) bool { return !mailDomain.MatchString(domain) }) {
		return "An allowed email domain is invalid. Write it like example.com"
	}
	return ""
}

// isIssuerURL checks the form that OpenID Connect Discovery demands of an issuer.
func isIssuerURL(text string) bool {
	parsed, err := url.Parse(text)
	return err == nil && parsed.Scheme == "https" && parsed.Hostname() != "" && parsed.User == nil &&
		!strings.ContainsAny(text, "?#")
}

func ssoDiscoveryError(c echo.Context, err error) error {
	message := "The SSO provider did not answer as expected. Check the issuer address, also its last slash"
	if errors.Is(err, helper.ErrPrivateAddress) {
		message = "The SSO provider is in a private network. Charon connects only to public addresses"
	}
	return ErrorResponse(c, http.StatusBadRequest, message, "SSO_PROVIDER_UNAVAILABLE", helper.SanitizeLogValue(err.Error()))
}
