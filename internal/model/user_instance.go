// internal/model/user_instance.go
package model

import (
	"context"
	"database/sql"
	"errors"

	"charon/database"

	"github.com/lib/pq"
)

var (
	ErrNoPermission     = errors.New("user does not have permission for this instance")
	ErrInstanceNotFound = errors.New("instance not found")
)

// AssignInstanceToUser creates a user-instance relationship. It returns
// ErrUserNotFound or ErrInstanceNotFound when one of them does not exist.
func AssignInstanceToUser(userID int64, instanceID string, permission string) error {
	db := database.AppDB

	query := `
		INSERT INTO user_instances (user_id, instance_id, permission_level)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, instance_id) 
		DO UPDATE SET permission_level = $3
	`

	_, err := db.Exec(query, userID, instanceID, permission)
	if missing, ok := errors.AsType[*pq.Error](err); ok && missing.Code.Name() == "foreign_key_violation" {
		if missing.Constraint == "user_instances_user_id_fkey" {
			return ErrUserNotFound
		}
		return ErrInstanceNotFound
	}
	return err
}

// CheckUserInstancePermission checks if a user has permission for an instance
// Returns the permission level if user has access, error otherwise
func CheckUserInstancePermission(userID int64, instanceID string) (string, error) {
	db := database.AppDB

	query := `
		SELECT permission_level 
		FROM user_instances 
		WHERE user_id = $1 AND instance_id = $2
	`

	var permissionLevel string
	err := db.QueryRow(query, userID, instanceID).Scan(&permissionLevel)

	if err == sql.ErrNoRows {
		return "", ErrNoPermission
	}
	if err != nil {
		return "", err
	}

	return permissionLevel, nil
}

// HasInstanceAccess checks if a user has any access to an instance
func HasInstanceAccess(userID int, instanceID string) (bool, error) {
	_, err := CheckUserInstancePermission(int64(userID), instanceID)
	if err == ErrNoPermission {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return true, nil
}

// GetUserInstanceCircles returns distinct circles from instances the user has access to
func GetUserInstanceCircles(userID int64) ([]string, error) {
	db := database.AppDB

	query := `
		SELECT DISTINCT i.circle
		FROM user_instances ui
		JOIN instances i ON ui.instance_id = i.instance_id
		WHERE ui.user_id = $1 AND i.circle IS NOT NULL AND i.circle != ''
	`

	rows, err := db.Query(query, userID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var circles []string
	for rows.Next() {
		var circle string
		if err := rows.Scan(&circle); err != nil {
			return nil, err
		}
		circles = append(circles, circle)
	}

	return circles, rows.Err()
}

// ErrInstanceLimitReached is returned when a user has reached their instance creation limit.
var ErrInstanceLimitReached = errors.New("instance limit reached")

// CreateInstanceAtomic inserts an instance and assigns it to a user within a single
// transaction protected by a PostgreSQL advisory lock, preventing TOCTOU races on
// the per-user instance count limit.
func CreateInstanceAtomic(instance *Instance, userID int64, maxInstances int) error {
	db := database.AppDB
	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	// Acquire a per-user advisory lock for the duration of this transaction.
	// Concurrent requests for the same user serialize here.
	if _, err = tx.ExecContext(ctx, "SELECT pg_advisory_xact_lock($1)", userID); err != nil {
		return err
	}

	var count int
	if err = tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM user_instances WHERE user_id = $1", userID).Scan(&count); err != nil {
		return err
	}
	if count >= maxInstances {
		return ErrInstanceLimitReached
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO instances (instance_id, status, is_connected, created_at, session_data, circle, used, created_by)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		instance.InstanceID, instance.Status, instance.IsConnected, instance.CreatedAt,
		instance.SessionData, instance.Circle, true, instance.CreatedBy,
	)
	if err != nil {
		return err
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO user_instances (user_id, instance_id, permission_level)
		VALUES ($1, $2, $3)
		ON CONFLICT (user_id, instance_id) DO UPDATE SET permission_level = $3`,
		userID, instance.InstanceID, "access",
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}
