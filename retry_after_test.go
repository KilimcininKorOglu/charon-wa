package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"
)

type refusal struct {
	status, header int
	reset          int64
	Error          struct {
		RetryAfter int `json:"retry_after"`
	} `json:"error"`
}

// floodUntilRefused sends requests until the server answers 429.
func floodUntilRefused(t *testing.T, send func() *httptest.ResponseRecorder) refusal {
	t.Helper()
	for range 20 {
		rec := send()
		if rec.Code != http.StatusTooManyRequests {
			continue
		}
		answer := refusal{status: rec.Code}
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Fatal(err)
		}
		var err error
		if answer.header, err = strconv.Atoi(rec.Header().Get("Retry-After")); err != nil {
			t.Fatal(err)
		}
		if answer.reset, err = strconv.ParseInt(rec.Header().Get("X-RateLimit-Reset"), 10, 64); err != nil {
			t.Fatal(err)
		}
		return answer
	}
	t.Fatal("no request was refused")
	return refusal{}
}

// Many clients wait as long as Retry-After says. RFC 9110 defines it as the time
// before the next request. The server accepts 10 requests per second, and 5 logins per
// minute, which is one in 12 seconds.
func TestRefusedClientLearnsTheRealWaitingTime(t *testing.T) {
	for name, tc := range map[string]struct {
		method, path string
		wait         int
	}{
		"global limit": {http.MethodGet, "/api/me", 1},
		"login limit":  {http.MethodPost, "/login", 12},
	} {
		t.Run(name, func(t *testing.T) {
			e := newLimitedServer(t)
			if tc.path == "/api/me" {
				t.Setenv("RATE_LIMIT_BURST", "10")
				e = newServerWithLimits(t)
			}
			answer := floodUntilRefused(t, func() *httptest.ResponseRecorder {
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, httptest.NewRequest(tc.method, tc.path, nil))
				return rec
			})
			if answer.header != tc.wait || answer.Error.RetryAfter != tc.wait {
				t.Errorf("Retry-After = %d, retry_after = %d, want %d seconds", answer.header, answer.Error.RetryAfter, tc.wait)
			}
			if in := answer.reset - time.Now().Unix(); in < int64(tc.wait)-2 || in > int64(tc.wait) {
				t.Errorf("X-RateLimit-Reset is in %d seconds, want %d", in, tc.wait)
			}
		})
	}
}
