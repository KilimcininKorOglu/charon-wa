package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"maps"
	// The random numbers only vary delays and the device name and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"sync"
	"time"

	"charon/config"
	"charon/database"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/ws"

	"go.mau.fi/whatsmeow/store"
	waLog "go.mau.fi/whatsmeow/util/log"

	"go.mau.fi/whatsmeow"
	waProto "go.mau.fi/whatsmeow/proto/waCompanionReg"
	"go.mau.fi/whatsmeow/proto/waWa6"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

var (
	sessions     = make(map[string]*model.Session)
	sessionsLock sync.RWMutex

	// Track instances currently logging out
	loggingOut     = make(map[string]bool)
	loggingOutLock sync.RWMutex
	Realtime       ws.RealtimePublisher

	// Track reconnect for staggered activation
	reconnectTracker     = make(map[string]time.Time) // instanceID -> disconnect time
	reconnectTrackerLock sync.RWMutex
	lastReconnectTime    time.Time
	lastReconnectLock    sync.RWMutex

	ErrInstanceNotFound       = errors.New("instance not found")
	ErrInstanceStillConnected = errors.New("instance still connected")
)

// Event handler for connection events
func eventHandler(instanceID string) func(evt any) {
	return func(evt any) {
		switch v := evt.(type) {
		case *events.Connected:
			handleConnectedEvent(instanceID)
		case *events.PairSuccess:
			fmt.Println("✓ Pair Success! Instance:", instanceID)
		case *events.LoggedOut:
			handleLoggedOutEvent(instanceID, v.Reason.String())
		case *events.Disconnected:
			handleDisconnectedEvent(instanceID)
		case events.PermanentDisconnect:
			// A ban, a refused or outdated client, or another client with the same keys.
			handlePermanentDisconnect(instanceID, v.PermanentDisconnectDescription())
		case *events.Message:
			handleMessageEvent(instanceID, v)
		}
	}
}

// isLoggingOut reports whether a deliberate logout is in progress for the instance.
func isLoggingOut(instanceID string) bool {
	loggingOutLock.RLock()
	defer loggingOutLock.RUnlock()
	return loggingOut[instanceID]
}

// activationDelayForReconnect returns how long to wait before activating a
// reconnected instance. When several devices reconnect at once (the internet
// just came back), each one is staggered by 3-8 seconds.
func activationDelayForReconnect(instanceID string) time.Duration {
	reconnectTrackerLock.Lock()
	disconnectTime, wasDisconnected := reconnectTracker[instanceID]
	delete(reconnectTracker, instanceID) // Remove from tracker
	reconnectTrackerLock.Unlock()

	if !wasDisconnected {
		return 0
	}

	lastReconnectLock.Lock()
	defer lastReconnectLock.Unlock()

	var activationDelay time.Duration
	// If another device reconnected within the last 5 seconds,
	// it likely means internet just recovered (mass reconnect)
	if time.Since(lastReconnectTime) < 5*time.Second && !lastReconnectTime.IsZero() {
		// Reconnect jitter, not a secret.
		// #nosec G404
		activationDelay = time.Duration(rand.Intn(6)+3) * time.Second
		fmt.Printf("⏳ Staggered reconnect: delaying activation for %s by %v (disconnected at: %v)\n",
			instanceID, activationDelay, disconnectTime.Format("15:04:05"))
	}

	lastReconnectTime = time.Now()
	return activationDelay
}

// markSessionConnected flips the in-memory session to connected and refreshes
// its JID. It returns the session, or nil when the instance has no session.
func markSessionConnected(instanceID string) *model.Session {
	sessionsLock.Lock()
	defer sessionsLock.Unlock()

	session, exists := sessions[instanceID]
	if !exists {
		return nil
	}

	session.IsConnected = true
	if session.Client.Store.ID != nil {
		session.JID = session.Client.Store.ID.String()
	}
	fmt.Println("✓ Connected! Instance:", instanceID, "JID:", session.JID)
	return session
}

// stillConnected reports whether the session is in use and has its connection.
func stillConnected(instanceID string, session *model.Session) bool {
	sessionsLock.RLock()
	defer sessionsLock.RUnlock()
	return sessions[instanceID] == session && session.IsConnected
}

