package main

import "net/http"

// waitingTransport holds every request back until release is closed.
type waitingTransport struct{ release <-chan struct{} }

func (w waitingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-w.release
	return http.DefaultTransport.RoundTrip(r)
}
