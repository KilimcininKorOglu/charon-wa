package service

import (
	"strings"
	"testing"
	"time"
)

// Go knows no unit for days. An operator who writes 1d must not get sessions of seven
// days in silence, and no value may create sessions that have already expired.
func TestInvalidSessionExpiryIsReported(t *testing.T) {
	previous := sessionExpiry
	t.Cleanup(func() { sessionExpiry = previous })
	logged := captureLog(t)
	const standard = 168 * time.Hour
	for text, want := range map[string]time.Duration{
		"": standard, "24h": 24 * time.Hour, "90m": 90 * time.Minute,
		"1d": 0, "30": 0, "0": 0, "0s": 0, "-1h": 0,
	} {
		sessionExpiry = standard
		logged.Reset()
		t.Setenv("SESSION_EXPIRY", text)
		InitSessionConfig()
		valid := want != 0
		if !valid {
			want = standard
		}
		if sessionExpiry != want {
			t.Errorf("%q: expiry = %v, want %v", text, sessionExpiry, want)
		}
		if reported := strings.Contains(logged.String(), "SESSION_EXPIRY"); reported == valid {
			t.Errorf("%q: reported = %v: %q", text, reported, logged)
		}
	}
}