// publishInstanceStatus broadcasts an instance status change to WS clients.
func publishInstanceStatus(instanceID, phoneNumber, status string, isConnected bool, connectedAt, disconnectedAt *time.Time) {
	if Realtime == nil {
		return
	}
	now := time.Now().UTC()
	Realtime.Publish(ws.WsEvent{
		Event:     ws.EventInstanceStatusChanged,
		Timestamp: now,
		Data: ws.InstanceStatusChangedData{
			InstanceID:     instanceID,
			PhoneNumber:    phoneNumber,
			Status:         status,
			IsConnected:    isConnected,
			ConnectedAt:    connectedAt,
			DisconnectedAt: disconnectedAt,
		},
	})
}

// startHeartbeat replaces any running heartbeat goroutine with a fresh one that
// sends an available presence every 5 minutes until the session disconnects.
func startHeartbeat(session *model.Session, instanceID string) {
	if session.HeartbeatCancel != nil {
		session.HeartbeatCancel()
		fmt.Println("⏹ Stopped previous heartbeat for:", instanceID)
	}

	ctx, cancel := context.WithCancel(context.Background())
	session.HeartbeatCancel = cancel

	go runHeartbeat(ctx, instanceID)
}

// runHeartbeat is the heartbeat goroutine body. It exits on context cancel or
// once the session is gone or no longer connected.
func runHeartbeat(ctx context.Context, instanceID string) {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			fmt.Println("⏹ Heartbeat stopped (cancelled) for:", instanceID)
			return

		case <-ticker.C:
			sessionsLock.RLock()
			sess, ok := sessions[instanceID]
			sessionsLock.RUnlock()

			if !ok || !sess.IsConnected {
				fmt.Println("⏹ Heartbeat stopped (disconnected) for:", instanceID)
				return
			}

			if err := sess.Client.SendPresence(context.Background(), types.PresenceAvailable); err != nil {
				fmt.Println("⚠ Heartbeat failed for:", instanceID, err)
			} else {
				fmt.Println("💓 Heartbeat sent for:", instanceID)
			}
		}
	}
}

// handleConnectedEvent runs the full activation sequence for a connected instance.
func handleConnectedEvent(instanceID string) {
	if isLoggingOut(instanceID) {
		fmt.Println("⚠ Ignoring reconnect during logout:", instanceID)
		return
	}

	activationDelay := activationDelayForReconnect(instanceID)
	session := markSessionConnected(instanceID)

	if activationDelay > 0 {
		time.Sleep(activationDelay)
	}
	if session == nil {
		return
	}

	// Send presence on connected, for online status on phone
	if err := session.Client.SendPresence(context.Background(), types.PresenceAvailable); err != nil {
		fmt.Println("⚠ Failed to send presence for instance:", instanceID, err)
	} else {
		fmt.Println("✓ Presence sent (Available) for instance:", instanceID)
	}

	// The connection can be lost again during the delay. The handler of that event
	// already stored the account as disconnected.
	if session.Client.Store.ID == nil || !stillConnected(instanceID, session) {
		return
	}

	// Extract phoneNumber from JID (e.g. "905123456789:38@s.whatsapp.net")
	jid := session.Client.Store.ID
	phoneNumber := jid.User // usually already in 905545 format

	if err := model.UpdateInstanceOnConnected(instanceID, jid.String(), phoneNumber); err != nil {
		fmt.Println("Warning: failed to update instance on connected:", err)
	}

	now := time.Now().UTC()
	publishInstanceStatus(instanceID, phoneNumber, "online", true, &now, nil)
	startHeartbeat(session, instanceID)
}

// closeLoggedOutSession detaches the device store and disconnects the client.
func closeLoggedOutSession(instanceID string) {
	sessionsLock.Lock()
	defer sessionsLock.Unlock()

	session, exists := sessions[instanceID]
	if !exists {
		return
	}

	session.IsConnected = false
	fmt.Println("✗ Logged out! Instance:", instanceID)

	// Delete device store from whatsapp-db
	if session.Client.Store != nil && session.Client.Store.ID != nil {
		if err := database.Container.DeleteDevice(context.Background(), session.Client.Store); err != nil {
			fmt.Println("⚠ Failed to delete device store:", err)
		} else {
			fmt.Println("✓ Device store deleted for:", instanceID)
		}
	}

	session.Client.Disconnect()
}

