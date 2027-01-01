package helper

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// serveMedia answers the downloads with the handler.
func serveMedia(t *testing.T, handle http.HandlerFunc) {
	t.Helper()
	server := httptest.NewServer(handle)
	t.Cleanup(server.Close)
	useMediaServer(t, server.Listener.Addr().String())
}

// useMediaServer sends every download to the address, which the real client refuses.
func useMediaServer(t *testing.T, address string) {
	t.Helper()
	previous := mediaDownloadClient
	t.Cleanup(func() { mediaDownloadClient = previous })
	mediaDownloadClient = &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, address)
		},
	}}
}

// requireMediaURLError downloads a file and expects an error that the client can read.
func requireMediaURLError(t *testing.T, reason string) {
	t.Helper()
	reservation := ReserveMedia(7)
	t.Cleanup(reservation.Release)
	_, _, err := DownloadFile(t.Context(), zerosURL, limitOf(megabyte), reservation)
	unusable, ok := errors.AsType[*MediaURLError](err)
	if !ok {
		t.Fatalf("error = %v, want a MediaURLError", err)
	}
	if !strings.Contains(unusable.Reason, reason) {
		t.Errorf("reason = %q, want %q", unusable.Reason, reason)
	}
}

// The client can correct its URL only when it learns why the download failed.
func TestFailedDownloadNamesItsReason(t *testing.T) {
	t.Run("missing file", func(t *testing.T) {
		serveMedia(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
		requireMediaURLError(t, "404")
	})
	t.Run("empty file", func(t *testing.T) {
		serveMedia(t, func(http.ResponseWriter, *http.Request) {})
		requireMediaURLError(t, "empty")
	})
	t.Run("broken download", func(t *testing.T) {
		serveMedia(t, func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Length", "100")
			if _, err := w.Write([]byte("part")); err != nil {
				t.Errorf("write: %v", err)
			}
		})
		requireMediaURLError(t, "whole file")
	})
	t.Run("unreachable server", func(t *testing.T) {
		server := httptest.NewServer(http.NotFoundHandler())
		server.Close()
		useMediaServer(t, server.Listener.Addr().String())
		requireMediaURLError(t, "reached")
	})
}
