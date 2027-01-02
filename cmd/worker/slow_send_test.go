package main

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"testing/synctest"
	"time"
)

// slowAPI answers every request with success after a delay, unless the caller
// stops waiting.
type slowAPI time.Duration

func (delay slowAPI) RoundTrip(req *http.Request) (*http.Response, error) {
	select {
	case <-time.After(time.Duration(delay)):
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(`{"success":true}`))}, nil
	case <-req.Context().Done():
		return nil, req.Context().Err()
	}
}

// Before it sends, the API may download the file for 30 seconds and simulate the
// typing for 32. With the upload to WhatsApp, a send of two minutes is regular,
// and the worker must learn its real result.
func TestWorkerWaitsForASlowSend(t *testing.T) {
	previous := http.DefaultTransport
	http.DefaultTransport = slowAPI(2 * time.Minute)
	t.Cleanup(func() { http.DefaultTransport = previous })

	synctest.Test(t, func(t *testing.T) {
		client := NewCharonClient("http://api.example.com", "key")
		sent, reason, err := client.SendMessage(context.Background(), "of-7", "905550000000", "a long text")
		if err != nil || !sent {
			t.Errorf("sent = %v, reason %q, error %v; want the success of the API", sent, reason, err)
		}
	})
}
