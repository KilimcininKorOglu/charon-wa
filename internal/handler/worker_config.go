package handler

import (
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"

	"github.com/labstack/echo/v4"
)

type WorkerConfigRequest struct {
	WorkerName         string `json:"worker_name"`
	Circle             string `json:"circle"`
	Application        string `json:"application"`
	MessageType        string `json:"message_type"`
	IntervalMinSeconds int    `json:"interval_min_seconds"`
	IntervalSeconds    int    `json:"interval_seconds"` // Alias for backward compatibility
	IntervalMaxSeconds int    `json:"interval_max_seconds"`
	Enabled            *bool  `json:"enabled"`
	WebhookURL         string `json:"webhook_url"`
	AllowMedia         *bool  `json:"allow_media"`

	// WebhookSecret is never returned, so a client cannot send the stored one
	// back. An update that omits it keeps it, and an empty text removes it.
	WebhookSecret *string `json:"webhook_secret"`

	UserID int `json:"user_id"` // Used for admin override
}

// getClaims is a helper to get user claims from context
func getClaims(c echo.Context) *service.Claims {
	claims, ok := c.Get("user_claims").(*service.Claims)
	if !ok {
		return nil
	}
	return claims
}

// GetWorkerConfigs retrieves blast outbox configurations based on user permissions
func GetWorkerConfigs(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	isAdmin := claims.Role == "admin"
	configs, err := model.GetWorkerConfigs(c.Request().Context(), int(claims.UserID), isAdmin)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to retrieve worker configs", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Worker configs retrieved successfully", configs)
}

// GetWorkerConfig retrieves a single worker configuration by ID
func GetWorkerConfig(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid config ID", "BAD_REQUEST", "")
	}

	config, err := model.GetWorkerConfigByID(c.Request().Context(), id)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to retrieve worker config", "INTERNAL_ERROR", err.Error())
	}

	if config == nil {
		return ErrorResponse(c, http.StatusNotFound, "Worker config not found", "NOT_FOUND", "")
	}

	// Authorization: user can only view own configs, admin can view all
	isAdmin := claims.Role == "admin"
	if !isAdmin && config.UserID != int(claims.UserID) {
		return ErrorResponse(c, http.StatusForbidden, "Access denied", "FORBIDDEN", "")
	}

	return SuccessResponse(c, http.StatusOK, "Worker config retrieved successfully", config)
}

