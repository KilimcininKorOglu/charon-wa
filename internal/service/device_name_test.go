package service

import (
	"strings"
	"testing"

	waProto "go.mau.fi/whatsmeow/proto/waCompanionReg"
	"google.golang.org/protobuf/proto"
)

// registeredDevice returns what WhatsApp receives when the instance asks for a QR code.
func registeredDevice(t *testing.T, instanceID string) *waProto.DeviceProps {
	t.Helper()
	session, err := GetSession(instanceID)
	if err != nil {
		t.Fatal(err)
	}
	// The handshake of the library makes the same choice.
	payload := session.Client.Store.GetClientPayload
	if session.Client.GetClientPayload != nil {
		payload = session.Client.GetClientPayload
	}
	device := &waProto.DeviceProps{}
	if err := proto.Unmarshal(payload().GetDevicePairingData().GetDeviceProps(), device); err != nil {
		t.Fatal(err)
	}
	return device
}

// The phone of an account lists its linked devices by name. The owner must be able to
// tell them apart, also when several instances wait for their QR code.
func TestEachInstanceRegistersWithItsOwnName(t *testing.T) {
	registerDevices(t) // prepares an empty device store
	ids := []string{"first", "second", "third", "fourth"}
	for _, id := range ids {
		if _, err := CreateSession(id); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { DeleteSessionFromMemory(id) })
	}

	users := map[string]string{}
	for _, id := range ids {
		device := registeredDevice(t, id)
		name := device.GetOs()
		if !strings.Contains(name, "(Charon-") || device.GetPlatformType() != waProto.DeviceProps_DESKTOP {
			t.Errorf("%s registers as %q on %v", id, name, device.GetPlatformType())
		}
		if other, used := users[name]; used {
			t.Errorf("%s and %s both register as %q", id, other, name)
		}
		users[name] = id
	}
}