// publishOffline reports an account without a connection to the WebSocket
// clients, with the status logged_out or disconnected. The event has no phone
// number and no connection time when the instance cannot be read.
func publishOffline(instanceID, status string) {
	inst, err := model.GetInstanceByInstanceID(instanceID)
	if err != nil {
		fmt.Printf("Failed to get instance by instance ID %s: %v\n", instanceID, err)
		inst = &model.Instance{}
	}
	var connectedAt *time.Time
	if inst.ConnectedAt.Valid {
		connectedAt = &inst.ConnectedAt.Time
	}
	now := time.Now().UTC()
	publishInstanceStatus(instanceID, inst.PhoneNumber.String, status, false, connectedAt, &now)
}

// handleLoggedOutEvent tears down the session after WhatsApp logged the device out.
func handleLoggedOutEvent(instanceID, reason string) {
	fmt.Printf("⚠ WhatsApp logged out instance %s: %s\n", instanceID, reason)
	closeLoggedOutSession(instanceID)

	if err := model.UpdateInstanceOnLoggedOut(instanceID); err != nil {
		fmt.Println("Warning: failed to update instance on logged out:", err)
	} else {
		publishOffline(instanceID, "logged_out")
	}

	// Remove session from memory
	sessionsLock.Lock()
	delete(sessions, instanceID)
	sessionsLock.Unlock()

	fmt.Println("✓ Session cleanup completed for:", instanceID)
}

// handleDisconnectedEvent records an unplanned disconnect so the next connect
// can be staggered. A disconnect during a deliberate logout is ignored.
func handleDisconnectedEvent(instanceID string) {
	if isLoggingOut(instanceID) {
		return
	}

	fmt.Println("⚠ Disconnected! Instance:", instanceID)

	reconnectTrackerLock.Lock()
	reconnectTracker[instanceID] = time.Now()
	reconnectTrackerLock.Unlock()

	sessionsLock.Lock()
	if session, exists := sessions[instanceID]; exists {
		session.IsConnected = false
	}
	sessionsLock.Unlock()

	if err := model.UpdateInstanceOnDisconnected(instanceID); err != nil {
		fmt.Println("Warning: failed to update instance on disconnected:", err)
	}
	publishOffline(instanceID, "disconnected")
}

// handlePermanentDisconnect records that WhatsApp refused or replaced the
// connection. whatsmeow then sends no Disconnected event and does not reconnect.
func handlePermanentDisconnect(instanceID, reason string) {
	if isLoggingOut(instanceID) {
		return
	}
	fmt.Printf("⚠ WhatsApp ended the connection of instance %s and it will not reconnect: %s\n", instanceID, reason)
	handleDisconnectedEvent(instanceID)
}

// extractMessageText pulls the text out of whichever message variant carries it.
func extractMessageText(v *events.Message) string {
	if text := v.Message.GetConversation(); text != "" {
		return text
	}
	// Extended text message (reply, link preview, etc)
	if text := v.Message.GetExtendedTextMessage().GetText(); text != "" {
		return text
	}
	if caption := v.Message.GetImageMessage().GetCaption(); caption != "" {
		return caption
	}
	if caption := v.Message.GetVideoMessage().GetCaption(); caption != "" {
		return caption
	}
	return v.Message.GetDocumentMessage().GetCaption()
}

// resolveSenderNumber maps a linked-device sender (@lid) back to its phone
// number. It returns the raw LID user when the mapping is unavailable.
func resolveSenderNumber(instanceID string, v *events.Message) string {
	senderNumber := v.Info.Sender.User
	if v.Info.Sender.Server != "lid" {
		return senderNumber
	}

	session, err := GetSession(instanceID)
	if err != nil || session.Client == nil {
		return senderNumber
	}

	// Convert LID to Phone Number using whatsmeow's LID store
	phoneJID, err := session.Client.Store.LIDs.GetPNForLID(context.Background(), v.Info.Sender)
	if err == nil && phoneJID.User != "" {
		log.Printf("✅ Resolved LID %s to phone number: %s", v.Info.Sender.User, phoneJID.User)
		return phoneJID.User
	}

	log.Printf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	log.Printf("⚠️ HUMAN_VS_BOT: Could not resolve LID to phone number")
	log.Printf("👤 Contact Name: %s", helper.SanitizeLogValue(v.Info.PushName))
	log.Printf("🔑 LID (Use this for whitelisting): %s", v.Info.Sender.User)
	log.Printf("💡 To enable auto-reply, set whitelisted_number = '%s'", v.Info.Sender.User)
	log.Printf("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━")
	return senderNumber
}

