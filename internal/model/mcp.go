package model

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"charon/database"
)

// KeyMCPConfig is the key of MCPConfig in system_settings.
const KeyMCPConfig = "mcp_config"

// MCPConfig switches the two MCP servers. Both are off until an admin switches them on.
type MCPConfig struct {
	UserEnabled  bool `json:"user_enabled"`
	AdminEnabled bool `json:"admin_enabled"`
}

// GetMCPConfig reads the switches. Every request reads them, so a change holds at once.
func GetMCPConfig() (*MCPConfig, error) {
	var value json.RawMessage
	cfg := &MCPConfig{}
	err := database.AppDB.QueryRow(`SELECT value FROM system_settings WHERE key = $1`, KeyMCPConfig).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return nil, fmt.Errorf("failed to get the MCP settings: %w", err)
	}
	if err := json.Unmarshal(value, cfg); err != nil {
		return nil, fmt.Errorf("failed to unmarshal the MCP settings: %w", err)
	}
	return cfg, nil
}

// ChangeMCPConfig applies change to the stored switches and returns the result.
func ChangeMCPConfig(change func(*MCPConfig) error) (*MCPConfig, error) {
	return changeSetting(KeyMCPConfig, change)
}
