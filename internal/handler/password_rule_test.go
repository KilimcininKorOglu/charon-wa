package handler

import (
	"database/sql"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/helper"
)

func storedPassword(t *testing.T, db *sql.DB, username string) string {
	t.Helper()
	var hash string
	if err := db.QueryRow(`SELECT password_hash FROM users WHERE username = $1`, username).Scan(&hash); err != nil {
		t.Fatal(err)
	}
	return hash
}

// A new password needs 6 characters, as the profile page says. bcrypt reads at
// most 72 bytes. Other clients call the API directly, so the server checks both.
func TestNewPasswordLengthIsChecked(t *testing.T) {
	db := dbtest.UseSchema(t)
	oldHash, err := helper.HashPassword("old-password")
	if err != nil {
		t.Fatal(err)
	}
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, auth_provider, is_active)
		VALUES (100, 'a1', 'a1@example.com', $1, 'admin', 'local', true)`, oldHash)

	for name, tc := range map[string]struct {
		password string
		valid    bool
	}{
		"one character":               {"1", false},
		"five characters":             {"12345", false},
		"five characters, 10 bytes":   {"şşşşş", false},
		"73 bytes":                    {strings.Repeat("a", 73), false},
		"37 characters with 74 bytes": {strings.Repeat("ş", 37), false},
		"six characters":              {"123456", true},
		"72 bytes":                    {strings.Repeat("a", 72), true},
	} {
		t.Run(name, func(t *testing.T) {
			dbtest.MustExec(t, `DELETE FROM users WHERE id <> 100`)
			dbtest.MustExec(t, `UPDATE users SET password_hash = $1 WHERE id = 100`, oldHash)

			createStatus, changeStatus := http.StatusCreated, http.StatusOK
			if !tc.valid {
				createStatus, changeStatus = http.StatusBadRequest, http.StatusBadRequest
			}
			body := fmt.Sprintf(`{"username":"new","email":"new@example.com","password":%q}`, tc.password)
			if status := adminCall(AdminCreateUser, 100, 0, body); status != createStatus {
				t.Errorf("create user: status = %d, want %d", status, createStatus)
			}
			var created int
			if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE username = 'new'`).Scan(&created); err != nil {
				t.Fatal(err)
			}
			if (created == 1) != tc.valid {
				t.Errorf("create user: %d users were stored", created)
			}

			body = fmt.Sprintf(`{"old_password":"old-password","new_password":%q}`, tc.password)
			if status := adminCall(ChangePassword, 100, 100, body); status != changeStatus {
				t.Errorf("change password: status = %d, want %d", status, changeStatus)
			}
			if changed := storedPassword(t, db, "a1") != oldHash; changed != tc.valid {
				t.Errorf("change password: stored password changed = %v, want %v", changed, tc.valid)
			}
		})
	}
}
