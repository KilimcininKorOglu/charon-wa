package helper

import (
	"testing"

	"charon/config"
)

// A script line can ask for a longer "typing..." indicator than its text needs. The
// range of the server wins, because the operator sets it for every message.
func TestTypingDurationOfALineIsTheShortestDelay(t *testing.T) {
	previousMin, previousMax := config.TypingDelayMin, config.TypingDelayMax
	t.Cleanup(func() { config.TypingDelayMin, config.TypingDelayMax = previousMin, previousMax })
	config.TypingDelayMin, config.TypingDelayMax = 0, 0

	for range 50 { // the delay is random
		if got := typingDelay(5, 20); got != 20 {
			t.Fatalf("short text with 20 s: delay = %d, want 20", got)
		}
		if got := typingDelay(5, 0); got < 3 || got > 5 {
			t.Fatalf("short text without a duration: delay = %d, want 3 to 5", got)
		}
		if got := typingDelay(100000, 2); got < 20 || got > MaxTypingSeconds {
			t.Fatalf("long text: delay = %d, want the one of the text", got)
		}
		if got := typingDelay(5, 100000); got != MaxTypingSeconds {
			t.Fatalf("huge duration: delay = %d, want %d", got, MaxTypingSeconds)
		}
	}
	config.TypingDelayMin, config.TypingDelayMax = 1, 1
	if got := typingDelay(5, 20); got != 1 {
		t.Errorf("range of the server: delay = %d, want 1", got)
	}
}
