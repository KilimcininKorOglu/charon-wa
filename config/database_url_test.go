package config

import (
	"strings"
	"testing"
)

// Generated passwords often hold characters that a URL needs in another form. The
// operator must learn which variable is wrong, and the log must not show the password.
func TestInvalidDatabaseURLHidesThePassword(t *testing.T) {
	for _, password := range []string{"Synth%Pass1", "Synth/Pass1", "Synth Pass1", "Synth#Pass1", "Synth?Pass1"} {
		err := CheckDatabaseURL("APP_DATABASE_URL", "postgres://charon:"+password+"@127.0.0.1:1/charon?sslmode=disable")
		if err == nil {
			t.Errorf("%q: no error", password)
			continue
		}
		if text := err.Error(); !strings.Contains(text, "APP_DATABASE_URL") || strings.Contains(text, "Synth") || strings.Contains(text, "Pass1") {
			t.Errorf("%q: error = %q, want the variable without the password", password, text)
		}
	}
	for _, url := range []string{
		"postgres://charon:Synth%25Pass1@127.0.0.1:1/charon?sslmode=disable",
		"postgresql://charon@db.example.com/charon",
		"host=127.0.0.1 user=charon password=x dbname=charon sslmode=disable",
	} {
		if err := CheckDatabaseURL("APP_DATABASE_URL", url); err != nil {
			t.Errorf("%s: %v", url, err)
		}
	}
}
