package helper

import (
	"context"
	// The random numbers only vary the typing delay and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"time"

	"charon/config"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// MaxTypingSeconds is the longest typing delay that a message gets from its length or
// from its script line.
const MaxTypingSeconds = 30

// typingDelay returns the seconds that a person would need to type the message, but at
// least atLeast.
func typingDelay(messageLength, atLeast int) int {
	baseDelay := 2
	typingSpeed := 0.15
	calculatedDelay := baseDelay + int(float64(messageLength)*typingSpeed)

	variationRange := max(int(float64(calculatedDelay)*0.4), 1)
	// Every rand call in this file picks a typing delay. None produces a secret.
	// #nosec G404
	variation := rand.Intn(variationRange) - int(float64(calculatedDelay)*0.2)
	finalDelay := min(max(calculatedDelay+variation, 3, atLeast), MaxTypingSeconds)

	// Override with config values (read once at startup, not per-request)
	if config.TypingDelayMin > 0 && config.TypingDelayMax >= config.TypingDelayMin {
		rangeVal := config.TypingDelayMax - config.TypingDelayMin + 1
		if rangeVal > 0 {
			// #nosec G404
			finalDelay = rand.Intn(rangeVal) + config.TypingDelayMin
		}
	}
	return finalDelay
}

// ApplyTypingDelay shows "typing..." to the recipient and waits before a message is
// sent, at least atLeast seconds. CHARON_TYPING_DELAY_MIN and _MAX replace both.
func ApplyTypingDelay(client *whatsmeow.Client, recipient types.JID, messageLength, atLeast int) {
	finalDelay := typingDelay(messageLength, atLeast)

	// Send composing presence
	_ = client.SendChatPresence(context.Background(), recipient, types.ChatPresenceComposing, types.ChatPresenceMediaText)

	// Wait 70% of delay
	time.Sleep(time.Duration(finalDelay*70/100) * time.Second)

	// Brief pause (30% chance for messages > 50 chars)
	// #nosec G404
	if messageLength > 50 && rand.Intn(100) < 30 {
		_ = client.SendChatPresence(context.Background(), recipient, types.ChatPresencePaused, types.ChatPresenceMediaText)
		// #nosec G404
		time.Sleep(time.Duration(rand.Intn(2)+1) * time.Second)
		_ = client.SendChatPresence(context.Background(), recipient, types.ChatPresenceComposing, types.ChatPresenceMediaText)
	}

	// Wait remaining 30%
	time.Sleep(time.Duration(finalDelay*30/100) * time.Second)
}