// chatAddress returns the JID that an answer goes to. A person whom WhatsApp
// names by a hidden ID is returned by phone number when the number is known.
// Groups, channels and bots keep their own address.
func chatAddress(instanceID string, v *events.Message) string {
	chat := v.Info.Chat.ToNonAD()
	if chat.Server != types.HiddenUserServer {
		return chat.String()
	}
	session, err := GetSession(instanceID)
	if err != nil || session.Client == nil {
		return chat.String()
	}
	phone, err := session.Client.Store.LIDs.GetPNForLID(context.Background(), chat)
	if err != nil || phone.User == "" {
		return chat.String()
	}
	return types.NewJID(phone.User, types.DefaultUserServer).String()
}

// fanOutIncomingMessage delivers the payload to the WebSocket hub and the
// webhook dispatcher, each behind its own feature flag.
func fanOutIncomingMessage(instanceID string, payload map[string]any) {
	if config.EnableWebsocketIncomingMessage && Realtime != nil {
		// The hub adds the event envelope.
		Realtime.BroadcastToInstance(instanceID, payload)
		fmt.Printf("✓ Message broadcasted to WebSocket listeners for instance: %s\n", instanceID)
	}

	if config.EnableWebhook {
		SendIncomingMessageWebhook(instanceID, payload)
	}
}

// autoReplyMaxAge is the age above which a message gets no automatic answer.
const autoReplyMaxAge = 2 * time.Minute

// handleMessageEvent processes one inbound message. The instance's own echoes
// are dropped. WhatsApp delivers the messages that arrived while the account was
// offline after the reconnect, with their original time. The receivers get them
// like every other message, but an automatic answer would come too late.
func handleMessageEvent(instanceID string, v *events.Message) {
	if v.Info.IsFromMe {
		return
	}

	content, editedID := messageContent(instanceID, v)
	messageText := extractMessageText(content)

	if time.Since(v.Info.Timestamp) <= autoReplyMaxAge && isDirectChat(v.Info.Chat) && hasContent(v.Message) {
		senderNumber := resolveSenderNumber(instanceID, v)
		if err := HandleIncomingMessage(instanceID, senderNumber, messageText, v.Info.Chat, v.Info.ID, v.Info.Sender.String()); err != nil {
			log.Printf("[HUMAN_VS_BOT] Error handling incoming message: %v", err)
		}
	}

	payload := map[string]any{
		"instance_id": instanceID,
		"from":        v.Info.Sender.String(),
		"chat":        chatAddress(instanceID, v),
		"from_me":     v.Info.IsFromMe,
		"message":     messageText,
		"timestamp":   v.Info.Timestamp.Unix(),
		"is_group":    v.Info.IsGroup,
		"message_id":  v.Info.ID,
		"push_name":   v.Info.PushName,
	}
	if editedID != "" {
		payload["edited_message_id"] = editedID
	}
	fanOutIncomingMessage(instanceID, payload)
}

// RegisterStoredDevices creates the session of every device that was linked
// before the restart, without a connection. It runs before the API answers: an
// account without a session could be linked a second time, and its deletion would
// leave the WhatsApp keys behind. Pass the result to ConnectStoredDevices.
func RegisterStoredDevices() ([]*model.Session, error) {
	devices, err := database.Container.GetAllDevices(context.Background())
	if err != nil {
		return nil, fmt.Errorf("failed to get devices: %w", err)
	}

	fmt.Printf("Found %d saved devices in database\n", len(devices))

	stored := make([]*model.Session, 0, len(devices))
	for _, device := range devices {
		if device.ID == nil {
			continue
		}

		jid := device.ID.String()

		// Get instanceID from custom DB, DO NOT generate new from JID
		inst, err := model.GetInstanceByJID(jid)
		if err != nil {
			fmt.Printf("Failed to get instance for jid %s: %v\n", jid, err)
			continue
		}
		if inst.InstanceID == "" {
			fmt.Printf("Empty instanceID for jid %s, skipping\n", jid)
			continue
		}

		client := whatsmeow.NewClient(device, waLog.Stdout("Client", "INFO", true))
		stored = append(stored, registerStoredDevice(client, inst.InstanceID, jid))
	}

	return stored, nil
}

