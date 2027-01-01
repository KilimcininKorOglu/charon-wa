package main

import (
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"charon/database"

	"github.com/labstack/echo/v4"
)

const browserAccept = "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8"

// useUnreachableDatabase replaces the application pools with one that fails.
func useUnreachableDatabase(t *testing.T) {
	t.Helper()
	db, err := sql.Open("postgres", "postgres://u:p@127.0.0.1:1/x?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	previousApp, previousOutbox := database.AppDB, database.OutboxDB
	database.AppDB, database.OutboxDB = db, db
	t.Cleanup(func() {
		database.AppDB, database.OutboxDB = previousApp, previousOutbox
		if err := db.Close(); err != nil {
			t.Errorf("close database: %v", err)
		}
	})
}

// Anyone can call the health check, and the error of the database driver names
// the host. The reason belongs into the log of the server.
func TestHealthCheckHidesTheDatabaseError(t *testing.T) {
	useUnreachableDatabase(t)
	var logged strings.Builder
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })

	rec := httptest.NewRecorder()
	if err := healthCheckHandler(echo.New().NewContext(httptest.NewRequest(http.MethodGet, "/health", nil), rec)); err != nil {
		t.Fatal(err)
	}
	var body struct {
		Checks map[string]string `json:"checks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusServiceUnavailable || body.Checks["app_db"] != "unhealthy" {
		t.Errorf("answer = %d %q, want 503 with unhealthy only", rec.Code, body.Checks["app_db"])
	}
	if !strings.Contains(logged.String(), "127.0.0.1:1") {
		t.Errorf("log = %q, want the reason", logged.String())
	}
}

// A person who opens the site address must see the web UI. Monitors use the same
// address since before /health existed, so they must still learn that a
// database is down.
func TestSiteAddressServesBrowsersAndMonitors(t *testing.T) {
	useUnreachableDatabase(t)
	t.Chdir(t.TempDir())
	if err := os.MkdirAll(filepath.Join("web", "dist"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("web", "dist", "index.html"), []byte("<title>UI</title>"), 0o600); err != nil {
		t.Fatal(err)
	}

	e := echo.New()
	e.Use(cacheHeaders)
	registerHealthRoutes(e)
	registerSPARoutes(e)
	get := func(path, accept string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", accept)
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		return rec
	}

	for name, tc := range map[string]struct {
		path, accept string
		status       int
		body         string
	}{
		"browser":              {"/", browserAccept, http.StatusOK, "<title>UI</title>"},
		"curl":                 {"/", "*/*", http.StatusServiceUnavailable, `"checks"`},
		"client without type":  {"/", "", http.StatusServiceUnavailable, `"checks"`},
		"health address":       {"/health", "*/*", http.StatusServiceUnavailable, `"checks"`},
		"health in a browser":  {"/health", browserAccept, http.StatusServiceUnavailable, `"checks"`},
		"other page of the UI": {"/instances", browserAccept, http.StatusOK, "<title>UI</title>"},
	} {
		rec := get(tc.path, tc.accept)
		if rec.Code != tc.status || !strings.Contains(rec.Body.String(), tc.body) {
			t.Errorf("%s: %d %q, want %d with %q", name, rec.Code, rec.Body, tc.status, tc.body)
		}
		if got := rec.Header().Get("Cache-Control"); tc.path != "/instances" && got != "no-store" {
			t.Errorf("%s: Cache-Control = %q, want no-store", name, got)
		}
	}

	if err := os.Remove(filepath.Join("web", "dist", "index.html")); err != nil {
		t.Fatal(err)
	}
	if rec := get("/", browserAccept); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("browser without UI files: status = %d, want 503", rec.Code)
	}
}
