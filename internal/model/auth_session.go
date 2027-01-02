package model

import (
	"cmp"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"charon/database"
)

// AuthSession represents a cookie-based user session stored in the database
type AuthSession struct {
	ID           int64
	SessionID    string // SHA-256 hash stored in DB
	UserID       int64
	Username     string
	Role         string
	IPAddress    sql.NullString
	UserAgent    sql.NullString
	CreatedAt    time.Time
	ExpiresAt    time.Time
	LastActiveAt time.Time
}

var (
	ErrSessionNotFound = errors.New("session not found")
	ErrSessionExpired  = errors.New("session expired")
	ErrUserInactive    = errors.New("user inactive")
)

func hashSessionToken(raw string) string {
	hash := sha256.Sum256([]byte(raw))
	return fmt.Sprintf("%x", hash)
}

// AbsoluteSessionLifetime caps the wall-clock lifetime of any session regardless of sliding activity.
const AbsoluteSessionLifetime = 30 * 24 * time.Hour

// SSOSession names the session at the provider that a login came from. It is empty for a
// login with a password.
type SSOSession struct {
	Issuer    string
	SessionID string // the sid claim, which not every provider sends
	IDToken   string // proves to the provider whose session ends
}

// CreateAuthSession creates a new session and returns the raw (unhashed) token.
// passwordHash is the hash that the login was checked against. When the user has
// another one by now, or is not active, the result is ErrInvalidCredentials. An account
// that signs in only with SSO has no hash.
func CreateAuthSession(userID int64, passwordHash sql.NullString, ipAddress, userAgent string, expiry time.Duration, sso SSOSession) (string, error) {
	db := database.AppDB

	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	rawToken := hex.EncodeToString(b)
	hashedToken := hashSessionToken(rawToken)

	now := time.Now()
	absoluteExpiresAt := now.Add(AbsoluteSessionLifetime)
	expiresAt := now.Add(expiry)
	if expiresAt.After(absoluteExpiresAt) {
		expiresAt = absoluteExpiresAt
	}

	// The lock on the user waits for a running change of the password, the role or the
	// status. That change deletes the sessions afterwards, so none can slip through.
	result, err := db.Exec(`
		INSERT INTO sessions (session_id, user_id, username, role, ip_address, user_agent, expires_at, absolute_expires_at,
			sso_issuer, sso_session_id, sso_id_token)
		SELECT $1, id, username, role, $4, $5, $6, $7, NULLIF($8::text, ''), NULLIF($9::text, ''), NULLIF($10::text, '')
		FROM users
		WHERE id = $2 AND password_hash IS NOT DISTINCT FROM $3 AND is_active
		FOR SHARE`,
		hashedToken, userID, passwordHash, ipAddress, userAgent, expiresAt, absoluteExpiresAt,
		sso.Issuer, sso.SessionID, sso.IDToken,
	)
	if err != nil {
		return "", err
	}
	if created, err := result.RowsAffected(); err != nil || created == 0 {
		return "", cmp.Or(err, ErrInvalidCredentials)
	}
	return rawToken, nil
}

// GetAuthSessionByToken validates a raw token and returns the session
func GetAuthSessionByToken(rawToken string) (*AuthSession, error) {
	db := database.AppDB
	hashedToken := hashSessionToken(rawToken)

	s := &AuthSession{}
	var isActive bool
	var currentRole string
	err := db.QueryRow(`
		SELECT s.id, s.session_id, s.user_id, s.username, s.role, s.ip_address, s.user_agent,
		       s.created_at, s.expires_at, s.last_active_at,
		       u.is_active, u.role
		FROM sessions s
		JOIN users u ON u.id = s.user_id
		WHERE s.session_id = $1`,
		hashedToken,
	).Scan(&s.ID, &s.SessionID, &s.UserID, &s.Username, &s.Role,
		&s.IPAddress, &s.UserAgent, &s.CreatedAt, &s.ExpiresAt, &s.LastActiveAt,
		&isActive, &currentRole)

	if err == sql.ErrNoRows {
		return nil, ErrSessionNotFound
	}
	if err != nil {
		return nil, err
	}

	if time.Now().After(s.ExpiresAt) {
		return nil, ErrSessionExpired
	}

	if !isActive {
		// Destroy all sessions of the disabled user — instant revocation
		_, _ = db.Exec(`DELETE FROM sessions WHERE user_id = $1`, s.UserID)
		return nil, ErrUserInactive
	}

	// Keep the session's cached role in sync with the current role on the user row
	s.Role = currentRole

	return s, nil
}

// TouchAuthSession updates last_active_at and extends expiry, but never past
// the session's absolute_expires_at cap.
func TouchAuthSession(hashedSessionID string, expiry time.Duration) error {
	db := database.AppDB
	proposed := time.Now().Add(expiry)
	_, err := db.Exec(`
		UPDATE sessions
		SET last_active_at = NOW(),
		    expires_at = LEAST($1::timestamptz,
		                       COALESCE(absolute_expires_at, $1::timestamptz))
		WHERE session_id = $2`,
		proposed, hashedSessionID,
	)
	return err
}

// DeleteAuthSession removes a session by raw token. It returns its SessionID and the
// session at the SSO provider that it came from.
func DeleteAuthSession(rawToken string) (sessionID string, sso SSOSession, err error) {
	sessionID = hashSessionToken(rawToken)
	err = database.AppDB.QueryRow(`
		DELETE FROM sessions WHERE session_id = $1
		RETURNING COALESCE(sso_issuer, ''), COALESCE(sso_session_id, ''), COALESCE(sso_id_token, '')`,
		sessionID).Scan(&sso.Issuer, &sso.SessionID, &sso.IDToken)
	if errors.Is(err, sql.ErrNoRows) {
		err = nil
	}
	return sessionID, sso, err
}

// EndedSession is a session that the SSO provider ended.
type EndedSession struct {
	SessionID string
	UserID    int64
	Username  string
}

// DeleteSSOSessions removes the sessions that came from a session at the provider. Without
// a ssoSessionID it removes every session that the person opened with SSO. Give at least
// one of subject and ssoSessionID. A session that a password opened always stays.
func DeleteSSOSessions(issuer, subject, ssoSessionID string) ([]EndedSession, error) {
	rows, err := database.AppDB.Query(`
		DELETE FROM sessions s USING users u
		WHERE u.id = s.user_id AND s.sso_issuer = $1
			AND ($2::text = '' OR u.oauth_provider_id = $2)
			AND ($3::text = '' OR s.sso_session_id = $3)
		RETURNING s.session_id, s.user_id, s.username`, issuer, subject, ssoSessionID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var ended []EndedSession
	for rows.Next() {
		var session EndedSession
		if err := rows.Scan(&session.SessionID, &session.UserID, &session.Username); err != nil {
			return nil, err
		}
		ended = append(ended, session)
	}
	return ended, rows.Err()
}

// DeleteAllUserAuthSessions removes all sessions for a user (instant revocation)
func DeleteAllUserAuthSessions(userID int64) error {
	db := database.AppDB
	_, err := db.Exec(`DELETE FROM sessions WHERE user_id = $1`, userID)
	return err
}

// CleanupExpiredAuthSessions removes expired sessions
func CleanupExpiredAuthSessions() ([]string, error) {
	rows, err := database.AppDB.Query(`DELETE FROM sessions WHERE expires_at < NOW() RETURNING session_id`)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var deleted []string
	for rows.Next() {
		var sessionID string
		if err := rows.Scan(&sessionID); err != nil {
			return nil, err
		}
		deleted = append(deleted, sessionID)
	}
	return deleted, rows.Err()
}
