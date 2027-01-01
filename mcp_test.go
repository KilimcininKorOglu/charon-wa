package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"charon/database"
	"charon/internal/dbtest"
	"charon/internal/mcpserver"
	"charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// mcpTest is the whole server behind a real port, with an admin (1), a user (2) and a
// viewer (3). Account a belongs to nobody and account b to the user.
type mcpTest struct {
	t    *testing.T
	e    *echo.Echo
	url  string
	keys map[string]string
}

func newMCPTest(t *testing.T, before ...echo.MiddlewareFunc) *mcpTest {
	t.Helper()
	dbtest.UseSchema(t)
	t.Setenv("CORS_ALLOW_ORIGINS", "https://example.com")
	t.Setenv("RATE_LIMIT_PER_SECOND", "1000")
	t.Setenv("RATE_LIMIT_BURST", "1000")
	m := &mcpTest{t: t, e: echo.New(), keys: map[string]string{}}
	for id, role := range []string{"admin", "user", "viewer"} {
		m.keys[role], _ = keyOf(t, id+1, role)
	}
	dbtest.MustExec(t, `INSERT INTO instances (instance_id, description) VALUES ('a', 'old'), ('b', 'old')`)
	dbtest.MustExec(t, `INSERT INTO user_instances (user_id, instance_id) VALUES (2, 'b'), (3, 'b')`)

	m.e.HTTPErrorHandler = httpErrorHandler
	m.e.IPExtractor = echo.ExtractIPDirect()
	setupMiddleware(m.e)
	m.e.Use(before...)
	registerAPIRoutes(m.e, m.e.Group("/api", middleware.SessionOrAPIKeyMiddleware()), ws.NewHub())
	if err := registerMCPRoutes(m.e); err != nil {
		t.Fatal(err)
	}
	registerSPARoutes(m.e)
	server := httptest.NewServer(m.e)
	t.Cleanup(server.Close)
	m.url = server.URL
	m.enable(true, true)
	return m
}

func (m *mcpTest) enable(user, admin bool) {
	m.t.Helper()
	if _, err := model.ChangeMCPConfig(func(cfg *model.MCPConfig) error {
		cfg.UserEnabled, cfg.AdminEnabled = user, admin
		return nil
	}); err != nil {
		m.t.Fatal(err)
	}
}

// text reads one value of the database as a text.
func (m *mcpTest) text(query string) (value string) {
	m.t.Helper()
	if err := database.AppDB.QueryRow(query).Scan(&value); err != nil {
		m.t.Fatal(err)
	}
	return value
}

func (m *mcpTest) bearer(role string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + m.keys[role]}
}

func postMCP(t *testing.T, address, method string, params any, header map[string]string) (status int, body []byte) {
	t.Helper()
	message, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(string(message)))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	for name, value := range header {
		req.Header.Set(name, value)
	}
	if host := header["Host"]; host != "" {
		req.Host = host
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := res.Body.Close(); err != nil {
			t.Error(err)
		}
	}()
	body, err = io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	return res.StatusCode, body
}

type mcpResult struct {
	Content []struct{ Text string }
	IsError bool
}

func (m *mcpTest) call(role, path, tool string, arguments map[string]any) mcpResult {
	m.t.Helper()
	status, body := postMCP(m.t, m.url+path, "tools/call", map[string]any{"name": tool, "arguments": arguments}, m.bearer(role))
	return readMCPResult(m.t, status, body)
}

func readMCPResult(t *testing.T, status int, body []byte) mcpResult {
	t.Helper()
	var answer struct{ Result *mcpResult }
	if err := json.Unmarshal(body, &answer); err != nil || status != http.StatusOK || answer.Result == nil || len(answer.Result.Content) != 1 {
		t.Fatalf("answer = %d %s (%v), want a result", status, body, err)
	}
	return *answer.Result
}

