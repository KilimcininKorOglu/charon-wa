package helper

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

const megabyte = 1 << 20

// zeros is an endless file without content.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// serveZeros sends a compressed file, so the client does not know its size. It points
// the download client at the local server, because the real one refuses it.
func serveZeros(t *testing.T, size int64) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Encoding", "gzip")
		compressed := gzip.NewWriter(w)
		// A client that stops early breaks the connection, which is what some tests want.
		if _, err := io.CopyN(compressed, zeros{}, size); err == nil {
			if err := compressed.Close(); err != nil {
				t.Logf("close: %v", err)
			}
		}
	}))
	t.Cleanup(server.Close)
	previous := mediaDownloadClient
	t.Cleanup(func() { mediaDownloadClient = previous })
	mediaDownloadClient = &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		DialContext: func(ctx context.Context, network, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, network, server.Listener.Addr().String())
		},
	}}
}

func useBudget(t *testing.T, total, perUser int64) {
	t.Helper()
	previous := downloads
	downloads = newMediaBudget(total, perUser)
	t.Cleanup(func() { downloads = previous })
}

func limitOf(size int) func(string) int { return func(string) int { return size } }

// 8.8.8.8 passes the address check; the test client connects to the local server.
const zerosURL = "http://8.8.8.8/file.bin"

// download keeps its file in memory until the returned reservation is released.
func download(t *testing.T, user int64) (*MediaReservation, error) {
	t.Helper()
	reservation := ReserveMedia(user)
	t.Cleanup(reservation.Release)
	_, _, err := DownloadFile(t.Context(), zerosURL, limitOf(maxDownloadSize), reservation)
	return reservation, err
}

// A few small requests must not fill the memory of the server. Neither one user nor
// all users together can hold more than the limit, and the memory comes back.
func TestDownloadsShareALimitedMemory(t *testing.T) {
	serveZeros(t, 3*megabyte)
	useBudget(t, 10*megabyte, 4*megabyte)

	first, err := download(t, 1)
	if err != nil {
		t.Fatal(err)
	}
	refused, err := download(t, 1)
	if !errors.Is(err, ErrMediaBusy) {
		t.Errorf("second file of a user: %v, want ErrMediaBusy", err)
	}
	refused.Release()
	for user := int64(2); user <= 3; user++ {
		if _, err := download(t, user); err != nil {
			t.Errorf("user %d: %v, want a download beside the others", user, err)
		}
	}
	refused, err = download(t, 4)
	if !errors.Is(err, ErrMediaBusy) {
		t.Errorf("file above the limit of all users: %v, want ErrMediaBusy", err)
	}
	refused.Release()

	first.Release()
	if _, err := download(t, 1); err != nil {
		t.Errorf("after the first send: %v, want a download", err)
	}
}

// The limit of the media type applies while the file arrives, not after it.
func TestDownloadStopsAtTheLimitOfItsType(t *testing.T) {
	serveZeros(t, 50*megabyte)
	reservation := ReserveMedia(1)
	t.Cleanup(reservation.Release)
	_, _, err := DownloadFile(t.Context(), zerosURL, limitOf(megabyte), reservation)
	if !errors.Is(err, ErrFileTooLarge) {
		t.Errorf("error = %v, want ErrFileTooLarge", err)
	}
	if reservation.taken > 2*megabyte {
		t.Errorf("%d bytes were kept in memory, want about 1 MB", reservation.taken)
	}
}

// The default limits must accept the largest document, and must call a larger one too
// large. "Busy" would make a client send the same request again forever.
func TestLargestDocumentFitsTheDefaultLimits(t *testing.T) {
	for size, want := range map[int64]error{maxDownloadSize: nil, maxDownloadSize + 1: ErrFileTooLarge} {
		serveZeros(t, size)
		reservation, err := download(t, 1)
		if !errors.Is(err, want) {
			t.Errorf("%d bytes: %v, want %v", size, err, want)
		}
		reservation.Release()
	}
}

// A client that is gone needs no file.
func TestDownloadEndsWithTheRequest(t *testing.T) {
	serveZeros(t, megabyte)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	reservation := ReserveMedia(1)
	t.Cleanup(reservation.Release)
	if _, _, err := DownloadFile(ctx, zerosURL, limitOf(megabyte), reservation); err == nil {
		t.Error("the download of a cancelled request succeeded")
	}
}
