// internal/handler/user_auth.go
package handler

import (
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"charon/config"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// LoginRequest represents the login request payload
type LoginRequest struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// AuthResponse represents the authentication response
type AuthResponse struct {
	User model.UserResponse `json:"user"`
}

// writeUserAuditLog records a user-scoped action. A logging failure never fails
// the request, but it is always reported.
func writeUserAuditLog(c echo.Context, userID int64, username, action string) {
	err := model.LogAction(&model.AuditLog{
		UserID:       sql.NullInt64{Int64: userID, Valid: true},
		Action:       action,
		ResourceType: sql.NullString{String: "user", Valid: true},
		ResourceID:   sql.NullString{String: username, Valid: true},
		IPAddress:    sql.NullString{String: c.RealIP(), Valid: true},
		UserAgent:    sql.NullString{String: c.Request().UserAgent(), Valid: true},
	})
	if err != nil {
		log.Printf("⚠️ Failed to write %s audit log for user %d: %v", action, userID, err)
	}
}

// authenticateLogin resolves the credentials to a user. Every failure answers
// with the SAME generic response so attackers cannot distinguish account states
// (existence, lockout, disabled, etc.). The returned error is an already-written
// ErrorResponse.
func authenticateLogin(c echo.Context, req LoginRequest) (*model.User, error) {
	user, err := checkPassword(c, req.Username, req.Password)
	if err != nil {
		writeFailedPassword(c, "user.login_failed", req.Username, err)
		return nil, ErrorResponse(c, http.StatusUnauthorized, "Invalid username or password", "INVALID_CREDENTIALS", err.Error())
	}
	return user, nil
}

var errAccountLocked = errors.New("account locked")

// checkPassword checks the password of an account. Every wrong password counts
// toward the lock of the account for the client, and a locked account refuses each
// password. Check a password only through it, or the lock can be bypassed.
func checkPassword(c echo.Context, username, password string) (*model.User, error) {
	userID, err := model.GetUserIDByUsername(username)
	if errors.Is(err, sql.ErrNoRows) {
		return service.AuthenticateUser(username, password) // takes the time of a check
	}
	if err != nil {
		return nil, err
	}
	client := helper.ClientNetwork(c.RealIP())
	reserved, err := model.ReserveLoginAttempt(userID, client)
	if err != nil {
		return nil, err
	}
	if !reserved {
		service.SpendPasswordCheck(password)
		return nil, errAccountLocked
	}

	user, err := service.AuthenticateUser(username, password)
	settleLoginAttempt(userID, client, err)
	return user, err
}

// settleLoginAttempt corrects the counter after the reserved attempt. Only a wrong
// password stays counted.
func settleLoginAttempt(userID int, client string, result error) {
	var err error
	switch {
	case result == nil:
		err = model.ResetFailedLogin(userID, client)
	case !errors.Is(result, model.ErrInvalidCredentials):
		err = model.ReleaseLoginAttempt(userID, client)
	}
	if err != nil {
		log.Printf("⚠️ Failed to correct the failed login counter for user %d: %v", userID, err)
	}
}

// LoginUser handles user login with username/password
// POST /login
func LoginUser(c echo.Context) error {
	var req LoginRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if req.Username == "" || req.Password == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Username and password are required", "MISSING_FIELDS", "")
	}

	user, errResp := authenticateLogin(c, req)
	if errResp != nil {
		return errResp
	}

	rawToken, err := service.CreateUserSession(user, c.RealIP(), c.Request().UserAgent())
	if errors.Is(err, model.ErrInvalidCredentials) {
		return ErrorResponse(c, http.StatusUnauthorized, "Invalid username or password", "INVALID_CREDENTIALS", "the account changed during the login")
	}
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to create session", "SESSION_CREATION_FAILED", err.Error())
	}
	setSessionCookie(c, rawToken)

	writeUserAuditLog(c, user.ID, user.Username, "user.login")

	return SuccessResponse(c, http.StatusOK, "Login successful", AuthResponse{
		User: user.ToResponse(),
	})
}

// LogoutUser handles user logout by destroying the session
// POST /logout (public route — no middleware, reads cookie directly)
func LogoutUser(c echo.Context) error {
	// Read session cookie, validate for audit logging, then destroy
	cookie, err := c.Cookie("session")
	if err == nil && cookie.Value != "" {
		// Attempt to read session for audit before destroying
		session, validateErr := model.GetAuthSessionByToken(cookie.Value)
		if validateErr == nil && session != nil {
			writeUserAuditLog(c, session.UserID, session.Username, "user.logout")
		}

		if destroyErr := service.DestroySession(cookie.Value); destroyErr != nil {
			log.Printf("⚠️ Failed to destroy session: %v", destroyErr)
		}
	}
	clearSessionCookie(c)

	return SuccessResponse(c, http.StatusOK, "Logged out successfully", nil)
}

// profileError answers a request whose own user could not be read.
func profileError(c echo.Context, err error) error {
	if errors.Is(err, model.ErrUserNotFound) {
		return ErrorResponse(c, http.StatusNotFound, "User not found", "USER_NOT_FOUND", err.Error())
	}
	return ErrorResponse(c, http.StatusInternalServerError, "Failed to read the user profile", "DB_ERROR", err.Error())
}

