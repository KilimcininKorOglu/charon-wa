package model

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"charon/database"
)

const keySSOConfig = "sso_config"

// SSOConfig is the single sign-on configuration that an admin edits. Every login reads
// it from the database, so a change holds at once in every API process.
type SSOConfig struct {
	Enabled      bool   `json:"enabled"`
	IssuerURL    string `json:"issuer_url"`
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`

	// TrustEmail accepts an e-mail address that the provider does not mark as verified.
	TrustEmail bool `json:"trust_email"`

	// AutoCreate creates an account for a person without one, when the address belongs
	// to one of AllowedDomains. The account starts with DefaultRole.
	AutoCreate     bool     `json:"auto_create"`
	AllowedDomains []string `json:"allowed_domains"`
	DefaultRole    string   `json:"default_role"`

	// PasswordLoginDisabled leaves the login with a password to admins.
	PasswordLoginDisabled bool `json:"password_login_disabled"`
}

// PasswordLoginAllowed reports whether an account of the role can sign in with its
// password. An admin always can, because a broken provider would lock everybody out.
func (c SSOConfig) PasswordLoginAllowed(role string) bool {
	return role == "admin" || !c.Enabled || !c.PasswordLoginDisabled
}

// GetSSOConfig reads the stored configuration. Without one, SSO is off.
func GetSSOConfig() (*SSOConfig, error) {
	var value json.RawMessage
	err := database.AppDB.QueryRow(`SELECT value FROM system_settings WHERE key = $1`, keySSOConfig).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return &SSOConfig{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get the SSO configuration: %w", err)
	}
	var cfg SSOConfig
	if err := json.Unmarshal(value, &cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal the SSO configuration: %w", err)
	}
	return &cfg, nil
}

// ChangeSSOConfig applies change to the stored configuration while its row is locked.
func ChangeSSOConfig(change func(*SSOConfig) error) (*SSOConfig, error) {
	return changeSetting(keySSOConfig, change)
}

// SSOIdentity is a person as the provider describes them. Only Issuer and Subject
// identify the person. The address can change and can belong to somebody else later.
type SSOIdentity struct {
	Issuer, Subject string
	Email           string // lower case, or empty
	EmailTrusted    bool
	Username        string // a wish for a new account
	FullName        string
	SessionID       string // of the session at the provider, or empty
	IDToken         string
}

var (
	ErrSSOEmailNotTrusted = errors.New("the provider does not confirm the e-mail address")
	ErrSSONoAccount       = errors.New("no account for this person")
	ErrSSOEmailTaken      = errors.New("the account with this e-mail address belongs to another person of the provider")
)

// FindOrCreateSSOUser returns the active account of the person. The first login connects
// the account that has the e-mail address, or creates one when cfg allows it. created
// reports a new account. Every refusal leaves the accounts as they are.
func FindOrCreateSSOUser(identity SSOIdentity, cfg SSOConfig) (user *User, created bool, err error) {
	id, err := linkedSSOUser(database.AppDB, identity)
	if errors.Is(err, sql.ErrNoRows) {
		id, created, err = connectSSOUser(identity, cfg)
	}
	if err != nil {
		return nil, false, err
	}
	user, err = GetUserByID(id)
	if err != nil {
		return nil, false, err
	}
	if !user.IsActive {
		return nil, false, ErrUserInactive
	}
	return user, created, nil
}

type rowQuerier interface {
	QueryRow(query string, args ...any) *sql.Row
}

func linkedSSOUser(db rowQuerier, identity SSOIdentity) (id int64, err error) {
	err = db.QueryRow(`SELECT id FROM users WHERE oauth_issuer = $1 AND oauth_provider_id = $2`,
		identity.Issuer, identity.Subject).Scan(&id)
	return id, err
}

// connectSSOUser handles the first login of a person.
func connectSSOUser(identity SSOIdentity, cfg SSOConfig) (id int64, created bool, err error) {
	if identity.Email == "" || !identity.EmailTrusted {
		return 0, false, ErrSSOEmailNotTrusted
	}
	tx, err := database.AppDB.Begin()
	if err != nil {
		return 0, false, err
	}
	defer func() { _ = tx.Rollback() }()

	// First logins run one after the other, so two tabs of one person get one account.
	if _, err := tx.Exec(`SELECT pg_advisory_xact_lock(hashtextextended('sso_first_login', 0))`); err != nil {
		return 0, false, err
	}
	id, err = linkedSSOUser(tx, identity)
	if errors.Is(err, sql.ErrNoRows) {
		id, err = linkSSOUserByEmail(tx, identity)
	}
	if errors.Is(err, sql.ErrNoRows) {
		created = true
		id, err = createSSOUser(tx, identity, cfg)
	}
	if err != nil {
		return 0, false, err
	}
	return id, created, tx.Commit()
}

// linkSSOUserByEmail connects the account with the address of the person. It returns
// sql.ErrNoRows when there is none. The account keeps its password.
func linkSSOUserByEmail(tx *sql.Tx, identity SSOIdentity) (int64, error) {
	rows, err := tx.Query(`
		SELECT id, COALESCE(is_active, false), oauth_issuer IS NOT DISTINCT FROM $2
		FROM users WHERE LOWER(email) = $1 FOR UPDATE`, identity.Email, identity.Issuer)
	if err != nil {
		return 0, err
	}
	defer func() { _ = rows.Close() }()

	var id int64
	var active, taken bool
	matches := 0
	for rows.Next() {
		if err := rows.Scan(&id, &active, &taken); err != nil {
			return 0, err
		}
		matches++
	}
	if err := rows.Err(); err != nil {
		return 0, err
	}

	switch {
	case matches == 0:
		return 0, sql.ErrNoRows
	case matches > 1:
		return 0, fmt.Errorf("%w: %d accounts have the address", ErrSSONoAccount, matches)
	case !active:
		return 0, ErrUserInactive
	case taken:
		return 0, ErrSSOEmailTaken
	}
	_, err = tx.Exec(`UPDATE users SET oauth_issuer = $1, oauth_provider_id = $2, updated_at = NOW() WHERE id = $3`,
		identity.Issuer, identity.Subject, id)
	return id, err
}

// allowsNewAccount reports whether the domain of the address is in the list. A subdomain
// needs its own entry.
func (c SSOConfig) allowsNewAccount(email string) bool {
	return c.AutoCreate && slices.Contains(c.AllowedDomains, email[strings.LastIndex(email, "@")+1:])
}

// createSSOUser creates the account of a new person. It has no password.
func createSSOUser(tx *sql.Tx, identity SSOIdentity, cfg SSOConfig) (int64, error) {
	if !cfg.allowsNewAccount(identity.Email) {
		return 0, ErrSSONoAccount
	}
	role := "user"
	if cfg.DefaultRole == "viewer" {
		role = "viewer"
	}
	base := ssoUsername(identity)
	name := base
	for range 10 {
		// The startup promotes an account with the name "admin" when no admin is left.
		if name != "admin" {
			var id int64
			err := tx.QueryRow(`
				INSERT INTO users (username, email, full_name, auth_provider, oauth_issuer, oauth_provider_id, role, is_active, email_verified)
				VALUES ($1, $2, NULLIF($3, ''), 'oidc', $4, $5, $6, true, true)
				ON CONFLICT (username) DO NOTHING RETURNING id`,
				name, identity.Email, identity.FullName, identity.Issuer, identity.Subject, role).Scan(&id)
			if !errors.Is(err, sql.ErrNoRows) {
				return id, err
			}
		}
		suffix := make([]byte, 3)
		if _, err := rand.Read(suffix); err != nil {
			return 0, err
		}
		name = base + "-" + hex.EncodeToString(suffix)
	}
	return 0, fmt.Errorf("no free username for %q", base)
}

// ssoUsername derives a username of at most 40 characters from the wish of the provider
// or from the address.
func ssoUsername(identity SSOIdentity) string {
	for _, wish := range []string{identity.Username, identity.Email} {
		local, _, _ := strings.Cut(strings.ToLower(wish), "@")
		name := strings.Map(func(r rune) rune {
			if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || strings.ContainsRune("._-", r) {
				return r
			}
			return -1
		}, local)
		if name != "" {
			return name[:min(len(name), 40)]
		}
	}
	return "user"
}
