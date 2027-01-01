// internal/model/user.go
package model

import (
	"database/sql"
	"errors"
	"log"
	"time"

	"charon/database"

	"golang.org/x/crypto/bcrypt"
)

// User represents a user account in the system
type User struct {
	ID              int64
	Username        string
	Email           string
	PasswordHash    sql.NullString // Nullable for OAuth users
	FullName        sql.NullString
	AvatarURL       sql.NullString
	AuthProvider    string // 'local' or 'google'
	OAuthProviderID sql.NullString
	Role            string // 'admin', 'user', 'viewer'
	IsActive        bool
	EmailVerified   bool
	CreatedAt       time.Time
	UpdatedAt       time.Time
	LastLoginAt     sql.NullTime

	// PhoneDefaultRegion preselects the country in the web phone field. It is a
	// display preference only and never reaches the phone number parser.
	PhoneDefaultRegion sql.NullString
}

// UserResponse is the JSON response format for user data (without sensitive fields)
type UserResponse struct {
	ID            int64     `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	FullName      string    `json:"full_name,omitempty"`
	AvatarURL     string    `json:"avatar_url,omitempty"`
	AuthProvider  string    `json:"auth_provider"`
	Role          string    `json:"role"`
	IsActive      bool      `json:"is_active"`
	EmailVerified bool      `json:"email_verified"`
	CreatedAt     time.Time `json:"created_at"`
	LastLoginAt   time.Time `json:"last_login_at"`

	PhoneDefaultRegion string `json:"phone_default_region,omitempty"`
}

// CreateUserRequest is the request payload for creating a new user
type CreateUserRequest struct {
	Username string `json:"username"`
	Email    string `json:"email"`
	Password string `json:"password"`
	FullName string `json:"full_name,omitempty"`
	Role     string `json:"role,omitempty"` // Optional, defaults to 'user'
}

// UpdateUserRequest is the request payload for updating user profile
type UpdateUserRequest struct {
	FullName  *string `json:"full_name,omitempty"`
	AvatarURL *string `json:"avatar_url,omitempty"`

	// PhoneDefaultRegion is an ISO 3166-1 alpha-2 code. An empty string clears
	// the preference and falls back to the system default.
	PhoneDefaultRegion *string `json:"phone_default_region,omitempty"`
}

// ChangePasswordRequest is the request payload for changing password
type ChangePasswordRequest struct {
	OldPassword string `json:"old_password"`
	NewPassword string `json:"new_password"`
}

var (
	ErrUserNotFound       = errors.New("user not found")
	ErrUserAlreadyExists  = errors.New("user already exists")
	ErrInvalidCredentials = errors.New("invalid credentials")
)

// CreateUser inserts a new user into the database
func CreateUser(user *User) error {
	db := database.AppDB

	query := `
		INSERT INTO users (username, email, password_hash, full_name, avatar_url, 
			auth_provider, oauth_provider_id, role, is_active, email_verified)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) 
		RETURNING id, created_at, updated_at
	`

	err := db.QueryRow(
		query,
		user.Username,
		user.Email,
		user.PasswordHash,
		user.FullName,
		user.AvatarURL,
		user.AuthProvider,
		user.OAuthProviderID,
		user.Role,
		user.IsActive,
		user.EmailVerified,
	).Scan(&user.ID, &user.CreatedAt, &user.UpdatedAt)

	if err != nil {
		// Check for unique constraint violation
		if err.Error() == "pq: duplicate key value violates unique constraint \"users_username_key\"" {
			return errors.New("username already exists")
		}
		if err.Error() == "pq: duplicate key value violates unique constraint \"users_email_key\"" {
			return errors.New("email already exists")
		}
		return err
	}

	return nil
}

// GetUserByUsername retrieves a user by username
func GetUserByUsername(username string) (*User, error) {
	db := database.AppDB

	query := `
		SELECT id, username, email, password_hash, full_name, avatar_url,
			auth_provider, oauth_provider_id, role, is_active, email_verified,
			created_at, updated_at, last_login_at
		FROM users
		WHERE username = $1
	`

	user := &User{}
	err := db.QueryRow(query, username).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.AvatarURL,
		&user.AuthProvider,
		&user.OAuthProviderID,
		&user.Role,
		&user.IsActive,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.LastLoginAt,
	)

	if err == sql.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}

	return user, nil
}

// GetUserByEmail retrieves a user by email
func GetUserByEmail(email string) (*User, error) {
	db := database.AppDB

	query := `
		SELECT id, username, email, password_hash, full_name, avatar_url,
			auth_provider, oauth_provider_id, role, is_active, email_verified,
			created_at, updated_at, last_login_at
		FROM users
		WHERE email = $1
	`

	user := &User{}
	err := db.QueryRow(query, email).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.AvatarURL,
		&user.AuthProvider,
		&user.OAuthProviderID,
		&user.Role,
		&user.IsActive,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.LastLoginAt,
	)

	if err == sql.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}

	return user, nil
}

// GetUserByID retrieves a user by ID
func GetUserByID(id int64) (*User, error) {
	db := database.AppDB

	query := `
		SELECT id, username, email, password_hash, full_name, avatar_url,
			auth_provider, oauth_provider_id, role, is_active, email_verified,
			created_at, updated_at, last_login_at, phone_default_region
		FROM users
		WHERE id = $1
	`

	user := &User{}
	err := db.QueryRow(query, id).Scan(
		&user.ID,
		&user.Username,
		&user.Email,
		&user.PasswordHash,
		&user.FullName,
		&user.AvatarURL,
		&user.AuthProvider,
		&user.OAuthProviderID,
		&user.Role,
		&user.IsActive,
		&user.EmailVerified,
		&user.CreatedAt,
		&user.UpdatedAt,
		&user.LastLoginAt,
		&user.PhoneDefaultRegion,
	)

	if err == sql.ErrNoRows {
		return nil, ErrUserNotFound
	}
	if err != nil {
		return nil, err
	}

	return user, nil
}

// UpdateUser updates user information
func UpdateUser(user *User) error {
	db := database.AppDB

	query := `
		UPDATE users
		SET full_name = $1, avatar_url = $2, phone_default_region = $3, updated_at = NOW()
		WHERE id = $4
	`

	result, err := db.Exec(query, user.FullName, user.AvatarURL, user.PhoneDefaultRegion, user.ID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrUserNotFound
	}

	return nil
}

// UpdateUserPassword updates user password hash
func UpdateUserPassword(userID int64, newPasswordHash string) error {
	db := database.AppDB

	query := `
		UPDATE users
		SET password_hash = $1, updated_at = NOW()
		WHERE id = $2 AND auth_provider = 'local'
	`

	result, err := db.Exec(query, newPasswordHash, userID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return errors.New("cannot change password for OAuth users or user not found")
	}

	return nil
}

// UpdateLastLogin updates the last login timestamp
func UpdateLastLogin(userID int64) error {
	db := database.AppDB

	query := `UPDATE users SET last_login_at = NOW() WHERE id = $1`

	_, err := db.Exec(query, userID)
	return err
}

// DeleteUser soft deletes a user by setting is_active to false
func DeleteUser(id int64) error {
	db := database.AppDB

	query := `UPDATE users SET is_active = false, updated_at = NOW() WHERE id = $1`

	result, err := db.Exec(query, id)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrUserNotFound
	}

	return nil
}

// ListUsers retrieves all users (for admin)
func ListUsers() ([]User, error) {
	db := database.AppDB

	query := `
		SELECT id, username, email, password_hash, full_name, avatar_url,
			auth_provider, oauth_provider_id, role, is_active, email_verified,
			created_at, updated_at, last_login_at
		FROM users
		ORDER BY created_at DESC
	`

	rows, err := db.Query(query)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var users []User
	for rows.Next() {
		var user User
		err := rows.Scan(
			&user.ID,
			&user.Username,
			&user.Email,
			&user.PasswordHash,
			&user.FullName,
			&user.AvatarURL,
			&user.AuthProvider,
			&user.OAuthProviderID,
			&user.Role,
			&user.IsActive,
			&user.EmailVerified,
			&user.CreatedAt,
			&user.UpdatedAt,
			&user.LastLoginAt,
		)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}

	return users, rows.Err()
}

// SeedAdminUser checks if any admin user exists in the database.
// If not, creates a default admin account (admin / admin123).
// This runs on every startup to ensure at least one admin exists.
func SeedAdminUser() error {
	db := database.AppDB

	var count int
	err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active = true`).Scan(&count)
	if err != nil {
		return err
	}

	if count > 0 {
		log.Printf("Admin user check: %d active admin(s) found, skipping seed", count)
		return nil
	}

	log.Println("No admin user found, creating default admin account (admin / admin123)...")
	hashedPassword, err := hashDefaultAdminPassword()
	if err != nil {
		return err
	}

	admin := &User{
		Username:      "admin",
		Email:         "admin@charon.local",
		PasswordHash:  sql.NullString{String: hashedPassword, Valid: true},
		FullName:      sql.NullString{String: "System Administrator", Valid: true},
		AuthProvider:  "local",
		Role:          "admin",
		IsActive:      true,
		EmailVerified: true,
	}

	err = CreateUser(admin)
	if err != nil {
		// User might already exist but not as admin — try to promote
		existing, getErr := GetUserByUsername("admin")
		if getErr == nil {
			_, updateErr := db.Exec(`UPDATE users SET role = 'admin', is_active = true WHERE id = $1`, existing.ID)
			return updateErr
		}
		return err
	}

	return nil
}

