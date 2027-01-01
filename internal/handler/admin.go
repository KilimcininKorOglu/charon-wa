package handler

import (
	"errors"
	"log"
	"net/http"
	"strconv"

	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// AdminCreateUserRequest represents the admin user creation request
type AdminCreateUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name,omitempty"`
	Role     string `json:"role,omitempty"`
}

// AdminCreateUser creates a new user (admin only)
// POST /api/admin/users
func AdminCreateUser(c echo.Context) error {
	var req AdminCreateUserRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if req.Username == "" || req.Email == "" || req.Password == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Username, email, and password are required", "MISSING_FIELDS", "")
	}

	if problem := tooLong(textField{"username", req.Username, 50}, textField{"email", req.Email, 255}, textField{"full_name", req.FullName, maxFullName}); problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	// Default role to "user" if not provided
	if req.Role == "" {
		req.Role = "user"
	}

	// Validate role
	validRoles := map[string]bool{"admin": true, "user": true, "viewer": true}
	if !validRoles[req.Role] {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid role", "INVALID_ROLE", "Valid roles: admin, user, viewer")
	}

	createReq := model.CreateUserRequest{
		Username: req.Username,
		Email:    req.Email,
		Password: req.Password,
		FullName: req.FullName,
		Role:     req.Role,
	}

	user, err := service.RegisterUser(createReq)
	if errors.Is(err, service.ErrUserNotStored) {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to create user", "DB_ERROR", err.Error())
	}
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, err.Error(), "USER_CREATION_FAILED", "")
	}

	writeAudit(c, auditEvent{"user.create", "user", user.Username, map[string]any{"user_id": user.ID, "role": user.Role}})

	return SuccessResponse(c, http.StatusCreated, "User created successfully", user.ToResponse())
}

// ListUsers returns paginated list of all users (admin only)
func ListUsers(c echo.Context) error {
	page, _ := strconv.Atoi(c.QueryParam("page"))
	if page < 1 {
		page = 1
	}
	limit, _ := strconv.Atoi(c.QueryParam("limit"))
	if limit < 1 || limit > 100 {
		limit = 20
	}

	params := model.ListUsersParams{
		Page:   page,
		Limit:  limit,
		Search: c.QueryParam("search"),
		Role:   c.QueryParam("role"),
	}

	result, err := model.GetAllUsers(params)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to fetch users", "DB_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Users retrieved", result)
}

// GetUser returns a single user by ID (admin only)
func GetUser(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	user, err := model.GetUserByID(userID)
	if err != nil {
		return userError(c, err, "Failed to fetch user")
	}

	return SuccessResponse(c, http.StatusOK, "User retrieved", user.ToResponse())
}

// validateRoleChange rejects an unknown role and a self-demotion. The result is
// a written ErrorResponse, or nil. The model protects the last admin.
func validateRoleChange(c echo.Context, userID int64, role string) error {
	validRoles := map[string]bool{"admin": true, "user": true, "viewer": true}
	if !validRoles[role] {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid role", "INVALID_ROLE", "Valid roles: admin, user, viewer")
	}
	if role == "admin" {
		return nil
	}

	// Prevent admin self-demotion (could lock out all admin access)
	claims := getClaims(c)
	if claims != nil && claims.UserID == userID {
		return ErrorResponse(c, http.StatusBadRequest, "Cannot demote your own admin account", "SELF_DEMOTE", "")
	}
	return nil
}

// validateUserUpdate checks the role change and rejects the deactivation of the
// caller's own account. The result is a written ErrorResponse, or nil.
func validateUserUpdate(c echo.Context, userID int64, req model.AdminUpdateUserRequest) error {
	if problem := tooLong(optionalField("full_name", req.FullName, maxFullName)); problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}
	if req.Role != nil {
		if errResp := validateRoleChange(c, userID, *req.Role); errResp != nil {
			return errResp
		}
	}

	claims := getClaims(c)
	if req.IsActive != nil && !*req.IsActive && claims != nil && claims.UserID == userID {
		return ErrorResponse(c, http.StatusBadRequest, "Cannot deactivate your own account", "SELF_DEACTIVATE", "")
	}
	return nil
}

// userError answers a user that could not be read or changed: 404 for a missing user
// or instance, else 500 with the given message.
func userError(c echo.Context, err error, message string) error {
	switch {
	case errors.Is(err, model.ErrUserNotFound):
		return ErrorResponse(c, http.StatusNotFound, "User not found", "NOT_FOUND", "")
	case errors.Is(err, model.ErrInstanceNotFound):
		return ErrorResponse(c, http.StatusNotFound, "Instance not found", "INSTANCE_NOT_FOUND", "")
	}
	return ErrorResponse(c, http.StatusInternalServerError, message, "DB_ERROR", err.Error())
}