type listedTool struct {
	Name        string
	InputSchema map[string]any
	Annotations struct{ ReadOnlyHint, DestructiveHint bool }
}

func (m *mcpTest) tools(path string) []listedTool {
	m.t.Helper()
	status, body := postMCP(m.t, m.url+path, "tools/list", map[string]any{}, m.bearer("admin"))
	var answer struct{ Result struct{ Tools []listedTool } }
	if err := json.Unmarshal(body, &answer); err != nil || status != http.StatusOK || len(answer.Result.Tools) == 0 {
		m.t.Fatalf("tools = %d %s (%v)", status, body, err)
	}
	return answer.Result.Tools
}

// sample builds a value that the schema accepts.
func sample(schema map[string]any) any {
	if values, ok := schema["enum"].([]any); ok {
		return values[0]
	}
	switch schema["type"] {
	case "object":
		object := map[string]any{}
		properties, _ := schema["properties"].(map[string]any)
		for name, property := range properties {
			object[name] = sample(property.(map[string]any))
		}
		return object
	case "array":
		return []any{sample(schema["items"].(map[string]any))}
	case "integer", "number":
		return 7
	case "boolean":
		return true
	}
	return "x"
}

// routesWithoutTool lists the routes that no tool offers, each with its reason.
var routesWithoutTool = map[string]string{
	"POST /api/api-keys":                          "needs a login in the web UI",
	"DELETE /api/api-keys/{}":                     "needs a login in the web UI",
	"POST /api/system/sso":                        "needs a login in the web UI",
	"POST /api/system/mcp":                        "needs a login in the web UI",
	"POST /api/me/avatar":                         "takes a file",
	"POST /api/send/{}/media":                     "takes a file, send_media takes its address",
	"POST /api/send-group/{}/media":               "takes a file, send_group_media takes its address",
	"POST /api/by-number/{}/media-file":           "takes a file",
	"POST /api/send-group/by-number/{}/media":     "takes a file",
	"GET /api/contacts/{}/export":                 "returns a file",
	"GET /api/listen/{}":                          "is a WebSocket",
	"GET /api/groups/by-number/{}":                "repeats list_groups for a phone number",
	"POST /api/by-number/{}":                      "repeats send_message for a phone number",
	"POST /api/by-number/{}/media-url":            "repeats send_media for a phone number",
	"POST /api/send-group/by-number/{}":           "repeats send_group_message for a phone number",
	"POST /api/send-group/by-number/{}/media-url": "repeats send_group_media for a phone number",
}

// instead answers every route with observe, except the MCP servers themselves.
func instead(observe func(c echo.Context)) echo.MiddlewareFunc {
	return func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if strings.HasPrefix(c.Path(), "/mcp/") {
				return next(c)
			}
			observe(c)
			return c.JSON(http.StatusOK, map[string]bool{"success": true})
		}
	}
}

// checkMarks compares the marks of a tool with the route that it calls.
func checkMarks(t *testing.T, tool listedTool, route string) {
	t.Helper()
	if strings.HasPrefix(route, "DELETE") && tool.Name != "cancel_pairing" && !tool.Annotations.DestructiveHint {
		t.Errorf("%s deletes, but is not marked as destructive", tool.Name)
	}
	if tool.Annotations.ReadOnlyHint && !strings.HasPrefix(route, "GET ") && tool.Name != "check_number" {
		t.Errorf("%s is marked as read-only, but calls %s", tool.Name, route)
	}
}

