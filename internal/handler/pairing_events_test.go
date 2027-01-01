package handler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"charon/internal/service"
	"charon/internal/ws"

	"go.mau.fi/whatsmeow"
)

// eventRecorder stands in for the hub and holds the published events.
type eventRecorder struct {
	ws.RealtimePublisher
	mu     sync.Mutex
	events []ws.WsEvent
}

func (r *eventRecorder) Publish(event ws.WsEvent) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.events = append(r.events, event)
}

func recordEvents(t *testing.T) *eventRecorder {
	t.Helper()
	recorder, previous := &eventRecorder{}, service.Realtime
	service.Realtime = recorder
	t.Cleanup(func() { service.Realtime = previous })
	return recorder
}

// pair runs a pairing with one event of the library and returns what the clients get.
// The library sends nothing after the event, so the pairing must end by itself.
func pair(t *testing.T, evt whatsmeow.QRChannelItem) []ws.WsEvent {
	t.Helper()
	recorder := recordEvents(t)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	channel := make(chan whatsmeow.QRChannelItem, 1)
	channel <- evt
	followPairing(ctx, "a", channel)
	return recorder.events
}

// The user in front of the QR code must learn that the pairing failed, in words and at
// once, and the operator finds the reason in the log.
func TestFailedPairingIsExplained(t *testing.T) {
	for name, tc := range map[string]struct {
		evt  whatsmeow.QRChannelItem
		want string
	}{
		"refused":     {whatsmeow.QRChannelItem{Event: whatsmeow.QRChannelEventError, Error: errors.New("bad signature")}, "did not accept the pairing"},
		"passkey":     {whatsmeow.QRChannelItem{Event: whatsmeow.QRChannelEventPasskeyRequest}, "passkey"},
		"passkey UI":  {whatsmeow.QRChannelItem{Event: whatsmeow.QRChannelEventPasskeyResponse}, "passkey"},
		"outdated":    {whatsmeow.QRChannelClientOutdated, "update Charon"},
		"unexpected":  {whatsmeow.QRChannelErrUnexpectedEvent, "refused the connection"},
		"old phone":   {whatsmeow.QRChannelScannedWithoutMultidevice, "linked devices"},
		"no more QRs": {whatsmeow.QRChannelTimeout, ""},
	} {
		t.Run(name, func(t *testing.T) {
			events := pair(t, tc.evt)
			if len(events) != 1 {
				t.Fatalf("events = %v, want one", events)
			}
			if tc.want == "" {
				if events[0].Event != ws.EventQRTimeout {
					t.Errorf("event = %s, want %s", events[0].Event, ws.EventQRTimeout)
				}
				return
			}
			data, ok := events[0].Data.(map[string]any)
			if !ok || events[0].Event != ws.EventInstanceError {
				t.Fatalf("event = %+v, want %s", events[0], ws.EventInstanceError)
			}
			if text := fmt.Sprint(data["error"]); !strings.Contains(text, tc.want) || strings.Contains(text, "err-") || strings.Contains(text, "signature") {
				t.Errorf("error = %q, want a sentence with %q", text, tc.want)
			}
		})
	}
}
