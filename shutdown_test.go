package main

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"testing"
	"time"

	"github.com/labstack/echo/v4"
)

// freePort returns a TCP port that nothing uses.
func freePort(t *testing.T) int {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := listener.Addr().(*net.TCPAddr).Port
	if err := listener.Close(); err != nil {
		t.Fatal(err)
	}
	return port
}

// stopsAccepting sends SIGTERM until the address refuses a connection. One
// signal is not enough, because the server can receive the first request before
// it listens for signals.
func stopsAccepting(t *testing.T, address string) bool {
	t.Helper()
	for range 100 {
		if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
			t.Fatal(err)
		}
		time.Sleep(20 * time.Millisecond)
		conn, err := net.DialTimeout("tcp", address, time.Second)
		if err != nil {
			return true
		}
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
	}
	return false
}

// get returns the body of an answer, or the error of the request. It has its own
// transport, because a test can replace the default one.
func get(url string) string {
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 20 * time.Second}
	resp, err := client.Get(url)
	if err != nil {
		return err.Error()
	}
	body, err := io.ReadAll(resp.Body)
	if err := errors.Join(err, resp.Body.Close()); err != nil {
		return err.Error()
	}
	return string(body)
}

// waitUntilListening returns when the address accepts a connection.
func waitUntilListening(t *testing.T, address string) {
	t.Helper()
	for range 250 {
		if conn, err := net.Dial("tcp", address); err == nil {
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("nothing listens on %s", address)
}

// A deployment stops the API with SIGTERM. The API then accepts no new request
// and lets a running one end, because its client cannot know whether a message
// was sent when the connection breaks.
func TestShutdownWaitsForARunningRequest(t *testing.T) {
	guard := make(chan os.Signal, 1) // keeps SIGTERM from ending the test process
	signal.Notify(guard, syscall.SIGTERM)
	t.Cleanup(func() { signal.Stop(guard) })
	address := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	t.Setenv("PORT", address[len("127.0.0.1:"):])
	t.Setenv("BASEURL", "example.com")

	started, release := make(chan struct{}), make(chan struct{})
	e := echo.New()
	e.GET("/slow", func(c echo.Context) error {
		close(started)
		<-release
		return c.String(http.StatusOK, "sent")
	})
	stopped := make(chan struct{})
	go func() { defer close(stopped); runServer(e, nil, nil) }()
	waitUntilListening(t, address)
	answer := make(chan string, 1)
	go func() { answer <- get("http://" + address + "/slow") }()
	<-started

	if !stopsAccepting(t, address) {
		t.Error("the server still accepts connections after SIGTERM")
	}
	select {
	case <-stopped:
		t.Error("the server ended while a request was running")
	default:
	}
	close(release)
	if got := <-answer; got != "sent" {
		t.Errorf("answer of the running request = %q, want sent", got)
	}
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Error("the server does not end after the last request")
	}
}
