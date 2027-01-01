package handler

import (
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// adminCall runs an admin handler for a target user and returns the status.
func adminCall(handler echo.HandlerFunc, caller, target int64, body string) int {
	req := httptest.NewRequest(http.MethodPut, "/", strings.NewReader(body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	c.SetParamNames("id")
	c.SetParamValues(strconv.FormatInt(target, 10))
	c.Set("user_claims", &service.Claims{UserID: caller, Role: "admin"})
	if err := handler(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		return 0 // no response was written, and no test expects this status
	}
	return rec.Code
}

func activeAdmins(t *testing.T, db *sql.DB) int {
	t.Helper()
	var count int
	if err := db.QueryRow(`SELECT COUNT(*) FROM users WHERE role = 'admin' AND is_active`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

// Nobody can manage the system without an active admin, so no request may
// remove the last one. Admin 1 is active and admin 2 is not.
func TestLastActiveAdminCannotBeRemoved(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
		(1, 'a1', 'a1@example.com', 'x', 'admin', true), (2, 'a2', 'a2@example.com', 'x', 'admin', false)`)

	for name, call := range map[string]func() int{
		"deactivate yourself":       func() int { return adminCall(UpdateUser, 1, 1, `{"is_active":false}`) },
		"deactivate the last one":   func() int { return adminCall(UpdateUser, 2, 1, `{"is_active":false}`) },
		"demote the last one":       func() int { return adminCall(UpdateUser, 2, 1, `{"role":"user"}`) },
		"delete the last one":       func() int { return adminCall(DeleteUser, 2, 1, "") },
		"demote and keep it active": func() int { return adminCall(UpdateUser, 2, 1, `{"role":"viewer","is_active":true}`) },
	} {
		if status := call(); status != http.StatusBadRequest {
			t.Errorf("%s: status = %d, want 400", name, status)
		}
		if count := activeAdmins(t, db); count != 1 {
			t.Fatalf("%s: %d active admins remain, want 1", name, count)
		}
	}

	// A change that keeps an admin stays possible.
	if status := adminCall(UpdateUser, 1, 1, `{"full_name":"First"}`); status != http.StatusOK {
		t.Errorf("rename: status = %d, want 200", status)
	}
	if status := adminCall(DeleteUser, 1, 2, ""); status != http.StatusOK {
		t.Errorf("delete an inactive admin: status = %d, want 200", status)
	}
}

// Two admins that remove each other at the same moment must not both succeed.
func TestAdminsCannotRemoveEachOtherAtOnce(t *testing.T) {
	db := dbtest.UseSchema(t)
	remove := []func(caller, target int64) int{
		func(caller, target int64) int { return adminCall(DeleteUser, caller, target, "") },
		func(caller, target int64) int { return adminCall(UpdateUser, caller, target, `{"is_active":false}`) },
	}
	for round := range 20 {
		dbtest.MustExec(t, `DELETE FROM users`)
		dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
			(1, 'a1', 'a1@example.com', 'x', 'admin', true), (2, 'a2', 'a2@example.com', 'x', 'admin', true)`)

		var wg sync.WaitGroup
		wg.Go(func() { remove[round%2](1, 2) })
		wg.Go(func() { remove[0](2, 1) })
		wg.Wait()
		if count := activeAdmins(t, db); count != 1 {
			t.Fatalf("round %d: %d active admins remain, want 1", round, count)
		}
	}
}
