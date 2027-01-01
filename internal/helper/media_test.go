package helper

import (
	"compress/gzip"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The recipient must get the bytes of the file, also from a server that
// compresses its answers.
func TestDownloadReturnsTheUncompressedFile(t *testing.T) {
	const file = "%PDF-1.7 synthetic"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			t.Error("the request does not accept gzip, so the test covers nothing")
		}
		w.Header().Set("Content-Encoding", "gzip")
		compressed := gzip.NewWriter(w)
		if _, err := compressed.Write([]byte(file)); err != nil {
			t.Errorf("write: %v", err)
		}
		if err := compressed.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	}))
	t.Cleanup(server.Close)

	req, err := newDownloadRequest(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	// The real client refuses the loopback address of the test server.
	resp, err := server.Client().Do(req)
	if err != nil {
		t.Fatal(err)
	}
	data, err := readDownloadBody(resp)
	if err != nil {
		t.Fatal(err)
	}
	if err := resp.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if string(data) != file {
		t.Errorf("downloaded %q, want %q", data, file)
	}
}
