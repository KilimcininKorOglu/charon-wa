package handler

import (
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// auditCall is one request. params are the values of the path parameters.
type auditCall struct {
	handle echo.HandlerFunc
	body   string
	params map[string]string
}

// send runs the call, as admin 1 unless the request has no login.
func (call auditCall) send(t *testing.T, signedIn bool, userAgent string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(call.body))
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	req.Header.Set("User-Agent", userAgent)
	rec := httptest.NewRecorder()
	c := echo.New().NewContext(req, rec)
	var names, values []string
	for name, value := range call.params {
		names, values = append(names, name), append(values, value)
	}
	c.SetParamNames(names...)
	c.SetParamValues(values...)
	if signedIn {
		c.Set("user_claims", &service.Claims{UserID: 1, Username: "admin", Role: "admin"})
	}
	if err := call.handle(c); err != nil && !errors.Is(err, ErrResponseWritten) {
		t.Fatal(err)
	}
	return rec
}

func useAuditData(t *testing.T) {
	t.Helper()
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `
		INSERT INTO users (id, username, email, password_hash, role, is_active) VALUES
			(1, 'admin', '1@example.com', 'x', 'admin', true), (2, 'target', '2@example.com', 'x', 'user', true),
			(3, 'locked', '3@example.com', 'x', 'user', true), (4, 'inactive', '4@example.com', 'x', 'user', false);
		-- 192.0.2.1 is the address of each request that httptest creates.
		INSERT INTO login_failures (user_id, client, failures, expires_at) VALUES (3, '192.0.2.1', 5, NOW() + INTERVAL '10 minutes');
		SELECT setval(pg_get_serial_sequence('users', 'id'), 100);
		INSERT INTO instances (instance_id) VALUES ('a'), ('b');
		INSERT INTO user_instances (user_id, instance_id) VALUES (2, 'b');
		INSERT INTO api_keys (id, user_id, key_hash, key_prefix, name) VALUES (50, 1, 'h', 'hwa_1234', 'old');`)
}

type auditRow struct {
	actor                         sql.NullInt64
	action, resource, details, ip string
}