func hashDefaultAdminPassword() (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte("admin123"), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

// ToResponse converts User to UserResponse (removes sensitive data)
func (u *User) ToResponse() UserResponse {
	resp := UserResponse{
		ID:            u.ID,
		Username:      u.Username,
		Email:         u.Email,
		AuthProvider:  u.AuthProvider,
		Role:          u.Role,
		IsActive:      u.IsActive,
		EmailVerified: u.EmailVerified,
		CreatedAt:     u.CreatedAt,
	}

	if u.FullName.Valid {
		resp.FullName = u.FullName.String
	}
	if u.AvatarURL.Valid {
		resp.AvatarURL = u.AvatarURL.String
	}
	if u.LastLoginAt.Valid {
		resp.LastLoginAt = u.LastLoginAt.Time
	}
	if u.PhoneDefaultRegion.Valid {
		resp.PhoneDefaultRegion = u.PhoneDefaultRegion.String
	}

	return resp
}

// ReserveLoginAttempt counts an attempt as failed before its password is checked, and
// returns false when the account is locked. Logins that arrive together therefore
// share the same five attempts. The fifth one locks the account for 15 minutes, and the
// count starts again after an expired lock. Call ResetFailedLogin after a right
// password, and ReleaseLoginAttempt when no password was checked.
func ReserveLoginAttempt(userID int) (bool, error) {
	result, err := database.AppDB.Exec(`
		UPDATE users
		SET failed_login_count = CASE
		        WHEN locked_until <= NOW() THEN 1
		        ELSE failed_login_count + 1
		    END,
		    locked_until = CASE
		        WHEN locked_until <= NOW() THEN NULL
		        WHEN failed_login_count + 1 >= 5 THEN NOW() + INTERVAL '15 minutes'
		        ELSE locked_until
		    END
		WHERE id = $1 AND (locked_until IS NULL OR locked_until <= NOW())`, userID)
	if err != nil {
		return false, err
	}
	reserved, err := result.RowsAffected()
	return reserved == 1, err
}

// ReleaseLoginAttempt takes back an attempt that checked no password.
func ReleaseLoginAttempt(userID int) error {
	_, err := database.AppDB.Exec(`
		UPDATE users
		SET failed_login_count = GREATEST(failed_login_count - 1, 0),
		    locked_until = CASE WHEN failed_login_count > 5 THEN locked_until END
		WHERE id = $1`, userID)
	return err
}

// ResetFailedLogin resets the failed login counter after successful login
func ResetFailedLogin(userID int) error {
	db := database.AppDB
	_, err := db.Exec(`UPDATE users SET failed_login_count = 0, locked_until = NULL WHERE id = $1`, userID)
	return err
}

// GetUserIDByUsername returns the user ID for a given username (for pre-auth lockout check)
func GetUserIDByUsername(username string) (int, error) {
	db := database.AppDB
	var id int
	err := db.QueryRow(`SELECT id FROM users WHERE username = $1`, username).Scan(&id)
	return id, err
}
