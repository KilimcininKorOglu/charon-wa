package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"unicode/utf8"

	"charon/internal/helper"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

type enqueueRequest struct {
	Destination string `json:"destination"`
	Message     string `json:"message"`
	Application string `json:"application"`
	Type        int    `json:"type"`
	Priority    int    `json:"priority"`
	TableID     string `json:"table_id"`
	File        string `json:"file"`
}

type enqueueBatchRequest struct {
	Messages []enqueueRequest `json:"messages"`
}

const (
	// maxOutboxField is the size of destination, application and table_id in the
	// outbox table, in characters.
	maxOutboxField = 100
	// maxOutboxFile limits the URL of a file, whose column has no limit.
	maxOutboxFile = 8192
)

// outboxMessage turns one message of a request into a row of the queue. The
// second result tells the client what is wrong with the message, or is empty. An
// API key with a fixed application replaces the one of the request.
func outboxMessage(c echo.Context, req enqueueRequest) (model.OutboxEnqueueRequest, string) {
	msg := model.OutboxEnqueueRequest{
		Destination: req.Destination,
		Message:     req.Message,
		Application: resolveApplication(c, req.Application),
		Type:        req.Type,
		Priority:    req.Priority,
		TableID:     req.TableID,
		File:        req.File,
	}
	if msg.Destination == "" {
		return msg, "Destination is required"
	}
	if msg.Message == "" {
		return msg, "Message is required"
	}
	for _, field := range []struct {
		name, value string
		limit       int
	}{
		{"destination", msg.Destination, maxOutboxField},
		{"application", msg.Application, maxOutboxField},
		{"table_id", msg.TableID, maxOutboxField},
		{"file", msg.File, maxOutboxFile},
	} {
		if utf8.RuneCountInString(field.value) > field.limit {
			return msg, fmt.Sprintf("Field '%s' has more than %d characters", field.name, field.limit)
		}
	}
	return msg, ""
}

// EnqueueOutbox inserts a single message into the outbox queue
func EnqueueOutbox(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	var req enqueueRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	msg, problem := outboxMessage(c, req)
	if problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	maxDaily := helper.GetEnvAsInt("OUTBOX_MAX_DAILY_PER_USER", 10000)

	id, err := model.EnqueueOutboxMessageWithLimit(c.Request().Context(), msg, int(claims.UserID), maxDaily)
	if err != nil {
		if err == model.ErrDailyLimitReached {
			return ErrorResponse(c, http.StatusTooManyRequests, "Daily message limit reached", "RATE_LIMIT", "")
		}
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to enqueue message", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusCreated, "Message enqueued", map[string]any{
		"id_outbox": id,
	})
}

// EnqueueOutboxBatch inserts multiple messages into the outbox queue
func EnqueueOutboxBatch(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	var req enqueueBatchRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if len(req.Messages) == 0 {
		return ErrorResponse(c, http.StatusBadRequest, "At least one message is required", "VALIDATION_ERROR", "")
	}
	if len(req.Messages) > 1000 {
		return ErrorResponse(c, http.StatusBadRequest, "Maximum 1000 messages per batch", "VALIDATION_ERROR", "")
	}

	maxDaily := helper.GetEnvAsInt("OUTBOX_MAX_DAILY_PER_USER", 10000)

	msgs := make([]model.OutboxEnqueueRequest, 0, len(req.Messages))
	for i, m := range req.Messages {
		msg, problem := outboxMessage(c, m)
		if problem != "" {
			return ErrorResponse(c, http.StatusBadRequest, fmt.Sprintf("%s (message index %d)", problem, i), "VALIDATION_ERROR", "")
		}
		msgs = append(msgs, msg)
	}

	ids, err := model.EnqueueOutboxBatchWithLimit(c.Request().Context(), msgs, int(claims.UserID), maxDaily)
	if err != nil {
		if err == model.ErrDailyLimitReached {
			return ErrorResponse(c, http.StatusTooManyRequests, "Daily message limit would be exceeded", "RATE_LIMIT", "")
		}
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to enqueue batch", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusCreated, "Batch enqueued", map[string]any{
		"ids":   ids,
		"count": len(ids),
	})
}

// GetOutboxStatus returns the status of a single outbox message
func GetOutboxStatus(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	id, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid message ID", "BAD_REQUEST", "")
	}

	// Non-admin users can only see their own messages
	clientID := int(claims.UserID)
	if claims.Role == "admin" {
		clientID = 0 // admin sees all
	}

	msg, err := model.GetOutboxMessage(c.Request().Context(), id, clientID)
	if errors.Is(err, model.ErrOutboxMessageNotFound) {
		return ErrorResponse(c, http.StatusNotFound, "Message not found", "NOT_FOUND", "")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to get the message", "INTERNAL_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Message status retrieved", msg)
}

// ListOutboxMessages returns paginated outbox messages with filtering
func ListOutboxMessages(c echo.Context) error {
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	filter := model.OutboxFilter{
		Application: c.QueryParam("application"),
		Page:        1,
		Limit:       50,
	}

	if p, err := strconv.Atoi(c.QueryParam("page")); err == nil && p > 0 {
		filter.Page = p
	}
	if l, err := strconv.Atoi(c.QueryParam("limit")); err == nil && l > 0 {
		filter.Limit = l
	}
	if s, err := strconv.Atoi(c.QueryParam("status")); err == nil {
		filter.Status = &s
	}

	// Non-admin users can only see their own messages
	if claims.Role != "admin" {
		filter.ClientID = int(claims.UserID)
	}

	messages, total, err := model.ListOutboxMessages(c.Request().Context(), filter)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to list messages", "INTERNAL_ERROR", err.Error())
	}

	if messages == nil {
		messages = []model.OutboxMessage{}
	}

	return SuccessResponse(c, http.StatusOK, "Outbox messages retrieved", map[string]any{
		"messages": messages,
		"total":    total,
	})
}

// resolveApplication checks if the API key has a fixed application, otherwise uses the request value
func resolveApplication(c echo.Context, requestApp string) string {
	key, ok := c.Get("api_key").(*model.APIKey)
	if ok && key != nil && key.Application != "" {
		return key.Application
	}
	return requestApp
}