func auditRows(t *testing.T) []auditRow {
	t.Helper()
	rows, err := database.AppDB.Query(`SELECT user_id, action, resource_id, COALESCE(details::text, ''), ip_address FROM audit_logs ORDER BY id`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := rows.Close(); err != nil {
			t.Errorf("close rows: %v", err)
		}
	}()
	var found []auditRow
	for rows.Next() {
		var row auditRow
		if err := rows.Scan(&row.actor, &row.action, &row.resource, &row.details, &row.ip); err != nil {
			t.Fatal(err)
		}
		found = append(found, row)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return found
}

// After an unwanted change the operator must find out which account did it, to
// what, and from where. The entry must not hold a password or a key.
func TestManagementActionsAreAudited(t *testing.T) {
	for name, tc := range map[string]struct {
		call                      auditCall
		action, resource, details string
	}{
		"create user":     {auditCall{AdminCreateUser, `{"username":"new","email":"n@example.com","password":"secret-pw","role":"admin"}`, nil}, "user.create", "new", `"role": "admin"`},
		"change role":     {auditCall{UpdateUser, `{"role":"admin"}`, map[string]string{"id": "2"}}, "user.admin_update", "target", `"role": "admin"`},
		"deactivate user": {auditCall{UpdateUser, `{"is_active":false}`, map[string]string{"id": "2"}}, "user.admin_update", "target", `"is_active": false`},
		"delete user":     {auditCall{DeleteUser, "", map[string]string{"id": "2"}}, "user.delete", "target", `"user_id": 2`},
		"assign account":  {auditCall{AssignInstance, `{"instanceId":"a"}`, map[string]string{"id": "2"}}, "instance.assign", "a", `"user_id": 2`},
		"revoke account":  {auditCall{RevokeInstance, "", map[string]string{"id": "2", "instanceId": "b"}}, "instance.revoke", "b", `"user_id": 2`},
		"create API key":  {auditCall{CreateAPIKey, `{"name":"crm"}`, nil}, "api_key.create", "", `"name": "crm"`},
		"delete API key":  {auditCall{DeleteAPIKey, "", map[string]string{"id": "50"}}, "api_key.delete", "50", ""},
	} {
		t.Run(name, func(t *testing.T) {
			useAuditData(t)
			rec := tc.call.send(t, true, "test")
			if rec.Code >= 300 {
				t.Fatalf("answer = %d %s", rec.Code, rec.Body)
			}
			rows := auditRows(t)
			if len(rows) != 1 {
				t.Fatalf("%d entries, want 1: %v", len(rows), rows)
			}
			row := rows[0]
			if row.actor.Int64 != 1 || row.action != tc.action || row.ip != "192.0.2.1" {
				t.Errorf("entry = %+v, want %s by user 1 from 192.0.2.1", row, tc.action)
			}
			if tc.resource != "" && row.resource != tc.resource || !strings.Contains(row.details, tc.details) {
				t.Errorf("entry = %+v, want resource %q and details with %s", row, tc.resource, tc.details)
			}
			requireNoSecret(t, rec, row)
		})
	}
}

// requireNoSecret expects neither the password nor the new key in the entry.
func requireNoSecret(t *testing.T, rec *httptest.ResponseRecorder, row auditRow) {
	t.Helper()
	var answer struct {
		Data struct {
			Key string `json:"key"`
		} `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(row.details, "secret-pw") || answer.Data.Key != "" && strings.Contains(row.details, answer.Data.Key) {
		t.Errorf("the entry holds a secret: %s", row.details)
	}
}

// A refused change must not look like a change that happened.
func TestRefusedChangeIsNotAudited(t *testing.T) {
	useAuditData(t)
	for name, call := range map[string]auditCall{
		"missing user": {DeleteUser, "", map[string]string{"id": "99"}},
		"own account":  {DeleteUser, "", map[string]string{"id": "1"}},
		"missing key":  {DeleteAPIKey, "", map[string]string{"id": "99"}},
	} {
		if rec := call.send(t, true, "test"); rec.Code < 400 {
			t.Errorf("%s: answer = %d, want a refusal", name, rec.Code)
		}
	}
	if rows := auditRows(t); len(rows) != 0 {
		t.Errorf("entries of refused changes: %v", rows)
	}
}

// An attack on an account shows in failed logins, so each one names the account.
// Text of the client that the database would refuse must not prevent the entry.
func TestFailedLoginIsAudited(t *testing.T) {
	useAuditData(t)
	for name, tc := range map[string]struct{ username, userAgent, resource, reason string }{
		"wrong password": {"target", "test", "target", "invalid"},
		"unknown user":   {"nobody", "test", "nobody", "invalid"},
		"locked user":    {"locked", "test", "locked", "locked"},
		"inactive user":  {"inactive", "test", "inactive", "disabled"},
		"hostile text":   {"a\x00b\n" + strings.Repeat("ş", 5000), "x\xff" + strings.Repeat("y", 5000), "ab" + strings.Repeat("ş", 253), ""},
	} {
		dbtest.MustExec(t, `DELETE FROM audit_logs`)
		body, err := json.Marshal(map[string]string{"username": tc.username, "password": "wrong-pw"})
		if err != nil {
			t.Fatal(err)
		}
		rec := auditCall{handle: LoginUser, body: string(body)}.send(t, false, tc.userAgent)
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s: answer = %d, want 401", name, rec.Code)
		}
		rows := auditRows(t)
		if len(rows) != 1 {
			t.Errorf("%s: %d entries, want 1", name, len(rows))
			continue
		}
		row := rows[0]
		if row.action != "user.login_failed" || row.actor.Valid || row.resource != tc.resource || row.ip != "192.0.2.1" || !strings.Contains(row.details, tc.reason) {
			t.Errorf("%s: entry = %+v", name, row)
		}
	}
}
