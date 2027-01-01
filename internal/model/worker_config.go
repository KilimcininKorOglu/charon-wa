package model

import (
	"charon/database"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/lib/pq"
)

// ErrWorkerConfigLimitReached is returned when a user has as many worker configs
// as allowed.
var ErrWorkerConfigLimitReached = errors.New("worker config limit reached")

// ErrWorkerNameTaken is returned when the user has another config with the name.
var ErrWorkerNameTaken = errors.New("worker name is in use")

// asNameConflict turns the refusal of a second config with the same name into
// ErrWorkerNameTaken.
func asNameConflict(err error) error {
	if conflict, ok := errors.AsType[*pq.Error](err); ok && conflict.Constraint == "unique_user_worker" {
		return ErrWorkerNameTaken
	}
	return err
}

// WorkerConfig represents a configuration for worker blast outbox processing
type WorkerConfig struct {
	ID                 int       `json:"id"`
	UserID             int       `json:"user_id"`
	WorkerName         string    `json:"worker_name"`
	Circle             string    `json:"circle"`
	Application        string    `json:"application"`
	MessageType        string    `json:"message_type"` // "direct" or "group"
	IntervalSeconds    int       `json:"interval_seconds"`
	IntervalMaxSeconds int       `json:"interval_max_seconds"`
	Enabled            bool      `json:"enabled"`
	AllowMedia         bool      `json:"allow_media"`
	WebhookURL         string    `json:"webhook_url"` // empty when no callback is sent
	WebhookSecret      string    `json:"-"`           // never leaves the server
	CreatedAt          time.Time `json:"created_at"`
	UpdatedAt          time.Time `json:"updated_at"`
}