// bindWorkerConfigRequest reads the request body, checks the required fields
// and the caller's circle access, and applies the request defaults in place.
// The second result is a written ErrorResponse for the caller to propagate.
func bindWorkerConfigRequest(c echo.Context, claims *service.Claims, isAdmin bool) (*WorkerConfigRequest, error) {
	var req WorkerConfigRequest
	if err := c.Bind(&req); err != nil {
		return nil, ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if req.WorkerName == "" || req.Circle == "" || req.Application == "" {
		return nil, ErrorResponse(c, http.StatusBadRequest, "worker_name, circle, and application are required", "VALIDATION_ERROR", "")
	}

	applyWorkerConfigDefaults(&req)
	if problem := workerConfigProblem(&req); problem != "" {
		return nil, ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	if errResp := checkCircleAccess(c, claims, isAdmin, req.Circle); errResp != nil {
		return nil, errResp
	}

	if req.WebhookURL != "" {
		if err := helper.ValidateExternalURL(req.WebhookURL); err != nil {
			return nil, ErrorResponse(c, http.StatusBadRequest, "Invalid webhook URL", "INVALID_URL", err.Error())
		}
	}

	return &req, nil
}

// workerConfigProblem names the first field with a value that cannot be stored, or
// returns an empty text.
func workerConfigProblem(req *WorkerConfigRequest) string {
	// The worker ignores such a maximum, and the user would not see that the pauses are
	// all equal. 0 stands for no maximum.
	if req.IntervalMaxSeconds != 0 && req.IntervalMaxSeconds < req.IntervalMinSeconds {
		return "The maximum interval must not be below the minimum interval"
	}
	return tooLong(
		textField{"worker_name", req.WorkerName, 100},
		textField{"circle", req.Circle, maxCircle},
		textField{"webhook_url", req.WebhookURL, 255},
		optionalField("webhook_secret", req.WebhookSecret, 255),
	)
}

// checkCircleAccess confirms a non-admin caller owns an instance in the circle.
// The result is a written ErrorResponse, or nil when access is allowed.
func checkCircleAccess(c echo.Context, claims *service.Claims, isAdmin bool, circle string) error {
	if isAdmin {
		return nil
	}

	allowedCircles, err := model.GetUserInstanceCircles(claims.UserID)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to verify circle access", "INTERNAL_ERROR", err.Error())
	}
	if !slices.Contains(allowedCircles, circle) {
		return ErrorResponse(c, http.StatusForbidden, "You don't have access to instances in this circle", "FORBIDDEN", "")
	}
	return nil
}

// applyWorkerConfigDefaults fills in the message type and interval floor.
// interval_seconds is the legacy name for the minimum interval.
func applyWorkerConfigDefaults(req *WorkerConfigRequest) {
	if req.MessageType != "direct" && req.MessageType != "group" {
		req.MessageType = "direct" // Default
	}
	if req.IntervalMinSeconds < 1 && req.IntervalSeconds > 0 {
		req.IntervalMinSeconds = req.IntervalSeconds
	}
	if req.IntervalMinSeconds < 1 {
		req.IntervalMinSeconds = 10 // Default
	}
}

// applyWorkerConfigRequest copies the fields that every request names onto a config.
// Enabled, AllowMedia and WebhookSecret are optional and left to the caller.
func applyWorkerConfigRequest(config *model.WorkerConfig, req *WorkerConfigRequest) {
	config.WorkerName = req.WorkerName
	config.Circle = req.Circle
	config.Application = req.Application
	config.MessageType = req.MessageType
	config.IntervalSeconds = req.IntervalMinSeconds
	config.IntervalMaxSeconds = req.IntervalMaxSeconds
	config.WebhookURL = req.WebhookURL
}

// valueOr returns the value, or fallback when the request omits it.
func valueOr[T any](value *T, fallback T) T {
	if value == nil {
		return fallback
	}
	return *value
}

// loadOwnedWorkerConfig reads the config named by the :id path param and checks
// the caller may act on it. A user reaches only their own configs; an admin
// reaches all. The second result is a written ErrorResponse.
func loadOwnedWorkerConfig(c echo.Context, claims *service.Claims, isAdmin bool) (*model.WorkerConfig, error) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil {
		return nil, ErrorResponse(c, http.StatusBadRequest, "Invalid config ID", "BAD_REQUEST", "")
	}

	existingConfig, err := model.GetWorkerConfigByID(c.Request().Context(), id)
	if err != nil {
		return nil, ErrorResponse(c, http.StatusInternalServerError, "Failed to retrieve worker config", "INTERNAL_ERROR", err.Error())
	}
	if existingConfig == nil {
		return nil, ErrorResponse(c, http.StatusNotFound, "Worker config not found", "NOT_FOUND", "")
	}
	if !isAdmin && existingConfig.UserID != int(claims.UserID) {
		return nil, ErrorResponse(c, http.StatusForbidden, "Access denied", "FORBIDDEN", "")
	}

	return existingConfig, nil
}

// maxWorkerConfigs limits the configs of a user. Each enabled one runs a loop in the
// worker, which all users share.
const maxWorkerConfigs = 50

// workerConfigError answers a config that was not stored.
func workerConfigError(c echo.Context, err error, message string) error {
	switch {
	case errors.Is(err, model.ErrWorkerConfigLimitReached):
		return ErrorResponse(c, http.StatusTooManyRequests, fmt.Sprintf("You can have at most %d worker configs", maxWorkerConfigs), "WORKER_CONFIG_LIMIT", "")
	case errors.Is(err, model.ErrWorkerConfigNotFound):
		return ErrorResponse(c, http.StatusNotFound, "Worker config not found", "NOT_FOUND", "")
	case errors.Is(err, model.ErrWorkerNameTaken):
		return ErrorResponse(c, http.StatusConflict, "Another worker config has this name", "WORKER_NAME_TAKEN", "")
	default:
		return ErrorResponse(c, http.StatusInternalServerError, message, "INTERNAL_ERROR", err.Error())
	}
}

