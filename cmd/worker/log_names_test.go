package main

import (
	"bytes"
	"database/sql"
	"log"
	"strings"
	"testing"
)

// captureLog collects the log until the test ends.
func captureLog(t *testing.T) *bytes.Buffer {
	t.Helper()
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	t.Cleanup(func() { log.SetOutput(output) })
	return logged
}

// The worker logs the receiver for each message. Many receivers take a token in the URL
// as the only login, and everybody who can read the log could use it.
func TestCallbackHidesTheLoginOfItsReceiver(t *testing.T) {
	for url, host := range map[string]string{
		"http://user:synthpass@127.0.0.1:9/hook?token=synthtoken": "http://127.0.0.1:9", // the client refuses the address
		"http://user:synthpass@example.com:synthport/":            "",
	} {
		logged := captureLog(t)
		w := NewWorkerInstance(WorkerConfig{WorkerName: "w", WebhookURL: sql.NullString{String: url, Valid: true}}, nil)
		w.postCallback(callbacks(), 0, []byte("{}"))
		if text := logged.String(); text == "" || strings.Contains(text, "synth") || strings.Contains(text, "user") || !strings.Contains(text, host) {
			t.Errorf("log = %q, want the host %q and no login", text, host)
		}
	}
}

// A user chooses the name, the application and the circle of a worker config. A line
// break in them must not start a log line that looks like a message of the system.
func TestConfigNamesCannotForgeALogLine(t *testing.T) {
	useWorkerDatabase(t)
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	m := NewWorkerManager(NewCharonClient("http://127.0.0.1:1", "key"))
	config := WorkerConfig{ID: 1, WorkerName: "w\nFORGED1", Application: "a\nFORGED2", Circle: "c\nFORGED3", IntervalSeconds: 60}

	m.applyConfig(config)
	config.Circle = "d\nFORGED3"
	m.applyConfig(config)
	m.Stop()
	log.SetOutput(output)

	text := logged.String()
	for _, want := range []string{"wFORGED1", "aFORGED2", "cFORGED3", "Config changed"} {
		if !strings.Contains(text, want) {
			t.Errorf("the log does not hold %q: %q", want, text)
		}
	}
	if strings.Contains(text, "\nFORGED") {
		t.Errorf("a name starts a line of its own: %q", text)
	}
}