// GetWorkerConfigs retrieves worker configs based on user permissions
func GetWorkerConfigs(ctx context.Context, userID int, isAdmin bool) ([]WorkerConfig, error) {
	var query string
	var args []any

	if isAdmin {
		query = `
			SELECT id, user_id, worker_name, circle, application, message_type, 
			       interval_seconds, interval_max_seconds, enabled, allow_media,
			       COALESCE(webhook_url, ''), COALESCE(webhook_secret, ''), created_at, updated_at
			FROM outbox_worker_config
			ORDER BY created_at DESC
		`
	} else {
		query = `
			SELECT id, user_id, worker_name, circle, application, message_type,
			       interval_seconds, interval_max_seconds, enabled, allow_media,
			       COALESCE(webhook_url, ''), COALESCE(webhook_secret, ''), created_at, updated_at
			FROM outbox_worker_config
			WHERE user_id = $1
			ORDER BY created_at DESC
		`
		args = append(args, userID)
	}

	rows, err := database.AppDB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var configs []WorkerConfig
	for rows.Next() {
		var config WorkerConfig
		err := rows.Scan(
			&config.ID,
			&config.UserID,
			&config.WorkerName,
			&config.Circle,
			&config.Application,
			&config.MessageType,
			&config.IntervalSeconds,
			&config.IntervalMaxSeconds,
			&config.Enabled,
			&config.AllowMedia,
			&config.WebhookURL,
			&config.WebhookSecret,
			&config.CreatedAt,
			&config.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}

	return configs, rows.Err()
}

// GetWorkerConfigByID retrieves a single worker config by ID
func GetWorkerConfigByID(ctx context.Context, id int) (*WorkerConfig, error) {
	query := `
		SELECT id, user_id, worker_name, circle, application, message_type,
		       interval_seconds, interval_max_seconds, enabled, allow_media,
			       COALESCE(webhook_url, ''), COALESCE(webhook_secret, ''), created_at, updated_at
		FROM outbox_worker_config
		WHERE id = $1
	`

	var config WorkerConfig
	err := database.AppDB.QueryRowContext(ctx, query, id).Scan(
		&config.ID,
		&config.UserID,
		&config.WorkerName,
		&config.Circle,
		&config.Application,
		&config.MessageType,
		&config.IntervalSeconds,
		&config.IntervalMaxSeconds,
		&config.Enabled,
		&config.AllowMedia,
		&config.WebhookURL,
		&config.WebhookSecret,
		&config.CreatedAt,
		&config.UpdatedAt,
	)

	if err == sql.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	return &config, nil
}

// CreateWorkerConfig creates a new worker configuration. maxConfigs limits the
// configs of its owner, and 0 is no limit.
func CreateWorkerConfig(ctx context.Context, config *WorkerConfig, maxConfigs int) error {
	tx, err := database.AppDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if maxConfigs > 0 {
		// Requests of one user wait here for each other, so they cannot pass the
		// limit together.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock($1)`, config.UserID); err != nil {
			return err
		}
		var count int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbox_worker_config WHERE user_id = $1`, config.UserID).Scan(&count); err != nil {
			return err
		}
		if count >= maxConfigs {
			return ErrWorkerConfigLimitReached
		}
	}

	query := `
		INSERT INTO outbox_worker_config 
		(user_id, worker_name, circle, application, message_type, interval_seconds, interval_max_seconds, enabled, allow_media, webhook_url, webhook_secret)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, NULLIF($10, ''), NULLIF($11, ''))
		RETURNING id
	`

	err = tx.QueryRowContext(
		ctx,
		query,
		config.UserID,
		config.WorkerName,
		config.Circle,
		config.Application,
		config.MessageType,
		config.IntervalSeconds,
		config.IntervalMaxSeconds,
		config.Enabled,
		config.AllowMedia,
		config.WebhookURL,
		config.WebhookSecret,
	).Scan(&config.ID)
	if err != nil {
		return asNameConflict(err)
	}
	return tx.Commit()
}

// UpdateWorkerConfig updates an existing worker configuration
func UpdateWorkerConfig(ctx context.Context, config *WorkerConfig) error {
	query := `
		UPDATE outbox_worker_config
		SET worker_name = $1, circle = $2, application = $3, message_type = $4,
		    interval_seconds = $5, interval_max_seconds = $6, enabled = $7, allow_media = $8,
		    webhook_url = NULLIF($9, ''), webhook_secret = NULLIF($10, ''), updated_at = NOW()
		WHERE id = $11
	`

	_, err := database.AppDB.ExecContext(
		ctx,
		query,
		config.WorkerName,
		config.Circle,
		config.Application,
		config.MessageType,
		config.IntervalSeconds,
		config.IntervalMaxSeconds,
		config.Enabled,
		config.AllowMedia,
		config.WebhookURL,
		config.WebhookSecret,
		config.ID,
	)

	return asNameConflict(err)
}

// DeleteWorkerConfig deletes a worker configuration
func DeleteWorkerConfig(ctx context.Context, id int) error {
	query := `DELETE FROM outbox_worker_config WHERE id = $1`
	_, err := database.AppDB.ExecContext(ctx, query, id)
	return err
}

// ToggleWorkerConfig toggles the enabled status of a worker configuration
func ToggleWorkerConfig(ctx context.Context, id int) error {
	query := `
		UPDATE outbox_worker_config
		SET enabled = NOT enabled, updated_at = NOW()
		WHERE id = $1
	`
	_, err := database.AppDB.ExecContext(ctx, query, id)
	return err
}

// GetEnabledConfigs retrieves all enabled worker configurations
func GetEnabledConfigs(ctx context.Context) ([]WorkerConfig, error) {
	query := `
		SELECT id, user_id, worker_name, circle, application, message_type,
		       interval_seconds, interval_max_seconds, enabled, allow_media,
			       COALESCE(webhook_url, ''), COALESCE(webhook_secret, ''), created_at, updated_at
		FROM outbox_worker_config
		WHERE enabled = true
		ORDER BY id ASC
	`

	rows, err := database.AppDB.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var configs []WorkerConfig
	for rows.Next() {
		var config WorkerConfig
		err := rows.Scan(
			&config.ID,
			&config.UserID,
			&config.WorkerName,
			&config.Circle,
			&config.Application,
			&config.MessageType,
			&config.IntervalSeconds,
			&config.IntervalMaxSeconds,
			&config.Enabled,
			&config.AllowMedia,
			&config.WebhookURL,
			&config.WebhookSecret,
			&config.CreatedAt,
			&config.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}
		configs = append(configs, config)
	}

	return configs, rows.Err()
}

// GetAvailableCircles returns the circles of the instances assigned to the user.
// This holds for an admin too, because the worker sends only from these instances.
func GetAvailableCircles(ctx context.Context, userID int64) ([]string, error) {
	rows, err := database.AppDB.QueryContext(ctx, `
		SELECT DISTINCT i.circle
		FROM instances i
		JOIN user_instances ui ON ui.instance_id = i.instance_id
		WHERE ui.user_id = $1 AND i.used = true AND i.circle IS NOT NULL AND i.circle != ''
		ORDER BY i.circle`, userID)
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

// GetAvailableApplications retrieves distinct applications available to the caller.
// Admins see the union of application names referenced anywhere in the outbox or worker configs.
// Regular users see only the application names they themselves have already configured as
// worker targets — this avoids probing other tenants' outbox rows for enumeration.
func GetAvailableApplications(ctx context.Context, userID int64, isAdmin bool) ([]string, error) {
	if userID <= 0 {
		return nil, fmt.Errorf("invalid user id")
	}

	var query string
	var args []any

	// The executor follows the table: `outbox` lives in the outbox database,
	// `outbox_worker_config` lives in the app database. They are the same
	// handle only while OUTBOX_DATABASE_URL falls back to APP_DATABASE_URL.
	db := database.OutboxDB

	if isAdmin {
		query = `
			SELECT DISTINCT application
			FROM outbox
			WHERE application IS NOT NULL AND application != ''
			ORDER BY application`
	} else {
		query = `
			SELECT DISTINCT TRIM(unnest(string_to_array(application, ','))) AS application
			FROM outbox_worker_config
			WHERE user_id = $1 AND application IS NOT NULL AND application != ''
			ORDER BY application`
		args = append(args, userID)
		db = database.AppDB
	}

	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var applications []string
	for rows.Next() {
		var app string
		if err := rows.Scan(&app); err != nil {
			return nil, err
		}
		applications = append(applications, app)
	}

	return applications, rows.Err()
}