// An AI application can do what an API key can, so each route has a tool or a reason. A
// tool whose route does not exist would always fail.
func TestEveryRouteHasAnMCPTool(t *testing.T) {
	var called string
	parameter := regexp.MustCompile(`:[^/]+`)
	m := newMCPTest(t, instead(func(c echo.Context) {
		called = c.Request().Method + " " + parameter.ReplaceAllString(c.Path(), "{}")
	}))
	offered, served := map[string]bool{}, servedRoutes()
	for _, path := range []string{mcpserver.UserPath, mcpserver.AdminPath} {
		for _, tool := range m.tools(path) {
			called = ""
			result := m.call("admin", path, tool.Name, sample(tool.InputSchema).(map[string]any))
			if result.IsError || !served[called] {
				t.Errorf("%s calls %q, which is no route: %+v", tool.Name, called, result)
			}
			offered[called] = true
			checkMarks(t, tool, called)
		}
	}
	for route := range served {
		if _, excluded := routesWithoutTool[route]; strings.Contains(route, " /api/") && offered[route] == excluded {
			t.Errorf("%s: a tool offers it = %v, and it is in routesWithoutTool = %v", route, offered[route], excluded)
		}
	}
}

// strictJSON refuses a body with a field that the handler does not read. The server itself
// ignores such a field, so a wrong name in a tool would have no effect and no error.
type strictJSON struct {
	echo.DefaultJSONSerializer
	read func(err error)
}

func (s strictJSON) Deserialize(c echo.Context, target any) error {
	decoder := json.NewDecoder(c.Request().Body)
	decoder.DisallowUnknownFields()
	err := decoder.Decode(target)
	s.read(err)
	return err
}

const mcpTestRoom = "00000000-0000-4000-8000-000000000007"

// hasNoBody names the tools that read, delete or pair. The others can send a body.
func hasNoBody(tool listedTool) bool {
	reads := tool.Annotations.ReadOnlyHint && tool.Name != "check_number"
	return reads || strings.HasPrefix(tool.Name, "delete_") || strings.HasSuffix(tool.Name, "_pairing")
}

// The fields of the tools are written by hand, so each one must be a field of its handler.
func TestMCPToolsNameTheFieldsOfTheAPI(t *testing.T) {
	sent, read, problem := false, false, error(nil)
	m := newMCPTest(t, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if req := c.Request(); strings.HasPrefix(c.Path(), "/api/") && req.Header.Get("Content-Type") == "application/json" {
				sent = req.ContentLength > int64(len("{}\n"))
			}
			return next(c)
		}
	})
	dbtest.MustExec(t, `INSERT INTO warming_scripts (id, title, created_by) VALUES (7, 's', 1)`)
	dbtest.MustExec(t, `INSERT INTO warming_templates (id, category, name, structure, created_by) VALUES (7, 'c', 'n', '[]', 1)`)
	dbtest.MustExec(t, `INSERT INTO outbox_worker_config (id, user_id, worker_name, circle, application) VALUES (7, 1, 'w', 'c', '*')`)
	dbtest.MustExec(t, `INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, created_by)
		VALUES ($1, 'r', 'a', 'b', 7, 'STOPPED', 'BOT_VS_BOT', 1)`, mcpTestRoom)
	m.e.JSONSerializer = strictJSON{read: func(err error) { read, problem = true, err }}

	checked := 0
	for _, path := range []string{mcpserver.UserPath, mcpserver.AdminPath} {
		for _, tool := range slices.DeleteFunc(m.tools(path), hasNoBody) {
			arguments := sample(tool.InputSchema).(map[string]any)
			if _, isText := arguments["id"].(string); isText {
				arguments["id"] = mcpTestRoom
			}
			sent, read, problem = false, false, nil
			result := m.call("admin", path, tool.Name, arguments)
			if sent != read || problem != nil {
				t.Errorf("%s: sent a body = %v, the handler read it = %v: %v (%+v)", tool.Name, sent, read, problem, result)
			}
			if sent {
				checked++
			}
		}
	}
	if checked < 25 {
		t.Errorf("only %d tools sent a body", checked)
	}
}

