package handler

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// listInstances calls the handler and returns the total and the listed IDs.
func listInstances(t *testing.T, claims *service.Claims, query string) (int, []string) {
	t.Helper()
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/instances?"+query, nil), rec)
	c.Set("user_claims", claims)
	if err := GetAllInstances(c); err != nil {
		t.Fatalf("%s: %v: %s", query, err, rec.Body)
	}
	var body struct {
		Data struct {
			Total     int `json:"total"`
			Instances []struct {
				InstanceID string `json:"instanceId"`
			} `json:"instances"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	var ids []string
	for _, inst := range body.Data.Instances {
		ids = append(ids, inst.InstanceID)
	}
	return body.Data.Total, ids
}

// Paging and the total apply to the instances that the caller may see. The
// instances of other users must not push them off the page.
func TestInstanceListPagesOverVisibleInstances(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role) VALUES (7, 'u7', 'u7@example.com', 'x', 'user');
		INSERT INTO instances (instance_id, circle, created_at) VALUES
			('own-1', 'c', NOW() - INTERVAL '2 days'),
			('own-2', NULL, NOW() - INTERVAL '3 days'); -- an instance without a circle
		INSERT INTO user_instances (user_id, instance_id) VALUES (7, 'own-1'), (7, 'own-2');
		INSERT INTO instances (instance_id, circle) SELECT 'other-' || n, 'c' FROM generate_series(1, 105) n;`)
	user := &service.Claims{UserID: 7, Role: "user"}
	admin := &service.Claims{UserID: 1, Role: "admin"}

	for _, tc := range []struct {
		claims *service.Claims
		query  string
		total  int
		first  string
		count  int
	}{
		{user, "all=true", 2, "own-1", 2},
		{user, "all=true&limit=1&page=2", 2, "own-2", 1},
		{user, "", 0, "", 0}, // none of them is connected
		{admin, "all=true&limit=100&page=2", 107, "", 7},
		{admin, "all=true&page=300000000000000000", 107, "", 0},
	} {
		total, ids := listInstances(t, tc.claims, tc.query)
		if total != tc.total || len(ids) != tc.count {
			t.Errorf("%s %q: total %d with %d listed, want %d with %d", tc.claims.Role, tc.query, total, len(ids), tc.total, tc.count)
		}
		if tc.first != "" && (len(ids) == 0 || ids[0] != tc.first) {
			t.Errorf("%s %q: listed %v, want %s first", tc.claims.Role, tc.query, ids, tc.first)
		}
	}
}

// When the access list of a user cannot be read, the instance list must fail.
// An empty list with 200 tells the user that they have no instances. The
// response must not show the database error.
func TestInstanceListFailsWhenTheAccessListCannotBeRead(t *testing.T) {
	dbtest.InterruptReads(t, "user_instances")

	rec := httptest.NewRecorder()
	c := echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/api/instances?all=true", nil), rec)
	c.Set("user_claims", &service.Claims{UserID: 7, Role: "user"})

	if err := GetAllInstances(c); !errors.Is(err, ErrResponseWritten) {
		t.Fatalf("handler returned %v, want ErrResponseWritten", err)
	}
	if rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500; body: %s", rec.Code, rec.Body)
	}
	if strings.Contains(rec.Body.String(), dbtest.ErrInterrupted.Error()) {
		t.Errorf("response shows the database error: %s", rec.Body)
	}
}
