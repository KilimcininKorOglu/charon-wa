package main

import (
	"net/http"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/labstack/echo/v4"
)

// A client owns a whole /64 network of IPv6 and can use a new address of it for
// each request. IPv4 clients have one address each.
func TestRateLimitsCountAnIPv6NetworkAsOneClient(t *testing.T) {
	for name, tc := range map[string]struct {
		addresses [2]string
		oneClient bool
	}{
		"one IPv6 network":             {[2]string{"2001:db8:0:1::1", "2001:db8:0:1:ffff::2"}, true},
		"two IPv6 networks":            {[2]string{"2001:db8:0:1::1", "2001:db8:0:2::1"}, false},
		"two IPv4 addresses":           {[2]string{"192.0.2.1", "192.0.2.2"}, false},
		"two mapped IPv4 addresses":    {[2]string{"::ffff:192.0.2.1", "::ffff:192.0.2.2"}, false},
		"an IPv4 address in two forms": {[2]string{"192.0.2.1", "::ffff:192.0.2.1"}, true},
		"one address, two zones":       {[2]string{"fe80::1%en0", "fe80::1%en1"}, true},
	} {
		t.Run(name, func(t *testing.T) {
			e := newLimitedServer(t)
			e.IPExtractor = echo.ExtractIPDirect()
			login := func(address string) int {
				req := httptest.NewRequest(http.MethodPost, "/login", nil)
				req.RemoteAddr = netip.AddrPortFrom(netip.MustParseAddr(address), 1234).String()
				rec := httptest.NewRecorder()
				e.ServeHTTP(rec, req)
				return rec.Code
			}
			for range 5 {
				if status := login(tc.addresses[0]); status != http.StatusBadRequest {
					t.Fatalf("status = %d, want 400 from the handler", status)
				}
			}
			if limited := login(tc.addresses[1]) == http.StatusTooManyRequests; limited != tc.oneClient {
				t.Errorf("the second address is limited = %v, want %v", limited, tc.oneClient)
			}
		})
	}
}

// The System page sends 11 requests at once. Without room for them a part of it stays empty.
func TestDefaultRateLimitLetsAPageLoad(t *testing.T) {
	t.Setenv("RATE_LIMIT_BURST", "")
	t.Setenv("RATE_LIMIT_PER_SECOND", "1")
	e := echo.New()
	e.IPExtractor = echo.ExtractIPDirect()
	setupRateLimiter(e)
	e.GET("/", func(c echo.Context) error { return c.NoContent(http.StatusOK) })
	for request := range 11 {
		if rec := serveGet(e, "/", nil); rec.Code != http.StatusOK {
			t.Fatalf("request %d = %d, want 200", request+1, rec.Code)
		}
	}
}

// A page of the web UI loads up to 24 files at once, and it stops working when one of them
// is refused. The files must also leave the whole limit to the requests of the page.
func TestFilesOfThePagesAreNotLimited(t *testing.T) {
	e := newCacheTestServer(t, "1")
	for request := range 40 {
		if rec := serveGet(e, "/assets/index-abc.js", nil); rec.Code != http.StatusOK {
			t.Fatalf("file request %d = %d, want 200", request+1, rec.Code)
		}
	}
	if rec := serveGet(e, "/api", nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("first API request = %d, want 401 from the login check", rec.Code)
	}
	for _, path := range []string{"/api", "/instances", "/assetsx", "/uploads/assets/x.webp"} {
		if rec := serveGet(e, path, nil); rec.Code != http.StatusTooManyRequests {
			t.Errorf("%s over the limit = %d, want 429", path, rec.Code)
		}
	}
}

// The global limit must count in the same way as the one of the login.
func TestGlobalRateLimitCountsAnIPv6Network(t *testing.T) {
	t.Setenv("RATE_LIMIT_BURST", "1")
	t.Setenv("RATE_LIMIT_PER_SECOND", "1")
	e := echo.New()
	e.IPExtractor = echo.ExtractIPDirect()
	setupRateLimiter(e)
	e.GET("/", func(c echo.Context) error { return c.NoContent(http.StatusOK) })
	var last int
	for _, address := range []string{"[2001:db8::1]:1", "[2001:db8::2]:1"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.RemoteAddr = address
		rec := httptest.NewRecorder()
		e.ServeHTTP(rec, req)
		last = rec.Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("second address of the network: status = %d, want 429", last)
	}
}