// An AI gives only the field that changes. The others must stay.
func TestMCPUpdateKeepsTheOtherFields(t *testing.T) {
	m := newMCPTest(t)
	dbtest.MustExec(t, `INSERT INTO system_settings (key, value) VALUES ('system_identity',
		'{"company_name":"Old","company_phone":"+919000000000","company_website":"https://example.com","logo_url":"/uploads/system/logo.png"}')
		ON CONFLICT (key) DO UPDATE SET value = EXCLUDED.value`)
	if result := m.call("admin", mcpserver.AdminPath, "update_company_details", map[string]any{"company_name": "New"}); result.IsError {
		t.Fatalf("result = %+v", result)
	}
	if got := m.text(`SELECT concat_ws(' ', value->>'company_name', value->>'company_phone', value->>'company_website', value->>'logo_url')
		FROM system_settings WHERE key = 'system_identity'`); got != "New +919000000000 https://example.com /uploads/system/logo.png" {
		t.Errorf("company = %s", got)
	}

	dbtest.MustExec(t, `INSERT INTO user_instances (user_id, instance_id) VALUES (2, 'a')`)
	dbtest.MustExec(t, `INSERT INTO warming_scripts (id, title, created_by) VALUES (7, 's', 2)`)
	dbtest.MustExec(t, `INSERT INTO warming_rooms (id, name, sender_instance_id, receiver_instance_id, script_id, status, room_type, interval_min_seconds,
		interval_max_seconds, ai_system_prompt, created_by) VALUES ($1, 'old', 'b', 'a', 7, 'STOPPED', 'BOT_VS_BOT', 11, 22, 'p', 2)`, mcpTestRoom)
	if result := m.call("user", mcpserver.UserPath, "update_warming_room", map[string]any{"id": mcpTestRoom, "name": "new"}); result.IsError {
		t.Fatalf("result = %+v", result)
	}
	if got := m.text(`SELECT concat_ws(' ', name, script_id, interval_min_seconds, interval_max_seconds, ai_system_prompt, room_type) FROM warming_rooms`); got != "new 7 11 22 p BOT_VS_BOT" {
		t.Errorf("room = %s", got)
	}
}

// The servers are off at first, and a key gives no more than its owner has.
func TestMCPRefusesWhoeverMayNotUseIt(t *testing.T) {
	m := newMCPTest(t)
	token, err := service.CreateUserSession(&model.User{ID: 1, PasswordHash: sql.NullString{String: "x", Valid: true}}, "", "")
	if err != nil {
		t.Fatal(err)
	}
	both := []string{mcpserver.UserPath, mcpserver.AdminPath}
	change := map[string]any{"name": "update_user", "arguments": map[string]any{"id": 2, "full_name": "changed"}}
	refuse := func(name string, header map[string]string, want int, paths ...string) {
		t.Helper()
		for _, path := range paths {
			if status, body := postMCP(t, m.url+path, "tools/call", change, header); status != want {
				t.Errorf("%s on %s = %d %s, want %d", name, path, status, body, want)
			}
		}
		if changed := m.text(`SELECT COUNT(*) FROM users WHERE full_name = 'changed'`); changed != "0" {
			t.Errorf("%s changed the user", name)
		}
	}
	refuse("no key", nil, http.StatusUnauthorized, both...)
	refuse("session cookie", map[string]string{"Cookie": "session=" + token}, http.StatusUnauthorized, both...)
	refuse("unknown key", map[string]string{"X-API-Key": "hwa_" + strings.Repeat("0", 32)}, http.StatusUnauthorized, both...)
	refuse("user", m.bearer("user"), http.StatusForbidden, mcpserver.AdminPath)
	refuse("viewer", m.bearer("viewer"), http.StatusForbidden, mcpserver.AdminPath)
	if result := m.call("user", mcpserver.UserPath, "get_my_profile", nil); result.IsError {
		t.Errorf("user server refuses a user: %+v", result)
	}

	m.enable(false, false)
	refuse("server is off", m.bearer("admin"), http.StatusForbidden, both...)
	dbtest.MustExec(t, `DELETE FROM system_settings WHERE key = 'mcp_config'`)
	refuse("fresh installation", m.bearer("admin"), http.StatusForbidden, both...)

	m.enable(true, true)
	if result := m.call("admin", mcpserver.AdminPath, "get_user", map[string]any{"id": 2}); result.IsError {
		t.Errorf("admin server refuses an admin: %+v", result)
	}
	dbtest.MustExec(t, `DELETE FROM api_keys WHERE user_id = 1`)
	refuse("deleted key", m.bearer("admin"), http.StatusUnauthorized, both...)
}

