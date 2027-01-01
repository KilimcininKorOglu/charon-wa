package main

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// accessLogLine sends a request and returns its entry of the access log.
func accessLogLine(t *testing.T, uri, requestID string) []byte {
	t.Helper()
	e := newLimitedServer(t)
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RequestURI = uri
	req.Header.Set("X-Request-ID", requestID)

	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	defer log.SetOutput(output)
	e.ServeHTTP(httptest.NewRecorder(), req)
	_, line, found := strings.Cut(logged.String(), "{")
	if !found {
		t.Fatalf("no entry in %q", logged)
	}
	return []byte("{" + line)
}

// The client chooses the URI and the request ID. They must not hide the request from a
// log parser, nor add a field that replaces the real address.
func TestClientCannotForgeTheAccessLog(t *testing.T) {
	for _, text := range []string{`/x?a"b`, `/x?"}`, `/x?","remote_ip":"192.0.2.9","z":"`, `/x?a&b<c>\`} {
		for name, line := range map[string][]byte{"uri": accessLogLine(t, text, "id"), "request_id": accessLogLine(t, "/x", text)} {
			entry := map[string]any{}
			if err := json.Unmarshal(line, &entry); err != nil {
				t.Errorf("%s %s: %v: %s", name, text, err, line)
				continue
			}
			if entry[name] != text || entry["remote_ip"] == "192.0.2.9" || len(entry) != 9 {
				t.Errorf("%s %s: entry = %v", name, text, entry)
			}
		}
	}
}