// registerStoredDevice stores the session of a linked device. The account counts
// as disconnected until the Connected event, because Connect returns before
// WhatsApp accepts or refuses the login.
func registerStoredDevice(client *whatsmeow.Client, instanceID, jid string) *model.Session {
	// By default whatsmeow gives up when the very first connection fails.
	client.InitialAutoReconnect = true
	client.AddEventHandler(eventHandler(instanceID))

	session := &model.Session{ID: instanceID, JID: jid, Client: client}
	sessionsLock.Lock()
	sessions[instanceID] = session
	sessionsLock.Unlock()

	// The row can still say online from before the restart.
	if err := model.UpdateInstanceOnDisconnected(instanceID); err != nil {
		fmt.Printf("Warning: failed to update instance %s before its reconnect: %v\n", instanceID, err)
	}
	return session
}

// storedDeviceDelay is the pause between two devices, 3 to 10 seconds. Accounts
// that connect all at once look like a bot farm.
var storedDeviceDelay = func() time.Duration {
	// Connect jitter, not a secret.
	// #nosec G404
	return time.Duration(rand.Intn(8)+3) * time.Second
}

// lastLoginTimeout limits the wait for the login of the last device.
const lastLoginTimeout = 10 * time.Second

// ConnectStoredDevices connects the registered devices one after another. It
// returns when all were tried or ctx ends. whatsmeow keeps trying a device that
// cannot connect yet.
func ConnectStoredDevices(ctx context.Context, stored []*model.Session) {
	for i, session := range stored {
		if i > 0 {
			select {
			case <-ctx.Done():
				return
			case <-time.After(storedDeviceDelay()):
			}
		}
		connectStoredDevice(session)
	}
	if len(stored) > 0 {
		stored[len(stored)-1].Client.WaitForConnection(lastLoginTimeout)
	}
}

// connectStoredDevice connects one registered device, unless the account was
// deleted or logged out since.
func connectStoredDevice(session *model.Session) {
	if current, err := GetSession(session.ID); err != nil || current != session {
		fmt.Printf("Skipped device %s, the instance %s no longer uses it\n", session.JID, session.ID)
		return
	}
	if err := session.Client.Connect(); err != nil {
		fmt.Printf("Failed to connect device %s: %v\n", session.JID, err)
		return
	}
	fmt.Printf("✓ Loaded: %s (instance: %s)\n", session.JID, session.ID)
}

// The device properties are shared by all clients of the process, so they are set once
// and hold only what is equal for all.
func init() {
	store.DeviceProps.PlatformType = waProto.DeviceProps_DESKTOP.Enum()
	store.DeviceProps.RequireFullSync = new(false)
}

// nameDevice sets the name under which the client registers. The library reads the shared
// properties at the handshake, which can be long after the creation of the client.
func nameDevice(client *whatsmeow.Client, name string) error {
	properties := proto.CloneOf(store.DeviceProps)
	properties.Os = &name
	encoded, err := proto.Marshal(properties)
	if err != nil {
		return fmt.Errorf("failed to encode the device name: %w", err)
	}
	client.GetClientPayload = func() *waWa6.ClientPayload {
		payload := client.Store.GetClientPayload()
		if payload.DevicePairingData != nil { // a linked device logs in without a name
			payload.DevicePairingData.DeviceProps = encoded
		}
		return payload
	}
	return nil
}

func CreateSession(instanceID string) (*model.Session, error) {
	sessionsLock.Lock()
	defer sessionsLock.Unlock()

	// Check if session already exists
	if _, exists := sessions[instanceID]; exists {
		return nil, fmt.Errorf("session already exists")
	}

	// Randomize OS to avoid uniformity
	osOptions := []string{"Windows", "macOS", "Linux"}
	// The device name and its suffix are cosmetic. Neither authenticates anything.
	// #nosec G404
	randomOS := osOptions[rand.Intn(len(osOptions))]

	// Generate random suffix (4 digit hex) for unique identity
	// #nosec G404
	randomID := fmt.Sprintf("%04x", rand.Intn(0xffff))

	// Combine OS with unique name: "Windows (Charon-a1b2)"
	customOsName := fmt.Sprintf("%s (Charon-%s)", randomOS, randomID)

	// Create new device
	deviceStore := database.Container.NewDevice()

	// Create whatsmeow client
	clientLog := waLog.Stdout("Client", "INFO", true)
	client := whatsmeow.NewClient(deviceStore, clientLog)
	if err := nameDevice(client, customOsName); err != nil {
		return nil, err
	}

	// Add event handler
	client.AddEventHandler(eventHandler(instanceID))

	// Save session
	session := &model.Session{
		ID:          instanceID,
		Client:      client,
		IsConnected: false,
	}

	sessions[instanceID] = session
	return session, nil
}

