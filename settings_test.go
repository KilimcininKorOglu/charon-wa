package main

import (
	"errors"
	"flag"
	"maps"
	"os"
	"os/exec"
	"strings"
	"testing"
)

// startAPI runs main in a process of its own and returns its output. The databases do
// not exist, so a start that gets past the settings ends there.
func startAPI(t *testing.T, settings map[string]string) string {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// The path is the one of this test binary.
	// #nosec G204
	cmd := exec.Command(executable, "-test.run=^TestIncompleteSettingsEndTheStartAtOnce$", "start-api") // nosemgrep: go.lang.security.audit.dangerous-exec-command.dangerous-exec-command
	cmd.Dir = t.TempDir()                                                                               // without a .env file
	cmd.Env = []string{}                                                                                // not the environment of the test
	for name, value := range settings {
		cmd.Env = append(cmd.Env, name+"="+value)
	}
	output, err := cmd.CombinedOutput()
	if _, failed := errors.AsType[*exec.ExitError](err); !failed {
		t.Fatalf("the API did not end with an error: %v: %s", err, output)
	}
	return string(output)
}

// A later step changes the database and connects every WhatsApp account. A start that
// cannot succeed must end before all of them and name the setting.
func TestIncompleteSettingsEndTheStartAtOnce(t *testing.T) {
	if flag.Arg(0) == "start-api" {
		main()
		return
	}
	complete := map[string]string{
		"DATABASE_URL":       "postgres://u:p@127.0.0.1:1/a?sslmode=disable",
		"APP_DATABASE_URL":   "postgres://u:p@127.0.0.1:1/b?sslmode=disable",
		"CORS_ALLOW_ORIGINS": "https://app.example.com",
		"BASEURL":            "app.example.com",
	}
	const databaseStep = "connection refused"
	if output := startAPI(t, complete); !strings.Contains(output, databaseStep) {
		t.Errorf("complete settings: output = %q, want the database step", output)
	}
	for _, broken := range []struct{ name, value string }{
		{"DATABASE_URL", ""}, {"APP_DATABASE_URL", ""}, {"BASEURL", ""},
		{"CORS_ALLOW_ORIGINS", ""}, {"CORS_ALLOW_ORIGINS", "*"}, {"CORS_ALLOW_ORIGINS", " , "},
	} {
		settings := maps.Clone(complete)
		settings[broken.name] = broken.value
		output := startAPI(t, settings)
		if !strings.Contains(output, broken.name) || strings.Contains(output, databaseStep) {
			t.Errorf("%s=%q: output = %q, want only the name of the setting", broken.name, broken.value, output)
		}
	}
}
