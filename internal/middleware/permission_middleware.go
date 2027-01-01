package middleware

import (
	"errors"
	"log"
	"net/http"

	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// errNoTarget reports a request that names no instance.
var errNoTarget = errors.New("the request names no instance")

// accessCheck decides whether a user may use the instance that a request names.
type accessCheck struct {
	// verify returns nil, errNoTarget, model.ErrNoPermission,
	// model.ErrNoActiveInstance, or the error of a failed query.
	verify          func(c echo.Context, userID int64) error
	missing, denied string // the messages for errNoTarget and for a refusal
}

// RequireInstanceAccess ensures the user has permission to access the requested instance.
// For routes with :instanceId parameter.
// Logic: Admin has full access. Standard User must be linked to the instance in user_instances.
func RequireInstanceAccess() echo.MiddlewareFunc {
	return requireAccess(accessCheck{
		verify:  verifyInstance,
		missing: "Instance ID is required",
		denied:  "You do not have access to this instance",
	})
}

// RequirePhoneNumberAccess ensures the user has permission to access instance by phone number.
// For routes with :phoneNumber parameter.
// Logic: Admin has full access. Standard User must be linked to the instance in user_instances.
// An unknown number and a missing permission get the same answer, so callers cannot
// find out which phone numbers exist on the platform.
func RequirePhoneNumberAccess() echo.MiddlewareFunc {
	return requireAccess(accessCheck{
		verify:  verifyPhoneNumber,
		missing: "Phone number is required",
		denied:  "You do not have access to this phone number",
	})
}

func requireAccess(check accessCheck) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			// Set by the session or API key middleware.
			claims, ok := c.Get("user_claims").(*service.Claims)
			if !ok || claims == nil {
				return refuse(c, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required")
			}

			switch claims.Role {
			case "admin":
				return next(c)
			case "viewer":
				return refuse(c, http.StatusForbidden, "FORBIDDEN", "Viewers do not have access to instance operations")
			}

			if err := check.verify(c, claims.UserID); err != nil {
				return check.answer(c, err)
			}
			return next(c)
		}
	}
}

// answer refuses a request. A failed query says nothing about the permission, so it
// is a server error and its reason goes to the log.
func (check accessCheck) answer(c echo.Context, err error) error {
	switch {
	case errors.Is(err, errNoTarget):
		return refuse(c, http.StatusBadRequest, "BAD_REQUEST", check.missing)
	case errors.Is(err, model.ErrNoPermission), errors.Is(err, model.ErrNoActiveInstance):
		return refuse(c, http.StatusForbidden, "FORBIDDEN", check.denied)
	default:
		log.Printf("Access check failed: request_id=%s: %v", c.Response().Header().Get(echo.HeaderXRequestID), err)
		return refuse(c, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to verify instance access")
	}
}

// refuse answers a request that may not reach its handler.
func refuse(c echo.Context, status int, code, message string) error {
	return c.JSON(status, map[string]any{
		"success": false,
		"message": message,
		"error":   map[string]string{"code": code},
	})
}

func verifyInstance(c echo.Context, userID int64) error {
	instanceID := c.Param("instanceId")
	if instanceID == "" {
		instanceID = c.QueryParam("instanceId")
	}
	if instanceID == "" {
		return errNoTarget
	}
	_, err := model.CheckUserInstancePermission(userID, instanceID)
	return err
}

func verifyPhoneNumber(c echo.Context, userID int64) error {
	phoneNumber := c.Param("phoneNumber")
	if phoneNumber == "" {
		return errNoTarget
	}
	inst, err := model.GetActiveInstanceByPhoneNumber(phoneNumber)
	if err != nil {
		return err
	}
	if _, err := model.CheckUserInstancePermission(userID, inst.InstanceID); err != nil {
		return err
	}
	// The handlers reuse it instead of a second query.
	c.Set("resolved_instance_id", inst.InstanceID)
	return nil
}
