package main

import (
	"slices"
	"testing"
)

// The answers carry the login of the user, so each origin must be written out. Echo
// reads * and ? also inside an entry.
func TestCORSOriginNeedsAnExactValue(t *testing.T) {
	for origin, valid := range map[string]bool{
		"https://app.example.com":   true,
		"http://localhost:5173":     true,
		"*":                         false,
		"https://*":                 false,
		"https://*.example.com":     false,
		"https://app.example.com*":  false,
		"https://ap?.example.com":   false,
		"app.example.com":           false,
		"ftp://app.example.com":     false,
		"javascript://example.com/": false,
	} {
		t.Setenv("CORS_ALLOW_ORIGINS", origin)
		if _, err := parseCORSOrigins(); (err == nil) != valid {
			t.Errorf("%s: error = %v, want valid = %v", origin, err, valid)
		}
	}
}

// An operator copies the address of the site. RFC 6454 defines what a browser sends as
// its origin: no path, no default port and a host in lower case. The server compares the
// texts, so another form would let no browser open a WebSocket.
func TestCORSOriginIsComparedAsABrowserSendsIt(t *testing.T) {
	for entry, want := range map[string]string{
		"https://app.example.com/":              "https://app.example.com",
		"https://app.example.com/ui/":           "https://app.example.com",
		"https://App.Example.com":               "https://app.example.com",
		"HTTPS://app.example.com:443":           "https://app.example.com",
		"http://app.example.com:80/":            "http://app.example.com",
		"http://app.example.com:443":            "http://app.example.com:443",
		"https://app.example.com:8443":          "https://app.example.com:8443",
		"https://user:secret@app.example.com/x": "https://app.example.com",
		"http://[::1]:5173/":                    "http://[::1]:5173",
		"http://[::1]:80":                       "http://[::1]",
		"https:///ui":                           "",
		"https://":                              "",
		"https://şirket.example.com":            "",
	} {
		t.Setenv("CORS_ALLOW_ORIGINS", entry)
		got, err := parseCORSOrigins()
		if (err == nil) != (want != "") {
			t.Errorf("%s: error = %v", entry, err)
		}
		if err == nil && !slices.Equal(got, []string{want}) {
			t.Errorf("%s: origin = %q, want %q", entry, got, want)
		}
	}
}
