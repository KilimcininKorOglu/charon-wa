package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strings"
	"testing"

	customMiddleware "charon/internal/middleware"
	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

// uploadRoutes lists the routes that take a file by the OpenAPI file, in the form
// "POST /path/{}".
func uploadRoutes(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("api_docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]struct {
			Post struct {
				RequestBody struct {
					Content map[string]json.RawMessage `json:"content"`
				} `json:"requestBody"`
			} `json:"post"`
		} `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	routes := map[string]bool{}
	for path, item := range spec.Paths {
		if _, ok := item.Post.RequestBody.Content[echo.MIMEMultipartForm]; ok {
			routes["POST "+parameter.ReplaceAllString(path, "{}")] = true
		}
	}
	if len(routes) == 0 {
		t.Fatal("the OpenAPI file names no upload")
	}
	return routes
}

// newLimitedServer returns the API with its real middleware and routes.
func newLimitedServer(t *testing.T) *echo.Echo {
	t.Helper()
	t.Setenv("CORS_ALLOW_ORIGINS", "https://example.com")
	t.Setenv("RATE_LIMIT_BURST", "1000")
	return newServerWithLimits(t)
}

// newServerWithLimits builds the server from the settings of the test.
func newServerWithLimits(t *testing.T) *echo.Echo {
	t.Helper()
	e := echo.New()
	e.HTTPErrorHandler = httpErrorHandler
	setupMiddleware(e)
	registerAuthRoutes(e)
	registerAPIRoutes(e, e.Group("/api", customMiddleware.SessionOrAPIKeyMiddleware()), ws.NewHub())
	return e
}

// unreadJSON is a JSON body with one text of the size. It counts the bytes that the
// server reads.
type unreadJSON struct {
	io.Reader
	read int
}

func newJSON(size int) *unreadJSON {
	return &unreadJSON{Reader: strings.NewReader(`{"username":"` + strings.Repeat("a", size) + `"}`)}
}

func (r *unreadJSON) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	r.read += n
	return n, err
}

func sendJSON(e *echo.Echo, method, path string, size, contentLength int) (status, read int) {
	body := newJSON(size)
	req := httptest.NewRequest(method, path, body)
	req.ContentLength = int64(contentLength)
	req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	return rec.Code, body.read
}

// A JSON body is kept in memory as a whole. Only a route that takes a file, or a
// batch of 1000 messages, may accept a large one. The request has no login, so an
// accepted body gets the 401 of the next check.
func TestOnlyUploadsMayBeLarge(t *testing.T) {
	uploads := uploadRoutes(t)
	e := newLimitedServer(t)
	parameter := regexp.MustCompile(`:[^/]+`)
	for _, route := range e.Routes() {
		if route.Method != http.MethodPost && route.Method != http.MethodPut && route.Method != http.MethodPatch {
			continue
		}
		name := route.Method + " " + parameter.ReplaceAllString(route.Path, "{}")
		want := http.StatusRequestEntityTooLarge
		if uploads[name] || name == "POST /api/outbox/enqueue-batch" {
			want = http.StatusUnauthorized
		}
		if got, _ := sendJSON(e, route.Method, parameter.ReplaceAllString(route.Path, "1"), 2<<20, 2<<20); got != want {
			t.Errorf("%s with 2 MB: status = %d, want %d", name, got, want)
		}
	}
	if got, _ := sendJSON(e, http.MethodPost, "/api/outbox/enqueue-batch", 11<<20, 11<<20); got != http.StatusRequestEntityTooLarge {
		t.Errorf("batch with 11 MB: status = %d, want 413", got)
	}
}

// Everybody can send a login. A request need not name the size of its body, and the
// server must stop to read such a body at the limit too.
func TestLoginReadsNoLargeBody(t *testing.T) {
	e := newLimitedServer(t)
	for name, contentLength := range map[string]int{"known size": 5 << 20, "unknown size": -1} {
		status, read := sendJSON(e, http.MethodPost, "/login", 5<<20, contentLength)
		if status/100 != 4 || read > 2<<20 {
			t.Errorf("%s: status = %d after %d bytes, want a refusal after about 1 MB", name, status, read)
		}
	}
	if status, _ := sendJSON(e, http.MethodPost, "/login", 1000, -1); status != http.StatusBadRequest {
		t.Errorf("login without a password: status = %d, want 400", status)
	}
}

// The name of a route in the list of large bodies must match a real route, else the
// small limit holds and the upload fails.
func TestLargeBodyRoutesExist(t *testing.T) {
	served := map[string]bool{}
	for _, route := range newLimitedServer(t).Routes() {
		served[fmt.Sprintf("%s %s", route.Method, route.Path)] = true
	}
	for path := range largeBodies {
		if !served["POST "+path] {
			t.Errorf("no route POST %s", path)
		}
	}
}
