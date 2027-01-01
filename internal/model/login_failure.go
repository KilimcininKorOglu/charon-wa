package model

import (
	"fmt"

	"charon/database"
)

// maxFailuresPerClient wrong passwords lock an account for the client that sent
// them. maxFailuresPerAccount lock it for everybody, which limits an attacker with
// many addresses. A failure counts until 15 minutes after the last one of the client.
const (
	maxFailuresPerClient  = 5
	maxFailuresPerAccount = 50
)

// ReserveLoginAttempt counts an attempt as failed before its password is checked, and
// returns false when the account is locked for the client. Logins that arrive together
// therefore share the same attempts. Call ResetFailedLogin after a right password, and
// ReleaseLoginAttempt when no password was checked.
func ReserveLoginAttempt(userID int, client string) (bool, error) {
	tx, err := database.AppDB.Begin()
	if err != nil {
		return false, err
	}
	// After the commit this does nothing.
	defer func() { _ = tx.Rollback() }()

	// Parallel logins to the account wait here, so each one sees the count before it.
	if _, err := tx.Exec(`SELECT 1 FROM users WHERE id = $1 FOR UPDATE`, userID); err != nil {
		return false, fmt.Errorf("lock the user: %w", err)
	}
	var ofClient, ofAccount int
	err = tx.QueryRow(`
		SELECT COALESCE(SUM(failures) FILTER (WHERE client = $2), 0), COALESCE(SUM(failures), 0)
		FROM login_failures
		WHERE user_id = $1 AND expires_at > NOW()`, userID, client).Scan(&ofClient, &ofAccount)
	if err != nil {
		return false, fmt.Errorf("read the failed logins: %w", err)
	}
	if ofClient >= maxFailuresPerClient || ofAccount >= maxFailuresPerAccount {
		return false, nil
	}
	_, err = tx.Exec(`
		INSERT INTO login_failures (user_id, client, failures, expires_at)
		VALUES ($1, $2, 1, NOW() + INTERVAL '15 minutes')
		ON CONFLICT (user_id, client) DO UPDATE
		SET failures = CASE WHEN login_failures.expires_at > NOW() THEN login_failures.failures + 1 ELSE 1 END,
		    expires_at = EXCLUDED.expires_at`, userID, client)
	if err != nil {
		return false, fmt.Errorf("count the login: %w", err)
	}
	return true, tx.Commit()
}

// ReleaseLoginAttempt takes back an attempt that checked no password.
func ReleaseLoginAttempt(userID int, client string) error {
	_, err := database.AppDB.Exec(`
		UPDATE login_failures SET failures = failures - 1
		WHERE user_id = $1 AND client = $2 AND failures > 0`, userID, client)
	return err
}

// ResetFailedLogin forgets the failures of a client that gave the right password.
// Another client stays locked.
func ResetFailedLogin(userID int, client string) error {
	_, err := database.AppDB.Exec(`DELETE FROM login_failures WHERE user_id = $1 AND client = $2`, userID, client)
	return err
}

// CleanupLoginFailures deletes the entries that no longer count.
func CleanupLoginFailures() error {
	_, err := database.AppDB.Exec(`DELETE FROM login_failures WHERE expires_at <= NOW()`)
	return err
}
