package service

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"charon/internal/webhooks"
)

// A receiver behind a redirect must get the whole message or count as not reached. A
// 307 and a 308 keep the message (RFC 9110). After the others a client sends a GET
// without it.
func TestRedirectNeverLosesAWebhookSilently(t *testing.T) {
	for status, delivered := range map[int]bool{301: false, 302: false, 303: false, 307: true, 308: true} {
		var received []string
		mux := http.NewServeMux()
		mux.Handle("/old", http.RedirectHandler("/new", status))
		mux.HandleFunc("/new", func(_ http.ResponseWriter, r *http.Request) {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Errorf("read body: %v", err)
			}
			received = append(received, r.Method+" "+string(body))
		})
		server := httptest.NewServer(mux)
		t.Cleanup(server.Close)

		// The real client refuses the loopback address of the test server.
		previous, client := webhookHTTPClient, *webhookHTTPClient
		client.Transport = nil
		webhookHTTPClient = &client
		logged := captureLog(t)
		deliverWebhook(&WebhookConfig{URL: server.URL + "/old"}, webhooks.Delivery{Source: "inst-1", Body: []byte("message")})
		webhookHTTPClient = previous

		want := ""
		if delivered {
			want = "POST message"
		}
		if got := strings.Join(received, ","); got != want {
			t.Errorf("status %d: the receiver got %q, want %q", status, got, want)
		}
		if named := strings.Contains(logged.String(), strconv.Itoa(status)); named == delivered {
			t.Errorf("status %d: log = %q", status, logged)
		}
	}
}
