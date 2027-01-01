package main

import (
	"net/http"
	"os"
	"testing"
)

// A file name can hold a percent sign, which an address carries as %25. The server must
// decode the address once: a second time changes the name or fails.
func TestStaticFileNameIsDecodedOnce(t *testing.T) {
	e := newCacheTestServer(t, "1000")
	for name, content := range map[string]string{
		"100%.txt": "percent", "a%41.txt": "literal", "aA.txt": "other", "b c@.txt": "space",
	} {
		if err := os.WriteFile("uploads/"+name, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range map[string]struct {
		status int
		body   string
	}{
		"/uploads/100%25.txt":                  {http.StatusOK, "percent"},
		"/uploads/a%2541.txt":                  {http.StatusOK, "literal"},
		"/uploads/aA.txt":                      {http.StatusOK, "other"},
		"/uploads/b%20c%40.txt":                {http.StatusOK, "space"},
		"/uploads/%25zz":                       {http.StatusNotFound, ""},
		"/assets/%25":                          {http.StatusNotFound, ""},
		"/uploads/%2e%2e/web/dist/index.html":  {http.StatusNotFound, ""},
		"/uploads/%252e%252e/web/dist/app.css": {http.StatusNotFound, ""},
		"/uploads/..%2fweb/dist/index.html":    {http.StatusNotFound, ""},
	} {
		rec := serveGet(e, path, nil)
		if rec.Code != want.status || (want.body != "" && rec.Body.String() != want.body) {
			t.Errorf("%s: %d %q, want %d %q", path, rec.Code, rec.Body, want.status, want.body)
		}
	}
}