// UpdateUser updates user fields (admin only)
func UpdateUser(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	var req model.AdminUpdateUserRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "INVALID_BODY", err.Error())
	}

	if errResp := validateUserUpdate(c, userID, req); errResp != nil {
		return errResp
	}

	user, err := model.AdminUpdateUser(userID, req)
	if errors.Is(err, model.ErrLastAdmin) {
		return ErrorResponse(c, http.StatusBadRequest, "Cannot demote or deactivate the last admin user", "LAST_ADMIN", "")
	}
	if err != nil {
		return userError(c, err, "Failed to update user")
	}

	// Revoke sessions when user is deactivated or role changes
	if (req.IsActive != nil && !*req.IsActive) || req.Role != nil {
		if err := service.DestroyAllUserSessions(userID); err != nil {
			log.Printf("⚠️ Failed to revoke sessions for user %d: %v", userID, err)
		}
		service.PauseRoomsWithoutAccess()
	}

	writeAudit(c, auditEvent{"user.admin_update", "user", user.Username, map[string]any{"user_id": userID, "changes": req}})

	return SuccessResponse(c, http.StatusOK, "User updated", user.ToResponse())
}

// DeleteUser deletes a user (admin only)
func DeleteUser(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	// Prevent self-deletion
	claims := getClaims(c)
	if claims == nil {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}
	if claims.UserID == userID {
		return ErrorResponse(c, http.StatusBadRequest, "Cannot delete your own account", "SELF_DELETE", "")
	}

	// The audit log names the user, who is gone after the deletion.
	user, err := model.GetUserByID(userID)
	if err != nil {
		return userError(c, err, "Failed to delete user")
	}

	// Atomic delete with last-admin protection (prevents TOCTOU race)
	if err := model.AdminDeleteUserAtomic(userID, claims.UserID); err != nil {
		if errors.Is(err, model.ErrLastAdmin) {
			return ErrorResponse(c, http.StatusBadRequest, "Cannot delete the last admin user", "LAST_ADMIN", "")
		}
		return userError(c, err, "Failed to delete user")
	}
	if err := service.DestroyAllUserSessions(userID); err != nil {
		log.Printf("⚠️ Failed to revoke sessions for user %d: %v", userID, err)
	}
	if err := helper.DeleteUserUploads(userID); err != nil {
		log.Printf("⚠️ Failed to delete the avatar of user %d: %v", userID, err)
	}
	service.PauseRoomsWithoutAccess()

	writeAudit(c, auditEvent{"user.delete", "user", user.Username, map[string]any{"user_id": userID, "role": user.Role}})

	return SuccessResponse(c, http.StatusOK, "User deleted", nil)
}

// GetUserInstances returns instance assignments for a user (admin only)
func GetUserInstances(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	instances, err := model.GetUserInstanceDetails(userID)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to fetch instances", "DB_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "User instances retrieved", instances)
}

// AssignInstance assigns an instance to a user (admin only)
func AssignInstance(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	var req model.AssignInstanceRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "INVALID_BODY", err.Error())
	}

	if req.InstanceID == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Instance ID is required", "MISSING_FIELD", "")
	}

	permission := req.PermissionLevel
	if permission == "" {
		permission = "full"
	}

	if err := model.AssignInstanceToUser(userID, req.InstanceID, permission); err != nil {
		return userError(c, err, "Failed to assign instance")
	}

	writeAudit(c, auditEvent{"instance.assign", "instance", req.InstanceID, map[string]any{"user_id": userID, "permission": permission}})

	return SuccessResponse(c, http.StatusOK, "Instance assigned to user", map[string]any{
		"userId":     userID,
		"instanceId": req.InstanceID,
		"permission": permission,
	})
}

// RevokeInstance removes instance access from a user (admin only)
func RevokeInstance(c echo.Context) error {
	userID, err := strconv.ParseInt(c.Param("id"), 10, 64)
	if err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid user ID", "INVALID_ID", "")
	}

	instanceID := c.Param("instanceId")
	if instanceID == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Instance ID is required", "MISSING_FIELD", "")
	}

	err = model.RevokeInstanceFromUser(userID, instanceID)
	if errors.Is(err, model.ErrNoPermission) {
		return ErrorResponse(c, http.StatusNotFound, "Instance assignment not found", "NOT_FOUND", "")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to revoke the instance access", "DB_ERROR", err.Error())
	}
	// An admin keeps access without an assignment.
	service.CloseSockets(func(client *ws.Client) bool {
		return int64(client.UserID) == userID && client.InstanceID == instanceID && !client.IsAdmin
	})
	service.PauseRoomsWithoutAccess()

	writeAudit(c, auditEvent{"instance.revoke", "instance", instanceID, map[string]any{"user_id": userID}})

	return SuccessResponse(c, http.StatusOK, "Instance access revoked", nil)
}

// GetStats returns dashboard statistics (admin only)
func GetStats(c echo.Context) error {
	stats, err := model.GetAdminStats()
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to fetch stats", "DB_ERROR", err.Error())
	}

	return SuccessResponse(c, http.StatusOK, "Stats retrieved", stats)
}
