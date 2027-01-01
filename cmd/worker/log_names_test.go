package main

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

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
