package helper

import (
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// secretURL holds a synthetic login in each part that can carry one.
const secretURL = "http://user:synthpass@8.8.8.8/hook/synthpath?token=synthtoken#synthpart"

// requireNoSecret fails the test when the text holds a part of secretURL other than the
// host, which the operator needs.
func requireNoSecret(t *testing.T, what, text string) {
	t.Helper()
	if strings.Contains(text, "synth") || strings.Contains(text, "user") {
		t.Errorf("%s holds a login: %q", what, text)
	}
	if !strings.Contains(text, "http://8.8.8.8") {
		t.Errorf("%s does not name the host: %q", what, text)
	}
}

func TestLogNamesOnlyTheHostOfAURL(t *testing.T) {
	requireNoSecret(t, "the URL", LogURL(secretURL))
	for _, invalid := range []string{"", "synthtoken", "http://%zz:synthpass@", "/synthtoken"} {
		if got := LogURL(invalid); strings.Contains(got, "synth") || got == "" {
			t.Errorf("LogURL(%q) = %q, want a text without the value", invalid, got)
		}
	}
	plain := errors.New("plain")
	if got := HideURL(plain); !errors.Is(got, plain) {
		t.Errorf("another error became %v", got)
	}
}

// The log and the answer of a failed download must not show the login of the user.
func TestFailedDownloadHidesTheLogin(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	useMediaServer(t, listener.Addr().String())
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	reservation := ReserveMedia(7)
	t.Cleanup(reservation.Release)
	_, _, err = DownloadFile(t.Context(), secretURL, limitOf(megabyte), reservation)
	if err == nil {
		t.Fatal("the closed server sent a file")
	}
	requireNoSecret(t, "the error", err.Error())

	_, _, err = DownloadFile(t.Context(), "http://user:synthpass@8.8.8.8:synthport/", limitOf(megabyte), reservation)
	if err == nil || strings.Contains(err.Error(), "synth") {
		t.Errorf("error of an invalid URL = %v, want one without the URL", err)
	}
}

// The client repeats the headers of the first request to the host behind a redirect.
func TestRedirectTargetGetsNoLogin(t *testing.T) {
	referers := make(chan string, 2)
	serveMedia(t, func(w http.ResponseWriter, r *http.Request) {
		referers <- r.Header.Get("Referer")
		if r.Host == "8.8.8.8" {
			w.Header().Set("Location", "http://8.8.4.4/file.bin")
			w.WriteHeader(http.StatusFound)
			return
		}
		if _, err := w.Write([]byte("file")); err != nil {
			t.Errorf("write: %v", err)
		}
	})
	reservation := ReserveMedia(7)
	t.Cleanup(reservation.Release)
	if _, _, err := DownloadFile(t.Context(), secretURL, limitOf(megabyte), reservation); err != nil {
		t.Fatal(err)
	}
	requireNoSecret(t, "the Referer of the first request", <-referers)
	requireNoSecret(t, "the Referer of the redirect", <-referers)
}

// The download still has the login that the file server needs.
func TestDownloadSendsTheLoginToItsServer(t *testing.T) {
	req, err := newDownloadRequest(t.Context(), secretURL)
	if err != nil {
		t.Fatal(err)
	}
	if got := req.URL.String(); got != secretURL {
		t.Errorf("URL = %q, want %q", got, secretURL)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, password, ok := r.BasicAuth(); !ok || password != "synthpass" || r.URL.Query().Get("token") != "synthtoken" {
			t.Errorf("the server got no login: %v", r.URL)
		}
	}))
	t.Cleanup(server.Close)
	useMediaServer(t, server.Listener.Addr().String())
	resp, err := mediaDownloadClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
}
