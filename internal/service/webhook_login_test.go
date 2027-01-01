package service

import (
	"strings"
	"testing"
)

// Many receivers take a token in the URL as the only login. Everybody who can read the
// log could use it.
func TestFailedWebhookHidesItsLogin(t *testing.T) {
	logged := captureLog(t)
	for _, url := range []string{
		"http://user:synthpass@127.0.0.1:9/hook?token=synthtoken", // the client refuses the address
		"http://user:synthpass@example.com:synthport/",
	} {
		logged.Reset()
		postWebhookOnce(url, []byte("{}"), "", "", "a", 1)
		if text := logged.String(); text == "" || strings.Contains(text, "synth") || strings.Contains(text, "user") {
			t.Errorf("log = %q, want the error without the login", text)
		}
	}
}
