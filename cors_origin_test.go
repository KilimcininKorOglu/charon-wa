package main

import "testing"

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
		if err := checkCORSOrigin(origin); (err == nil) != valid {
			t.Errorf("%s: error = %v, want valid = %v", origin, err, valid)
		}
	}
}
