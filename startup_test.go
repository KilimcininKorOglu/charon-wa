package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"charon/config"
	"charon/internal/dbtest"
	"charon/internal/service"

	"github.com/labstack/echo/v4"
)

// safeLog collects the log of several goroutines.
type safeLog struct {
	mu   sync.Mutex
	text strings.Builder
}

func (l *safeLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.text.Write(p)
}

func (l *safeLog) contains(text string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return strings.Contains(l.text.String(), text)
}

// An account can need minutes to connect. The health check must answer before,
// or Docker does not start the outbox worker. The warming worker must wait,
// because it pauses a room whose account is not connected.
func TestServerAnswersWhileTheAccountsConnect(t *testing.T) {
	guard := make(chan os.Signal, 1) // keeps SIGTERM from ending the test process
	signal.Notify(guard, syscall.SIGTERM)
	t.Cleanup(func() { signal.Stop(guard) })
	dbtest.UseSchema(t)
	dbtest.LinkDevices(t, "slow")
	connecting, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	dbtest.BlockWhatsApp(t, func() { once.Do(func() { close(connecting) }); <-release })
	stored, err := service.RegisterStoredDevices()
	if err != nil {
		t.Fatal(err)
	}
	stored[0].Client.EnableAutoReconnect = false
	t.Cleanup(func() { service.DeleteSessionFromMemory("slow") })

	logged := &safeLog{}
	log.SetOutput(logged)
	config.WarmingWorkerEnabled = true
	t.Cleanup(func() { config.WarmingWorkerEnabled = false; log.SetOutput(os.Stderr) })

	address := fmt.Sprintf("127.0.0.1:%d", freePort(t))
	t.Setenv("PORT", address[len("127.0.0.1:"):])
	t.Setenv("BASEURL", "example.com")
	e := echo.New()
	e.GET("/ready", func(c echo.Context) error { return c.String(http.StatusOK, "ready") })
	stopped := make(chan struct{})
	go func() { defer close(stopped); runServer(e, nil, stored) }()

	<-connecting
	waitUntilListening(t, address)
	if got := get("http://" + address + "/ready"); got != "ready" {
		t.Errorf("answer while an account connects = %q", got)
	}
	if logged.contains("Warming Worker") {
		t.Error("the warming worker started before the accounts were tried")
	}
	if !stopsAccepting(t, address) {
		t.Error("the server does not stop while an account connects")
	}
	close(release)
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Error("the server does not end")
	}
}