func GetSession(instanceID string) (*model.Session, error) {
	sessionsLock.RLock()
	defer sessionsLock.RUnlock()

	session, exists := sessions[instanceID]
	if !exists {
		return nil, fmt.Errorf("session not found")
	}

	return session, nil
}

// Get all sessions
func GetAllSessions() map[string]*model.Session {
	sessionsLock.RLock()
	defer sessionsLock.RUnlock()

	result := make(map[string]*model.Session)
	maps.Copy(result, sessions)

	return result
}

// ErrSessionNotFound reports an instance without a session in memory.
var ErrSessionNotFound = errors.New("session not found")

// unlinkDevice ends the link with WhatsApp and deletes the keys of the device, so
// that it cannot connect again. WhatsApp cannot always be reached. The keys go in
// that case too, but the phone still lists the device, and confirmed is false.
func unlinkDevice(client *whatsmeow.Client) (confirmed bool, err error) {
	if client == nil {
		return true, nil
	}
	logoutErr := client.Logout(context.Background())
	client.Disconnect()
	if logoutErr == nil || errors.Is(logoutErr, whatsmeow.ErrNotLoggedIn) {
		return true, nil
	}
	log.Printf("WhatsApp did not confirm the logout: %v", logoutErr)
	if err := client.Store.Delete(context.Background()); err != nil {
		return false, fmt.Errorf("delete the stored device: %w", err)
	}
	return false, nil
}

// DeleteSession logs the account out. confirmed is false when WhatsApp did not
// answer, so the user must remove the linked device on the phone. After an error
// the account is not logged out, and the call can be repeated.
func DeleteSession(instanceID string) (confirmed bool, err error) {
	// Mark as currently logging out to prevent auto-reconnect
	loggingOutLock.Lock()
	loggingOut[instanceID] = true
	loggingOutLock.Unlock()
	defer func() {
		loggingOutLock.Lock()
		delete(loggingOut, instanceID)
		loggingOutLock.Unlock()
	}()

	// Get session
	sessionsLock.Lock()
	session, exists := sessions[instanceID]
	if !exists {
		sessionsLock.Unlock()
		return false, ErrSessionNotFound
	}

	// Remove from sessions map (memory)
	delete(sessions, instanceID)
	sessionsLock.Unlock()

	// Stop heartbeat goroutine before logout
	if session.HeartbeatCancel != nil {
		session.HeartbeatCancel()
		fmt.Printf("⏹ Heartbeat cancelled for instance: %s\n", instanceID)
	}

	confirmed, err = unlinkDevice(session.Client)
	if err != nil {
		sessionsLock.Lock()
		sessions[instanceID] = session
		sessionsLock.Unlock()
		return false, err
	}

	// Update instance status in custom DB (not deleted, just status update)
	if err := model.UpdateInstanceStatus(instanceID, "logged_out", false, time.Now().UTC()); err != nil {
		fmt.Printf("Warning: Failed to update instance status in DB: %v\n", err)
	} else {
		publishOffline(instanceID, "logged_out")
	}

	fmt.Println("✓ Device logged out, session cleared. Instance kept in DB:", instanceID)
	return confirmed, nil
}

func DeleteInstance(instanceID string) error {
	inst, err := model.GetInstanceByInstanceID(instanceID)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrInstanceNotFound
		}
		return fmt.Errorf("get instance: %w", err)
	}

	if inst.IsConnected || inst.Status == "online" {
		return ErrInstanceStillConnected
	}

	// Optional: clean up in-memory session + whatsmeow store
	sess, err := GetSession(instanceID)
	if err == nil && sess.Client != nil {
		sess.Client.Disconnect()
		// Delete whatsmeow store data
		_ = sess.Client.Store.Delete(context.Background())

		DeleteSessionFromMemory(instanceID)
	}

	if err := model.DeleteInstanceByInstanceID(instanceID); err != nil {
		return fmt.Errorf("delete instance: %w", err)
	}

	InvalidateWebhookCache(instanceID)

	return nil
}

// Delete whatsmeow session
func DeleteSessionFromMemory(instanceID string) {
	sessionsLock.Lock()
	defer sessionsLock.Unlock()

	if _, ok := sessions[instanceID]; ok {
		delete(sessions, instanceID)
		fmt.Println("Session removed from memory:", instanceID)
	}
}