func TestMCPSwitchesAreIndependent(t *testing.T) {
	m := newMCPTest(t)
	for _, on := range []bool{true, false} {
		m.enable(on, !on)
		for path, want := range map[string]bool{mcpserver.UserPath: on, mcpserver.AdminPath: !on} {
			status, _ := postMCP(t, m.url+path, "tools/list", map[string]any{}, m.bearer("admin"))
			if (status == http.StatusOK) != want {
				t.Errorf("user server on = %v: %s = %d", on, path, status)
			}
		}
	}
}

func TestMCPToolKeepsTheRightsOfTheKey(t *testing.T) {
	m := newMCPTest(t)
	descriptions := func() string {
		return m.text(`SELECT string_agg(instance_id || '=' || description, ',' ORDER BY instance_id) FROM instances`)
	}
	update := func(role, id string) mcpResult {
		return m.call(role, mcpserver.UserPath, "update_instance", map[string]any{"instanceId": id, "description": role})
	}
	for role, id := range map[string]string{"user": "a", "viewer": "b"} {
		if result := update(role, id); !result.IsError || descriptions() != "a=old,b=old" {
			t.Errorf("%s on %s: %+v, stored %s", role, id, result, descriptions())
		}
	}
	if result := update("user", "b"); result.IsError || descriptions() != "a=old,b=user" {
		t.Errorf("user on the own account: %+v, stored %s", result, descriptions())
	}
	result := m.call("viewer", mcpserver.UserPath, "create_warming_script", map[string]any{"title": "t", "description": "d", "category": "c"})
	if stored := m.text(`SELECT COUNT(*) FROM warming_scripts WHERE title = 't'`); !result.IsError || stored != "0" {
		t.Errorf("viewer creates a script: %+v, stored %s", result, stored)
	}
}

// An AI can be talked into any argument. It must stay a value and never name another route.
func TestMCPArgumentsStayValues(t *testing.T) {
	type request struct{ route, value, query, cookie string }
	var got request
	m := newMCPTest(t, instead(func(c echo.Context) {
		got = request{c.Path(), c.Param("instanceId"), c.Request().URL.RawQuery, c.Request().Header.Get("Cookie")}
	}))
	for _, value := range []string{"../api-keys", "..", "a/b", "b?all=true", "b#x", "%2F", "a%2Fb", "b b", "1@s.whatsapp.net", "ş"} {
		got = request{}
		m.call("user", mcpserver.UserPath, "delete_instance", map[string]any{"instanceId": value})
		if want := (request{route: "/api/instances/:instanceId", value: value}); got != want {
			t.Errorf("%q reaches %+v, want %+v", value, got, want)
		}
	}

	// Together with a key, the cookie would count as a login in the web UI.
	got = request{}
	header := m.bearer("user")
	header["Cookie"] = "session=x"
	postMCP(t, m.url+mcpserver.UserPath, "tools/call", map[string]any{"name": "get_my_profile"}, header)
	if want := (request{route: "/api/me"}); got != want {
		t.Errorf("request with a cookie = %+v, want %+v", got, want)
	}
}

