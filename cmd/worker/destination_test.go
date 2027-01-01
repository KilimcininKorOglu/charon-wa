package main

import (
	"testing"

	"charon/config"
	"charon/internal/helper"
)

// The worker reads the number of a queued message, and the API reads the number
// of the worker again. A number with a country code must reach the same person
// for every region of the system, also without a region.
func TestAPIReadsTheNumberThatTheWorkerRead(t *testing.T) {
	previous := config.PhoneRegion()
	t.Cleanup(func() { config.SetPhoneRegion(previous) })

	for _, tc := range []struct{ region, destination, want string }{
		{"", "+905551234567", "905551234567"},
		{"TR", "0555 123 45 67", "905551234567"}, // a national number
		{"TR", "+5351234567", "5351234567"},      // Cuba; the digits are also a Turkish number
		{"US", "+4793123456", "4793123456"},      // Norway; the digits are also a US number
		{"DE", "+4915123456789", "4915123456789"},
		{"TR", "+6581234567", "6581234567"}, // Singapore; too short for the second reading
	} {
		config.SetPhoneRegion(tc.region)
		w := NewWorkerInstance(WorkerConfig{MessageType: "direct"}, nil)
		sent, ok := w.resolveDestination(&OutboxMessage{Destination: tc.destination})
		if !ok {
			t.Errorf("region %q: the worker refused %s", tc.region, tc.destination)
			continue
		}
		recipient, err := helper.FormatPhoneNumber(sent)
		if err != nil || recipient.User != tc.want {
			t.Errorf("region %q: %s reaches %q (%v), want %s", tc.region, tc.destination, recipient.User, err, tc.want)
		}
	}
}