// CreateWorkerConfig creates a new worker configuration
func CreateWorkerConfig(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}
	isAdmin := claims.Role == "admin"

	req, errResp := bindWorkerConfigRequest(c, claims, isAdmin)
	if errResp != nil {
		return errResp
	}

	config := model.WorkerConfig{
		Enabled:       valueOr(req.Enabled, true),
		AllowMedia:    valueOr(req.AllowMedia, false),
		WebhookSecret: valueOr(req.WebhookSecret, ""),
	}
	applyWorkerConfigRequest(&config, req)

	// Set user_id from authenticated user (admin can override)
	config.UserID = int(claims.UserID)
	if isAdmin && req.UserID != 0 {
		config.UserID = req.UserID
	}

	maxConfigs := maxWorkerConfigs
	if isAdmin {
		maxConfigs = 0 // no limit, as for instances
	}
	err := model.CreateWorkerConfig(c.Request().Context(), &config, maxConfigs)
	if err != nil {
		return workerConfigError(c, err, "Failed to create worker config")
	}

	return SuccessResponse(c, http.StatusCreated, "Worker config created successfully", config)
}

// UpdateWorkerConfig updates an existing worker configuration
func UpdateWorkerConfig(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}
	isAdmin := claims.Role == "admin"

	existingConfig, errResp := loadOwnedWorkerConfig(c, claims, isAdmin)
	if errResp != nil {
		return errResp
	}

	req, errResp := bindWorkerConfigRequest(c, claims, isAdmin)
	if errResp != nil {
		return errResp
	}

	// The stored config was read before the body, so its optional fields can be old.
	config := *existingConfig
	applyWorkerConfigRequest(&config, req)
	options := model.WorkerConfigOptions{Enabled: req.Enabled, AllowMedia: req.AllowMedia, WebhookSecret: req.WebhookSecret}

	if err := model.UpdateWorkerConfig(c.Request().Context(), &config, options); err != nil {
		return workerConfigError(c, err, "Failed to update worker config")
	}

	return SuccessResponse(c, http.StatusOK, "Worker config updated successfully", config)
}

// DeleteWorkerConfig deletes a worker configuration
func DeleteWorkerConfig(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	existingConfig, errResp := loadOwnedWorkerConfig(c, claims, claims.Role == "admin")
	if errResp != nil {
		return errResp
	}

	if err := model.DeleteWorkerConfig(c.Request().Context(), existingConfig.ID); err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to delete worker config", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Worker config deleted successfully", nil)
}

// ToggleWorkerConfig turns a worker configuration on or off. A client names the wanted
// state in "enabled", because the one it shows can be old. Without it the state is
// inverted.
func ToggleWorkerConfig(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	existingConfig, errResp := loadOwnedWorkerConfig(c, claims, claims.Role == "admin")
	if errResp != nil {
		return errResp
	}

	var req struct {
		Enabled *bool `json:"enabled"`
	}
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if err := model.ToggleWorkerConfig(c.Request().Context(), existingConfig.ID, req.Enabled); err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to toggle worker config", "INTERNAL_ERROR", err.Error())
	}

	// Get updated config
	updatedConfig, err := model.GetWorkerConfigByID(c.Request().Context(), existingConfig.ID)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Worker config toggled but could not be re-read", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Worker config toggled successfully", updatedConfig)
}

// GetAvailableCircles returns the circles of the caller's own instances
func GetAvailableCircles(c echo.Context) error {
	userID := int64(0)
	if claims := getClaims(c); claims != nil {
		userID = claims.UserID
	}

	circles, err := model.GetAvailableCircles(c.Request().Context(), userID)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to retrieve available circles", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Available circles retrieved successfully", circles)
}

// GetAvailableApplications returns list of available applications from outbox
func GetAvailableApplications(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Authentication required", "UNAUTHORIZED", "")
	}

	isAdmin := claims.Role == "admin"
	applications, err := model.GetAvailableApplications(c.Request().Context(), claims.UserID, isAdmin)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to retrieve available applications", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Available applications retrieved successfully", applications)
}
