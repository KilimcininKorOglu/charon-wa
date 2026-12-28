package service

import (
	"context"
	"log"
	"os"
	"time"

	"charon/internal/model"
)

var sessionExpiry = 168 * time.Hour // 7 days default

// InitSessionConfig reads session configuration from environment
func InitSessionConfig() {
	if v := os.Getenv("SESSION_EXPIRY"); v != "" {
		if d, err := time.ParseDuration(v); err == nil {
			sessionExpiry = d
		}
	}
}

// CreateUserSession creates a new session for a user
func CreateUserSession(user *model.User, ipAddress, userAgent string) (string, error) {
	return model.CreateAuthSession(user.ID, user.Username, user.Role, ipAddress, userAgent, sessionExpiry)
}

// ValidateSession validates a raw session token
func ValidateSession(rawToken string) (*model.AuthSession, error) {
	return model.GetAuthSessionByToken(rawToken)
}

// DestroySession removes a single session
func DestroySession(rawToken string) error {
	return model.DeleteAuthSession(rawToken)
}

// DestroyAllUserSessions removes all sessions for a user
func DestroyAllUserSessions(userID int64) error {
	return model.DeleteAllUserAuthSessions(userID)
}

// sessionCleanupInterval controls how often expired sessions are deleted.
const sessionCleanupInterval = time.Hour

// StartSessionCleanup launches a background goroutine that deletes expired
// sessions now and then once per interval. Call it once at startup, after the
// schema exists.
func StartSessionCleanup() {
	go runSessionCleanup(context.Background(), sessionCleanupInterval)
	log.Printf("🧹 Session cleanup started (interval: %v)", sessionCleanupInterval)
}

// runSessionCleanup deletes expired sessions until ctx is cancelled. A failed
// run is logged and the next one tries again.
func runSessionCleanup(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		deleted, err := model.CleanupExpiredAuthSessions()
		if err != nil {
			log.Printf("Failed to delete expired sessions: %v", err)
		} else if deleted > 0 {
			log.Printf("Deleted %d expired sessions", deleted)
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
