package handler

import (
	"net/http"

	"charon/config"
	"charon/internal/mcpserver"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

func mcpConfigResponse(cfg *model.MCPConfig) map[string]any {
	return map[string]any{
		"user_enabled":  cfg.UserEnabled,
		"admin_enabled": cfg.AdminEnabled,
		"user_url":      config.PublicURL + mcpserver.UserPath,
		"admin_url":     config.PublicURL + mcpserver.AdminPath,
	}
}

// GetMCPConfigHandler returns the switches and the addresses of the MCP servers. Every user
// needs the address for the own AI application.
// GET /api/system/mcp
func GetMCPConfigHandler(c echo.Context) error {
	cfg, err := model.GetMCPConfig()
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the MCP settings", "DB_ERROR", err.Error())
	}
	return SuccessResponse(c, http.StatusOK, "MCP settings retrieved", mcpConfigResponse(cfg))
}

// UpdateMCPConfigHandler changes the given switches.
// POST /api/system/mcp
func UpdateMCPConfigHandler(c echo.Context) error {
	var req struct {
		UserEnabled  *bool `json:"user_enabled"`
		AdminEnabled *bool `json:"admin_enabled"`
	}
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "INVALID_REQUEST", err.Error())
	}

	cfg, err := model.ChangeMCPConfig(func(stored *model.MCPConfig) error {
		stored.UserEnabled = valueOr(req.UserEnabled, stored.UserEnabled)
		stored.AdminEnabled = valueOr(req.AdminEnabled, stored.AdminEnabled)
		return nil
	})
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to save the MCP settings", "DB_ERROR", err.Error())
	}

	writeAudit(c, auditEvent{"system.mcp_update", "system", "mcp", map[string]any{
		"user_enabled": cfg.UserEnabled, "admin_enabled": cfg.AdminEnabled,
	}})
	return SuccessResponse(c, http.StatusOK, "MCP settings updated", mcpConfigResponse(cfg))
}

// RequireMCPServer refuses the requests to an MCP server that is switched off.
func RequireMCPServer(enabled func(*model.MCPConfig) bool) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			cfg, err := model.GetMCPConfig()
			if err != nil {
				return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the MCP settings", "DB_ERROR", err.Error())
			}
			if !enabled(cfg) {
				return ErrorResponse(c, http.StatusForbidden, "This MCP server is off. An admin can switch it on in the web UI", "MCP_DISABLED", "")
			}
			return next(c)
		}
	}
}