func TestInvalidMCPArgumentsDoNotReachTheAPI(t *testing.T) {
	reached := ""
	m := newMCPTest(t, instead(func(c echo.Context) { reached = c.Request().URL.Path }))
	for name, call := range map[string]struct {
		tool      string
		arguments map[string]any
	}{
		"empty ID":          {"delete_instance", map[string]any{"instanceId": ""}},
		"missing ID":        {"delete_instance", nil},
		"unknown field":     {"update_instance", map[string]any{"instanceId": "b", "descripton": "x"}},
		"wrong type":        {"get_queued_message", map[string]any{"id": "7/../8"}},
		"no new state":      {"set_worker_enabled", map[string]any{"id": 7}},
		"field in a list":   {"queue_messages", map[string]any{"messages": []any{map[string]any{"destination": "x", "message": "x", "user": 1}}}},
		"value of no state": {"set_warming_room_status", map[string]any{"id": "x", "status": "DELETED"}},
	} {
		if result := m.call("user", mcpserver.UserPath, call.tool, call.arguments); !result.IsError || reached != "" {
			t.Errorf("%s: %+v reached %q, want a refusal", name, result, reached)
		}
		reached = ""
	}
}

// A tool runs outside of the goroutine of the request, where a panic would end the server.
func TestPanicInAnMCPToolDoesNotStopTheServer(t *testing.T) {
	m := newMCPTest(t, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			if c.Path() == "/api/me" {
				panic("synthetic")
			}
			return next(c)
		}
	})
	if result := m.call("user", mcpserver.UserPath, "get_my_profile", nil); !result.IsError {
		t.Errorf("result = %+v, want an error", result)
	}
	if result := m.call("user", mcpserver.UserPath, "list_instances", nil); result.IsError {
		t.Errorf("next call = %+v", result)
	}
}

// Without an answer the AI sends a delivered message again.
func TestSlowMCPToolStillAnswers(t *testing.T) {
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		time.Sleep(600 * time.Millisecond)
		if _, err := io.WriteString(w, `{"success":true}`); err != nil {
			t.Error(err)
		}
	})
	handler, err := mcpserver.NewUserHandler(slow, "test")
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.POST("/mcp", handler)
	server := httptest.NewUnstartedServer(e)
	server.Config.WriteTimeout = 200 * time.Millisecond
	server.Start()
	t.Cleanup(server.Close)
	status, body := postMCP(t, server.URL+"/mcp", "tools/call", map[string]any{"name": "get_my_profile"}, nil)
	if result := readMCPResult(t, status, body); result.IsError || result.Content[0].Text != `{"success":true}` {
		t.Errorf("result = %+v", result)
	}
}

func TestMCPAnswersItsClients(t *testing.T) {
	m := newMCPTest(t)
	// A reverse proxy on the same host connects to 127.0.0.1 with the public host name.
	proxied := m.bearer("user")
	proxied["Host"] = "charon.example.com"
	status, body := postMCP(t, m.url+mcpserver.UserPath, "initialize", map[string]any{
		"protocolVersion": "2025-06-18", "capabilities": map[string]any{}, "clientInfo": map[string]any{"name": "test", "version": "1"},
	}, proxied)
	if status != http.StatusOK || !strings.Contains(string(body), `"protocolVersion":"2025-06-18"`) {
		t.Errorf("initialize = %d %s", status, body)
	}
	// With listChanged a client keeps a request open, which delays each shutdown.
	if strings.Contains(string(body), "listChanged") {
		t.Errorf("the server offers a subscription: %s", body)
	}

	// 405 tells a client that the server has no event stream.
	for _, path := range []string{mcpserver.UserPath, mcpserver.AdminPath} {
		if rec := serveGet(m.e, path, m.bearer("admin")); rec.Code != http.StatusMethodNotAllowed {
			t.Errorf("GET %s = %d, want 405", path, rec.Code)
		}
	}
}

