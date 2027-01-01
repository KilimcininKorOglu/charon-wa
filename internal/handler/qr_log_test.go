package handler

import (
	"os"
	"os/exec"
	"strings"
	"testing"

	"charon/internal/dbtest"
)

// A reader of the log must not be able to pair with the account. The code runs
// in a child process, because println writes past os.Stderr.
func TestPairingCodeStaysOutOfTheLog(t *testing.T) {
	const code = "2@synthetic-pairing-code"
	if os.Getenv("CHARON_TEST_PUBLISH_QR") == "1" {
		dbtest.InterruptReads(t, "no query matches this")
		publishQRCode("instance-a", code)
		return
	}

	child := exec.Command(os.Args[0], "-test.run=^TestPairingCodeStaysOutOfTheLog$")
	child.Env = append(os.Environ(), "CHARON_TEST_PUBLISH_QR=1")
	output, err := child.CombinedOutput()
	if err != nil {
		t.Fatalf("child process: %v\n%s", err, output)
	}
	if !strings.Contains(string(output), "instance-a") {
		t.Fatalf("the child did not log the event: %s", output)
	}
	if strings.Contains(string(output), code) {
		t.Errorf("the log holds the pairing code: %s", output)
	}
}
