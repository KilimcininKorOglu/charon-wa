package main

import (
	"database/sql"
	"io"
	"net/http"
	"strings"
	"testing"
)

// countedBody counts the bytes that the worker reads from a webhook answer.
type countedBody struct {
	io.Reader
	read int
}

func (b *countedBody) Read(p []byte) (int, error) {
	n, err := b.Reader.Read(p)
	b.read += n
	return n, err
}

func (b *countedBody) Close() error { return nil }

// fixedAnswer answers every request with one response.
type fixedAnswer struct{ response *http.Response }

func (a fixedAnswer) RoundTrip(*http.Request) (*http.Response, error) { return a.response, nil }

// The receiver of a webhook belongs to a customer. A huge error page must not
// fill the memory of the worker, which only logs the start of it.
func TestWebhookErrorPageIsNotReadWhole(t *testing.T) {
	body := &countedBody{Reader: strings.NewReader(strings.Repeat("x", 8<<20))}
	previous := workerWebhookClient
	workerWebhookClient = &http.Client{Transport: fixedAnswer{&http.Response{
		StatusCode: http.StatusInternalServerError,
		Header:     http.Header{},
		Body:       body,
	}}}
	t.Cleanup(func() { workerWebhookClient = previous })

	worker := NewWorkerInstance(WorkerConfig{
		WebhookURL: sql.NullString{String: "https://example.com/hook", Valid: true},
	}, nil)
	worker.sendWebhook(&OutboxMessage{ID: 1}, 2, "failed", "", "reason")

	if body.read == 0 || body.read > 64<<10 {
		t.Errorf("read %d bytes of the answer, want some and at most 64 KiB", body.read)
	}
}
