package handler

import (
	"cmp"
	"errors"
	"net/http"
	"strconv"

	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

type createAPIKeyRequest struct {
	Name        string `json:"name"`
	Application string `json:"application"`
}

// CreateAPIKey generates a new API key for the authenticated user
func CreateAPIKey(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	var req createAPIKeyRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if req.Name == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Name is required", "VALIDATION_ERROR", "")
	}

	application, problem := applicationName(req.Application)
	problem = cmp.Or(problem, tooLong(textField{"name", req.Name, 100}, textField{"application", application, 100}))
	if problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	rawKey, key, err := model.CreateAPIKey(c.Request().Context(), int(claims.UserID), req.Name, application)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to create API key", "INTERNAL_ERROR", err.Error())
	}

	writeAudit(c, auditEvent{"api_key.create", "api_key", strconv.Itoa(key.ID), map[string]any{"name": key.Name, "key_prefix": key.KeyPrefix}})

	return SuccessResponse(c, http.StatusCreated, "API key created. Save this key — it won't be shown again.", map[string]any{
		"id":          key.ID,
		"key":         rawKey,
		"key_prefix":  key.KeyPrefix,
		"name":        key.Name,
		"application": key.Application,
		"created_at":  key.CreatedAt,
	})
}

// ListAPIKeys returns all API keys for the authenticated user
func ListAPIKeys(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	keys, err := model.ListAPIKeys(c.Request().Context(), int(claims.UserID))
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to list API keys", "INTERNAL_ERROR", err.Error())
	}

	if keys == nil {
		keys = []model.APIKey{}
	}

	return SuccessResponse(c, http.StatusOK, "API keys retrieved", keys)
}

// DeleteAPIKey removes an API key
func DeleteAPIKey(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid key ID", "BAD_REQUEST", "")
	}

	err = model.DeleteAPIKey(c.Request().Context(), id, int(claims.UserID))
	if errors.Is(err, model.ErrAPIKeyNotFound) {
		return ErrorResponse(c, http.StatusNotFound, "API key not found", "NOT_FOUND", "")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to delete the API key", "INTERNAL_ERROR", err.Error())
	}
	service.CloseSockets(func(client *ws.Client) bool { return client.APIKeyID == id })
	writeAudit(c, auditEvent{"api_key.delete", "api_key", strconv.Itoa(id), nil})

	return SuccessResponse(c, http.StatusOK, "API key deleted", nil)
}