// The audit log must name the client, and a client must not choose its own address.
func TestMCPChangeIsAuditedWithItsClient(t *testing.T) {
	m := newMCPTest(t)
	header := m.bearer("admin")
	header["User-Agent"] = "ai-client/1"
	header["X-Charon-Client-Address"] = "203.0.113.9"
	status, body := postMCP(t, m.url+mcpserver.AdminPath, "tools/call", map[string]any{
		"name": "update_company_details", "arguments": map[string]any{"company_name": "Example", "company_email": ""},
	}, header)
	if result := readMCPResult(t, status, body); result.IsError {
		t.Fatalf("result = %+v", result)
	}
	if got := m.text(`SELECT concat_ws(',', user_id, ip_address, user_agent) FROM audit_logs WHERE action = 'system.identity.update_full'`); got != "1,127.0.0.1,ai-client/1" {
		t.Errorf("audit = %s", got)
	}
	if got := m.text(`SELECT value->>'company_name' FROM system_settings WHERE key = 'system_identity'`); got != "Example" {
		t.Errorf("company = %s", got)
	}
}

// Each tool call counts for the address of its client. Else all clients share one limit.
func TestMCPCallsCountForTheirClient(t *testing.T) {
	var addresses []string
	m := newMCPTest(t, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c echo.Context) error {
			client, err := rateLimitClient(c)
			if err != nil {
				return err
			}
			addresses = append(addresses, client)
			return next(c)
		}
	})
	m.call("user", mcpserver.UserPath, "get_my_profile", nil)
	if !slices.Equal(addresses, []string{"127.0.0.1", "127.0.0.1"}) {
		t.Errorf("counted addresses = %v", addresses)
	}
}

// An AI with the key of an admin must not open a server that the admin closed.
func TestOnlyASignedInAdminSwitchesMCP(t *testing.T) {
	m := newMCPTest(t)
	m.enable(false, false)
	stored := func() string { return m.text(`SELECT value::text FROM system_settings WHERE key = 'mcp_config'`) }
	before := stored()
	for name, caller := range map[string]struct {
		header map[string]string
		want   int
	}{
		"key of an admin": {m.bearerAsKey("admin"), http.StatusForbidden},
		"user":            {sessionOf(t, 2), http.StatusForbidden},
		"viewer":          {sessionOf(t, 3), http.StatusForbidden},
		"nobody":          {nil, http.StatusUnauthorized},
	} {
		status := sendWith(m.e, http.MethodPost, "/api/system/mcp", `{"user_enabled":true,"admin_enabled":true}`, caller.header)
		if status != caller.want || stored() != before {
			t.Errorf("%s = %d, stored %s, want %d and no change", name, status, stored(), caller.want)
		}
	}
	if status := sendWith(m.e, http.MethodPost, "/api/system/mcp", `{"user_enabled":true}`, sessionOf(t, 1)); status != http.StatusOK {
		t.Errorf("admin = %d, want 200", status)
	}
	if cfg, err := model.GetMCPConfig(); err != nil || !cfg.UserEnabled || cfg.AdminEnabled {
		t.Errorf("stored = %+v (%v), want only the user server", cfg, err)
	}
	if got := m.text(`SELECT COUNT(*) FROM audit_logs WHERE action = 'system.mcp_update' AND user_id = 1`); got != "1" {
		t.Errorf("%s audit entries, want 1", got)
	}
	if status := sendWith(m.e, http.MethodGet, "/api/system/mcp", "", m.bearerAsKey("viewer")); status != http.StatusOK {
		t.Errorf("a viewer reads the address = %d, want 200", status)
	}
}

func (m *mcpTest) bearerAsKey(role string) map[string]string {
	return map[string]string{"X-API-Key": m.keys[role]}
}

// A large message ID loses digits when it passes through a float.
func TestMCPKeepsLargeNumbers(t *testing.T) {
	path := ""
	m := newMCPTest(t, instead(func(c echo.Context) { path = c.Request().URL.Path }))
	m.call("user", mcpserver.UserPath, "get_queued_message", map[string]any{"id": json.Number("9007199254740993")})
	if want := fmt.Sprintf("/api/outbox/status/%d", int64(9007199254740993)); path != want {
		t.Errorf("path = %s, want %s", path, want)
	}
}
