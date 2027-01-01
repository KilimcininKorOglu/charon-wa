package helper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// countConnections starts a server that closes no connection, and counts the open ones.
func countConnections(t *testing.T, open *atomic.Int64) string {
	t.Helper()
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	server.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		switch state {
		case http.StateNew:
			open.Add(1)
		case http.StateClosed:
			open.Add(-1)
		}
	}
	server.Start()
	t.Cleanup(server.Close)
	return server.Listener.Addr().String()
}

// A user can name a new host for each file, and its server need not close a connection.
// The connections must not add up until the process has no more files.
func TestConnectionsToExternalHostsDoNotAddUp(t *testing.T) {
	var open atomic.Int64
	address := countConnections(t, &open)
	transport := mediaDownloadClient.Transport.(*http.Transport).Clone()
	transport.DialContext = func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, address)
	}
	defer transport.CloseIdleConnections()
	client := &http.Client{Transport: transport}
	for i := range 150 {
		resp, err := client.Get(fmt.Sprintf("http://host-%d.example.com/", i))
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.Copy(io.Discard, resp.Body)
		if err := errors.Join(err, resp.Body.Close()); err != nil {
			t.Fatal(err)
		}
	}

	for range 100 {
		if open.Load() <= 100 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if count := open.Load(); count > 100 {
		t.Errorf("%d connections stay open after 150 downloads, want at most 100", count)
	}
	if idle := transport.IdleConnTimeout; idle <= 0 || idle > 5*time.Minute {
		t.Errorf("an idle connection is closed after %v, want a short time", idle)
	}
}
