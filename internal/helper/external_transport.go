package helper

import (
	"net/http"
	"time"
)

// NewExternalTransport returns the transport of a client for hosts that a user names.
// The limits have the values of http.DefaultTransport. Without them a connection stays
// open until the other server closes it, and each new host name adds one.
func NewExternalTransport() *http.Transport {
	return &http.Transport{
		DialContext:     SSRFSafeDialContext,
		MaxIdleConns:    100,
		IdleConnTimeout: 90 * time.Second,
	}
}
