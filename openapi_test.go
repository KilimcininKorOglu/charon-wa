package main

import (
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"slices"
	"strings"
	"testing"

	"charon/internal/ws"

	"github.com/labstack/echo/v4"
)

var apiMethods = []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete}

// documentedRoutes lists the operations of the OpenAPI file as "GET /path/{}".
func documentedRoutes(t *testing.T) map[string]bool {
	t.Helper()
	raw, err := os.ReadFile("api_docs/openapi.json")
	if err != nil {
		t.Fatal(err)
	}
	var spec struct {
		Paths map[string]map[string]json.RawMessage `json:"paths"`
	}
	if err := json.Unmarshal(raw, &spec); err != nil {
		t.Fatal(err)
	}
	parameter := regexp.MustCompile(`\{[^}]+\}`)
	routes := map[string]bool{}
	for path, operations := range spec.Paths {
		for method := range operations {
			if method = strings.ToUpper(method); slices.Contains(apiMethods, method) {
				routes[method+" "+parameter.ReplaceAllString(path, "{}")] = true
			}
		}
	}
	return routes
}

// servedRoutes lists the routes of the server in the same form.
func servedRoutes() map[string]bool {
	// main registers these four next to registerAPIRoutes. GET / is the page of
	// the UI and no part of the API.
	routes := map[string]bool{"POST /login": true, "POST /logout": true, "GET /ws": true, "GET /health": true}
	parameter := regexp.MustCompile(`:[^/]+`)
	e := echo.New()
	registerAPIRoutes(e, e.Group("/api"), ws.NewHub())
	for _, route := range e.Routes() {
		if slices.Contains(apiMethods, route.Method) {
			routes[route.Method+" "+parameter.ReplaceAllString(route.Path, "{}")] = true
		}
	}
	return routes
}

// Clients are generated from the OpenAPI file, so it must list exactly the
// routes of the server. The names of the path parameters can differ.
func TestOpenAPIFileListsTheRealRoutes(t *testing.T) {
	documented, served := documentedRoutes(t), servedRoutes()
	for route := range served {
		if !documented[route] {
			t.Errorf("%s is missing in the OpenAPI file", route)
		}
	}
	for route := range documented {
		if !served[route] {
			t.Errorf("%s is in the OpenAPI file, but the server has no such route", route)
		}
	}
}
