package handler

import (
	"database/sql"
	"log"

	"charon/internal/helper"
	"charon/internal/model"

	"github.com/labstack/echo/v4"
)

// auditEvent names what happened to which object. Details never hold a secret.
type auditEvent struct {
	action, resourceType, resourceID string
	details                          map[string]any
}

// writeAudit records an event with the signed-in user, or without a user before a
// login. The request has already had its effect, so a failure is only logged.
func writeAudit(c echo.Context, event auditEvent) {
	var userID sql.NullInt64
	if claims := getClaims(c); claims != nil {
		userID = sql.NullInt64{Int64: claims.UserID, Valid: true}
	}
	writeAuditAs(c, userID, event)
}

// writeAuditAs records an event of the given user, as writeAudit does.
func writeAuditAs(c echo.Context, userID sql.NullInt64, event auditEvent) {
	err := model.LogAction(&model.AuditLog{
		UserID:       userID,
		Action:       event.action,
		ResourceType: sql.NullString{String: event.resourceType, Valid: true},
		ResourceID:   auditText(event.resourceID, 255),
		Details:      event.details,
		IPAddress:    auditText(c.RealIP(), 45),
		UserAgent:    auditText(userAgent(c), 255),
	})
	if err != nil {
		log.Printf("Failed to write the %s audit log: %v", event.action, err)
	}
}

// userAgent returns the User-Agent header without the bytes that are not valid UTF-8,
// because PostgreSQL refuses them.
func userAgent(c echo.Context) string {
	return helper.SanitizeLogValue(c.Request().UserAgent())
}

// auditText fits client text into its column. A value that the database refuses
// would leave no record, and an attacker could use that to stay unseen.
func auditText(value string, limit int) sql.NullString {
	text := []rune(helper.SanitizeLogValue(value))
	return sql.NullString{String: string(text[:min(len(text), limit)]), Valid: true}
}

// writeFailedPassword records a refused password. A login gets the same answer for
// every reason, so only the audit log tells them apart.
func writeFailedPassword(c echo.Context, action, username string, reason error) {
	writeAudit(c, auditEvent{action, "user", username, map[string]any{"reason": reason.Error()}})
}
