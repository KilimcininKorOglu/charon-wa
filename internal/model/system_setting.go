// internal/model/system_setting.go
package model

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"charon/database"
)

type SystemIdentity struct {
	LogoURL            string `json:"logo_url"`
	IcoURL             string `json:"ico_url"`
	SecondLogoURL      string `json:"second_logo_url"`
	CompanyName        string `json:"company_name"`
	CompanyShortName   string `json:"company_short_name"`
	CompanyDescription string `json:"company_description"`
	CompanyAddress     string `json:"company_address"`
	CompanyPhone       string `json:"company_phone"`
	CompanyEmail       string `json:"company_email"`
	CompanyWebsite     string `json:"company_website"`
}

// PhoneConfig is the deployment-wide phone number configuration an admin edits.
// It is what the parser uses, on both binaries.
type PhoneConfig struct {
	// DefaultRegion is an ISO 3166-1 alpha-2 code, or empty to require a
	// leading "+" on every number.
	DefaultRegion string `json:"default_region"`
}

const (
	KeySystemIdentity = "system_identity"
	KeyPhoneConfig    = "phone_config"
)

// GetPhoneConfig reads the stored phone configuration. A missing row is not an
// error: it means no admin has set one, and the caller keeps the value it
// loaded from the environment.
func GetPhoneConfig() (*PhoneConfig, bool, error) {
	var value json.RawMessage

	err := database.AppDB.QueryRow("SELECT value FROM system_settings WHERE key = $1", KeyPhoneConfig).Scan(&value)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return &PhoneConfig{}, false, nil
		}
		return nil, false, fmt.Errorf("failed to get phone config: %w", err)
	}

	var cfg PhoneConfig
	if err := json.Unmarshal(value, &cfg); err != nil {
		return nil, false, fmt.Errorf("failed to unmarshal phone config: %w", err)
	}

	return &cfg, true, nil
}

// UpdatePhoneConfig stores the deployment-wide phone configuration.
func UpdatePhoneConfig(cfg *PhoneConfig) error {
	newValue, err := json.Marshal(cfg)
	if err != nil {
		return fmt.Errorf("failed to marshal phone config: %w", err)
	}

	_, err = database.AppDB.Exec(`
		INSERT INTO system_settings (key, value, updated_at)
		VALUES ($1, $2, NOW())
		ON CONFLICT (key) DO UPDATE
		SET value = EXCLUDED.value, updated_at = NOW()
	`, KeyPhoneConfig, newValue)
	if err != nil {
		return fmt.Errorf("failed to save phone config: %w", err)
	}

	return nil
}

// GetSystemIdentity retrieves the global identity images
func GetSystemIdentity() (*SystemIdentity, error) {
	db := database.AppDB
	var value json.RawMessage

	err := db.QueryRow("SELECT value FROM system_settings WHERE key = $1", KeySystemIdentity).Scan(&value)
	if err != nil {
		if err == sql.ErrNoRows {
			// Return default empty identity if not found
			return &SystemIdentity{}, nil
		}
		return nil, fmt.Errorf("failed to get system identity: %w", err)
	}

	var identity SystemIdentity
	if err := json.Unmarshal(value, &identity); err != nil {
		return nil, fmt.Errorf("failed to unmarshal system identity: %w", err)
	}

	return &identity, nil
}

// ChangeSystemIdentity applies change to the stored identity and returns the result. The
// whole identity is one value, so the row stays locked between the read and the write.
// An error of change stores nothing and is returned as it is.
func ChangeSystemIdentity(change func(*SystemIdentity) error) (*SystemIdentity, error) {
	return changeSetting(KeySystemIdentity, change)
}

// changeSetting applies change to the stored value of a key and returns the result. The
// row stays locked between the read and the write. An error of change stores nothing and
// is returned as it is.
func changeSetting[T any](key string, change func(*T) error) (*T, error) {
	tx, err := database.AppDB.Begin()
	if err != nil {
		return nil, fmt.Errorf("failed to begin transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	// Without a row there is nothing to lock.
	if _, err := tx.Exec(`INSERT INTO system_settings (key, value, updated_at) VALUES ($1, '{}', NOW())
		ON CONFLICT (key) DO NOTHING`, key); err != nil {
		return nil, fmt.Errorf("failed to create %s: %w", key, err)
	}
	var value json.RawMessage
	if err := tx.QueryRow(`SELECT value FROM system_settings WHERE key = $1 FOR UPDATE`, key).Scan(&value); err != nil {
		return nil, fmt.Errorf("failed to get %s: %w", key, err)
	}
	var setting T
	if err := json.Unmarshal(value, &setting); err != nil {
		return nil, fmt.Errorf("failed to unmarshal %s: %w", key, err)
	}

	if err := change(&setting); err != nil {
		return nil, err
	}

	newValue, err := json.Marshal(setting)
	if err != nil {
		return nil, fmt.Errorf("failed to marshal %s: %w", key, err)
	}
	if _, err := tx.Exec(`UPDATE system_settings SET value = $2, updated_at = NOW() WHERE key = $1`, key, newValue); err != nil {
		return nil, fmt.Errorf("failed to save %s: %w", key, err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("failed to commit %s: %w", key, err)
	}
	return &setting, nil
}