// GetCurrentUser returns the current authenticated user's profile
// GET /api/me
func GetCurrentUser(c echo.Context) error {
	// Get user from context (set by session middleware)
	userClaims, ok := c.Get("user_claims").(*service.Claims)
	if !ok {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	// Get full user details
	user, err := model.GetUserByID(userClaims.UserID)
	if err != nil {
		return profileError(c, err)
	}

	return SuccessResponse(c, http.StatusOK, "User profile retrieved", user.ToResponse())
}

// parsePhoneRegionPreference validates a per-user region code. An empty value
// clears the preference, so the user follows the system default again. The
// second result is a written ErrorResponse for the caller to propagate.
func parsePhoneRegionPreference(c echo.Context, raw string) (sql.NullString, error) {
	region := strings.ToUpper(strings.TrimSpace(raw))
	if region == "" {
		return sql.NullString{}, nil
	}

	if !config.IsSupportedRegion(region) {
		return sql.NullString{}, ErrorResponse(c, http.StatusBadRequest,
			"Unknown region code", "INVALID_REGION",
			"Expected an ISO 3166-1 alpha-2 code such as TR, got "+region)
	}

	return sql.NullString{String: region, Valid: true}, nil
}

// UpdateCurrentUser updates the current user's profile
// PUT /api/me
func UpdateCurrentUser(c echo.Context) error {
	userClaims, ok := c.Get("user_claims").(*service.Claims)
	if !ok {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	var req model.UpdateUserRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if problem := tooLong(optionalField("full_name", req.FullName, maxFullName), optionalField("avatar_url", req.AvatarURL, 500)); problem != "" {
		return ErrorResponse(c, http.StatusBadRequest, problem, "VALIDATION_ERROR", "")
	}

	// Get current user
	user, err := model.GetUserByID(userClaims.UserID)
	if err != nil {
		return profileError(c, err)
	}

	// Update fields if provided
	if req.FullName != nil {
		user.FullName = sql.NullString{String: *req.FullName, Valid: true}
	}
	if req.AvatarURL != nil {
		user.AvatarURL = sql.NullString{String: *req.AvatarURL, Valid: true}
	}
	if req.PhoneDefaultRegion != nil {
		region, errResp := parsePhoneRegionPreference(c, *req.PhoneDefaultRegion)
		if errResp != nil {
			return errResp
		}
		user.PhoneDefaultRegion = region
	}

	err = model.UpdateUser(user)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to update user", "UPDATE_FAILED", err.Error())
	}

	writeUserAuditLog(c, user.ID, user.Username, "user.update")

	return SuccessResponse(c, http.StatusOK, "User profile updated successfully", user.ToResponse())
}

// ChangePassword handles password change for local auth users
// PUT /api/me/password
func ChangePassword(c echo.Context) error {
	userClaims, ok := c.Get("user_claims").(*service.Claims)
	if !ok {
		return ErrorResponse(c, http.StatusUnauthorized, "Unauthorized", "UNAUTHORIZED", "")
	}

	var req model.ChangePasswordRequest
	if err := c.Bind(&req); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, "Invalid request body", "BAD_REQUEST", err.Error())
	}

	if errResp := validatePasswordChange(c, req); errResp != nil {
		return errResp
	}

	user, err := model.GetUserByID(userClaims.UserID)
	if err != nil {
		return profileError(c, err)
	}

	if errResp := verifyOldPassword(c, user, req.OldPassword); errResp != nil {
		return errResp
	}

	newPasswordHash, err := helper.HashPassword(req.NewPassword)
	if err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to hash password", "HASH_FAILED", err.Error())
	}

	if err := model.UpdateUserPassword(user.ID, newPasswordHash); err != nil {
		return ErrorResponse(c, http.StatusInternalServerError, "Failed to update password", "UPDATE_FAILED", err.Error())
	}

	// Destroy all sessions for security
	if err := service.DestroyAllUserSessions(user.ID); err != nil {
		log.Printf("❌ ERROR: Failed to destroy sessions: %v", err)
	} else {
		log.Printf("✅ SUCCESS: All sessions destroyed for user ID: %d", user.ID)
	}
	clearSessionCookie(c)

	writeUserAuditLog(c, user.ID, user.Username, "user.password_change")

	return SuccessResponse(c, http.StatusOK, "Password changed successfully. Please login again.", nil)
}

// validatePasswordChange checks the two fields of the request. The returned
// error is an already-written ErrorResponse.
func validatePasswordChange(c echo.Context, req model.ChangePasswordRequest) error {
	if req.OldPassword == "" || req.NewPassword == "" {
		return ErrorResponse(c, http.StatusBadRequest, "Old password and new password are required", "MISSING_FIELDS", "")
	}
	if err := helper.ValidateNewPassword(req.NewPassword); err != nil {
		return ErrorResponse(c, http.StatusBadRequest, err.Error(), "INVALID_PASSWORD", "")
	}
	return nil
}

// verifyOldPassword confirms the account uses local auth and that the supplied
// password is its current one. The returned error is an already-written
// ErrorResponse.
func verifyOldPassword(c echo.Context, user *model.User, oldPassword string) error {
	if user.AuthProvider != "local" {
		return ErrorResponse(c, http.StatusBadRequest, "Cannot change password for OAuth users", "OAUTH_USER", "")
	}
	if !user.PasswordHash.Valid {
		return ErrorResponse(c, http.StatusBadRequest, "Password not set", "NO_PASSWORD", "")
	}

	_, err := checkPassword(c, user.Username, oldPassword)
	if err == nil {
		return nil
	}
	writeFailedPassword(c, "user.password_change_failed", user.Username, err)
	if errors.Is(err, errAccountLocked) {
		return ErrorResponse(c, http.StatusUnauthorized, "Too many wrong passwords. Try again in 15 minutes", "INVALID_OLD_PASSWORD", "account locked")
	}
	return ErrorResponse(c, http.StatusUnauthorized, "Invalid old password", "INVALID_OLD_PASSWORD", err.Error())
}
