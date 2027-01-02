package service

import (
	"context"
	"log"
	"os"
	"slices"
	"time"

	"charon/internal/model"
	"charon/internal/ws"
)

var sessionExpiry = 168 * time.Hour // 7 days default

// InitSessionConfig reads session configuration from environment. An invalid value
// keeps the default and is written to the log.
func InitSessionConfig() {
	text := os.Getenv("SESSION_EXPIRY")
	if text == "" {
		return
	}
	expiry, err := time.ParseDuration(text)
	if err != nil || expiry <= 0 {
		// The value comes from the environment of the operator.
		// #nosec G706
		log.Printf("Warning: SESSION_EXPIRY=%q is not a valid time. Write hours or minutes, such as 24h or 90m. The default %v is used", text, sessionExpiry)
		return
	}
	sessionExpiry = expiry
}

// CreateUserSession creates a new session for a user whose login was checked. It
// returns model.ErrInvalidCredentials when the password changed since then.
func CreateUserSession(user *model.User, ipAddress, userAgent string) (string, error) {
	return model.CreateAuthSession(user.ID, user.PasswordHash, ipAddress, userAgent, sessionExpiry, model.SSOSession{})
}

// CreateSSOSession is CreateUserSession for a login with SSO. The session then ends
// together with the one at the provider.
func CreateSSOSession(user *model.User, sso model.SSOSession, ipAddress, userAgent string) (string, error) {
	return model.CreateAuthSession(user.ID, user.PasswordHash, ipAddress, userAgent, sessionExpiry, sso)
}

// ValidateSession validates a raw session token
func ValidateSession(rawToken string) (*model.AuthSession, error) {
	return model.GetAuthSessionByToken(rawToken)
}

// CloseSockets closes the open WebSockets that match. Call it after a login or
// an access right was revoked.
func CloseSockets(match func(*ws.Client) bool) {
	if Realtime != nil {
		Realtime.Disconnect(match)
	}
}

// DestroySession removes a single session and closes its WebSockets. It returns the
// session at the SSO provider that it came from.
func DestroySession(rawToken string) (model.SSOSession, error) {
	sessionID, sso, err := model.DeleteAuthSession(rawToken)
	CloseSockets(func(client *ws.Client) bool { return client.SessionID == sessionID })
	return sso, err
}

// ChangePassword stores a new password and ends every session of the user. When one
// of them fails, neither happens.
func ChangePassword(userID int64, passwordHash string) error {
	if err := model.UpdateUserPassword(userID, passwordHash); err != nil {
		return err
	}
	closeUserSockets(userID)
	return nil
}

// closeUserSockets closes every WebSocket of the user, also one that an API key opened.
func closeUserSockets(userID int64) {
	CloseSockets(func(client *ws.Client) bool { return int64(client.UserID) == userID })
}

// DestroyAllUserSessions removes all sessions for a user and closes every
// WebSocket of the user, also one that an API key opened
func DestroyAllUserSessions(userID int64) error {
	err := model.DeleteAllUserAuthSessions(userID)
	closeUserSockets(userID)
	return err
}

// sessionCleanupInterval controls how often expired sessions are deleted. An open
// WebSocket outlives its session by at most this time.
const sessionCleanupInterval = time.Minute

// StartSessionCleanup launches a background goroutine that deletes expired
// sessions now and then once per interval. Call it once at startup, after the
// schema exists.
func StartSessionCleanup() {
	go runSessionCleanup(context.Background(), sessionCleanupInterval)
	log.Printf("🧹 Session cleanup started (interval: %v)", sessionCleanupInterval)
}

// runSessionCleanup deletes expired sessions and closes their WebSockets until ctx is
// cancelled, because a WebSocket checks its login only when it opens. A failed
// run is logged and the next one tries again.
func runSessionCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		deleted, err := model.CleanupExpiredAuthSessions()
		if err != nil {
			log.Printf("Failed to delete expired sessions: %v", err)
		} else if len(deleted) > 0 {
			CloseSockets(func(client *ws.Client) bool { return slices.Contains(deleted, client.SessionID) })
			log.Printf("Deleted %d expired sessions", len(deleted))
		}
		if err := model.CleanupLoginFailures(); err != nil {
			log.Printf("Failed to delete old login failures: %v", err)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// GetSessionExpiry returns the configured session expiry duration
func GetSessionExpiry() time.Duration {
	return sessionExpiry
}
