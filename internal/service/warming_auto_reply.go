package service

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	// The random numbers only vary the reply delay and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"slices"
	"sync"
	"time"

	"charon/config"
	"charon/internal/helper"
	warmingModel "charon/internal/model/warming"
	"charon/internal/service/ai"
	"charon/internal/ws"

	"github.com/google/uuid"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/types"
)

var (
	lastReplyTime sync.Map // map[roomID]time.Time
)

// CleanupReplyTime removes the last reply time entry for a room (call on room finish/delete)
func CleanupReplyTime(roomID string) {
	lastReplyTime.Delete(roomID)
}

// PauseRoomsWithoutAccess pauses the active warming rooms whose owner may no
// longer use their instances. Call it after a change that takes access away. A
// failure is only logged, because such a room does not send in any case.
func PauseRoomsWithoutAccess() {
	paused, err := warmingModel.PauseRoomsWithoutAccess()
	if err != nil {
		log.Printf("Warning: %v", err)
		return
	}
	if paused > 0 {
		log.Printf("Paused %d warming room(s) whose owner may not use the WhatsApp account", paused)
	}
}

// isDirectChat reports whether the chat is with one person. Groups, status posts,
// broadcast lists and channels are not addressed to the account alone.
func isDirectChat(chat types.JID) bool {
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.HostedServer, types.HostedLIDServer:
		return true
	}
	return false
}

// hasContent reports whether a person wrote or sent something in the message.
// WhatsApp uses the same message type for reactions, votes, edits, deletions and
// its own control data, and none of them asks for an answer.
func hasContent(m *waE2E.Message) bool {
	return slices.Contains([]bool{
		m.GetConversation() != "",
		m.GetExtendedTextMessage() != nil,
		m.GetImageMessage() != nil,
		m.GetVideoMessage() != nil,
		m.GetPtvMessage() != nil,
		m.GetAudioMessage() != nil,
		m.GetDocumentMessage() != nil,
		m.GetStickerMessage() != nil,
		m.GetContactMessage() != nil,
		m.GetContactsArrayMessage() != nil,
		m.GetLocationMessage() != nil,
		m.GetLiveLocationMessage() != nil,
		m.GetButtonsResponseMessage() != nil,
		m.GetListResponseMessage() != nil,
		m.GetTemplateButtonReplyMessage() != nil,
		m.GetInteractiveResponseMessage() != nil,
	}, true)
}

// replyAddress returns the address of the person who wrote in the chat. sender
// holds the phone number, or the hidden ID of a person whose number WhatsApp does
// not reveal. A hidden ID is only valid in its own chat and never as a number.
func replyAddress(sender string, chat types.JID) types.JID {
	if chat.Server == types.HiddenUserServer && chat.User == sender {
		return chat.ToNonAD()
	}
	return types.NewJID(sender, types.DefaultUserServer)
}

func HandleIncomingMessage(instanceID, sender, messageText string, chatJID types.JID, messageID, senderID string) error {
	if !config.WarmingAutoReplyEnabled {
		return nil
	}

	room, err := warmingModel.GetActiveHumanRoom(instanceID, sender)
	if err != nil {
		log.Printf("[HUMAN_VS_BOT] Error checking room: %v", err)
		return fmt.Errorf("failed to check human room: %w", err)
	}

	if room == nil {
		return nil
	}

	// Save incoming human message to conversation history
	var userID int64
	if room.CreatedBy.Valid {
		userID = room.CreatedBy.Int64
	}
	if err := warmingModel.SaveHumanMessage(room.ID, instanceID, sender, messageText, userID); err != nil {
		log.Printf("[HUMAN_VS_BOT] Warning: failed to save human message: %v", err)
	}

	// Trigger WebSocket event for real-time UI update (Human message)
	publishHumanVsBotEvent(room, sender, instanceID, messageText, "SUCCESS", "", "HUMAN")

	answers := !inReplyCooldown(room.ID.String(), sender)

	// whatsmeow passes the next event of the account only after this function returns,
	// so nothing here may wait.
	go func() {
		// A dry run changes nothing on WhatsApp.
		if room.SendRealMessage {
			markIncomingRead(instanceID, messageID, senderID, chatJID)
		}
		if answers {
			processAutoReply(room, instanceID, sender, replyAddress(sender, chatJID))
		}
	}()
	return nil
}

// markIncomingRead sends a read receipt after a short human-like delay. Every
// step is best-effort: a failure only means the sender sees no blue tick.
func markIncomingRead(instanceID, messageID, senderID string, chatJID types.JID) {
	session, err := GetSession(instanceID)
	if err != nil || session.Client == nil {
		return
	}

	// Random delay 2-3 seconds before marking as read (more natural)
	// Read-receipt jitter, not a secret.
	// #nosec G404
	readDelay := time.Duration(2+rand.Intn(2)) * time.Second
	time.Sleep(readDelay)

	senderJID, parseErr := types.ParseJID(senderID)
	if parseErr != nil {
		log.Printf("[HUMAN_VS_BOT] Warning: failed to parse sender JID: %v", parseErr)
		return
	}

	if err := session.Client.MarkRead(context.Background(), []types.MessageID{messageID}, time.Now(), chatJID, senderJID); err != nil {
		log.Printf("[HUMAN_VS_BOT] Warning: failed to mark message as read: %v", err)
		return
	}
	log.Printf("[HUMAN_VS_BOT] ✓ Marked message as read after %v delay", readDelay)
}

// inReplyCooldown reports whether the room replied too recently. A room outside
// its cooldown is stamped immediately, so two concurrent messages cannot both
// pass.
func inReplyCooldown(roomKey, sender string) bool {
	if lastTime, ok := lastReplyTime.Load(roomKey); ok {
		elapsed := time.Since(lastTime.(time.Time))
		cooldown := time.Duration(config.WarmingAutoReplyCooldown) * time.Second

		if elapsed < cooldown {
			remaining := cooldown - elapsed
			log.Printf("[HUMAN_VS_BOT] Rate limit: ignoring message from %s (cooldown: %v remaining)", sender, remaining.Round(time.Second))
			return true
		}
	}

	lastReplyTime.Store(roomKey, time.Now())
	return false
}

// roomStillAnswers reads the room again. It returns nil when the room no longer
// answers this sender, for example after a pause, a stop or a deletion.
func roomStillAnswers(roomID uuid.UUID, instanceID, sender string) *warmingModel.WarmingRoom {
	room, err := warmingModel.GetActiveHumanRoom(instanceID, sender)
	if err != nil {
		log.Printf("[HUMAN_VS_BOT] Reply dropped, the room could not be read: %v", err)
		return nil
	}
	if room == nil || room.ID != roomID {
		log.Printf("[HUMAN_VS_BOT] Reply dropped, room %s is no longer active", roomID)
		return nil
	}
	return room
}

// processAutoReply answers a message after the delay of the room. The owner can
// change the room during the delay and while the AI writes, so the room is read
// again after each of them. The answers of a room go out one after the other, so each
// one finds the script line and the history that the one before left.
func processAutoReply(room *warmingModel.WarmingRoom, instanceID, sender string, address types.JID) {
	time.Sleep(calculateDelay(room))
	defer lockRoom(room.ID)()
	if room = roomStillAnswers(room.ID, instanceID, sender); room == nil {
		return
	}

	reply, err := chooseReply(room, instanceID, sender)
	if err != nil {
		log.Printf("[HUMAN_VS_BOT] No reply: %v", err)
		return
	}
	if reply.text == "" {
		return
	}

	current := roomStillAnswers(room.ID, instanceID, sender)
	if current == nil {
		return
	}
	if err := sendReply(instanceID, address, reply, current); err != nil {
		log.Printf("[HUMAN_VS_BOT] Error sending reply: %v", err)
		return
	}
	// Only a sent line is done. The next message gets the same line after a failure.
	if reply.lineID == 0 {
		return
	}
	if err := warmingModel.UpdateRoomProgress(room, reply.sequence, time.Now().Add(time.Minute)); err != nil {
		log.Printf("[HUMAN_VS_BOT] Error updating room progress: %v", err)
	}
}

// roomLocks holds one *sync.Mutex for each room that answered. Only the process that
// holds the WhatsApp session of the room answers in it.
var roomLocks sync.Map

// lockRoom waits until no other answer of the room is on its way. Call the result to
// release the room.
func lockRoom(roomID uuid.UUID) (unlock func()) {
	stored, _ := roomLocks.LoadOrStore(roomID, &sync.Mutex{})
	lock := stored.(*sync.Mutex)
	lock.Lock()
	return lock.Unlock
}

// autoReply is an answer before it is sent. An answer of the AI comes from no script
// line, so it has no line ID.
type autoReply struct {
	text     string
	lineID   int64
	sequence int // the place of the line in the script
	typing   int // the shortest "typing..." of the line in seconds
}

// chooseReply returns the answer of the AI or of the script. A failure of the AI
// goes into the log of the room, because its owner cannot read the server log.
func chooseReply(room *warmingModel.WarmingRoom, instanceID, sender string) (autoReply, error) {
	if !room.AIEnabled {
		return getScriptReply(room)
	}

	text, err := "", ai.ErrDisabled
	if config.AIEnabled {
		text, err = getAIReply(room)
	}
	if err == nil {
		return autoReply{text: text}, nil
	}
	reason := ai.FailureReason(err)
	logWarming(room.ID, 0, instanceID, sender, "", "FAILED", reason, room.CreatedBy.Int64)
	publishHumanVsBotEvent(room, instanceID, sender, "", "FAILED", reason, "BOT")
	if !room.FallbackToScript {
		return autoReply{}, err
	}
	log.Printf("[HUMAN_VS_BOT] AI failed, falling back to script: %v", err)
	return fallbackReply(room)
}

// fallbackReply returns the next script line in place of an AI answer. The end of
// the script does not finish the room, because the AI answers the next message.
func fallbackReply(room *warmingModel.WarmingRoom) (autoReply, error) {
	reply, err := nextScriptReply(room)
	if errors.Is(err, sql.ErrNoRows) {
		return autoReply{}, errors.New("the script has no line left in place of the AI answer")
	}
	return reply, err
}

func getAIReply(room *warmingModel.WarmingRoom) (string, error) {
	// The person never received the answers of an earlier dry run.
	history, err := warmingModel.GetConversationHistory(room.ID, room.WhitelistedNumber.String, config.AIConversationHistoryLimit, !room.SendRealMessage)
	if err != nil {
		return "", fmt.Errorf("failed to get conversation history: %w", err)
	}

	// Use room's AI configuration or defaults
	systemPrompt := room.AISystemPrompt
	if systemPrompt == "" {
		systemPrompt = "You are a helpful customer service assistant. Be friendly, concise, and professional."
	}

	maxTokens := room.AIMaxTokens
	if maxTokens == 0 {
		maxTokens = config.AIDefaultMaxTokens
	}

	// Generate AI reply
	reply, err := ai.GenerateReply(room.AIModel, systemPrompt, history, room.AITemperature, maxTokens)
	if err != nil {
		return "", fmt.Errorf("AI generation failed: %w", err)
	}

	log.Printf("[HUMAN_VS_BOT] AI generated reply (%d chars)", len(reply))

	return reply, nil
}

func getScriptReply(room *warmingModel.WarmingRoom) (autoReply, error) {
	reply, err := nextScriptReply(room)
	if errors.Is(err, sql.ErrNoRows) {
		if err := warmingModel.FinishRoom(room.ID); err != nil {
			return autoReply{}, fmt.Errorf("failed to finish room: %w", err)
		}
		return autoReply{}, nil
	}
	return reply, err
}

// nextScriptReply renders the next line that belongs to the bot. The person takes the
// part of ACTOR_B. The error wraps sql.ErrNoRows when no line is left. The order of
// the lines has gaps after one is deleted.
func nextScriptReply(room *warmingModel.WarmingRoom) (autoReply, error) {
	line, err := warmingModel.GetNextScriptLineOf("ACTOR_A", room.ScriptID, room.CurrentSequence)
	if err != nil {
		return autoReply{}, fmt.Errorf("failed to get script line: %w", err)
	}
	return autoReply{
		text:     helper.RenderSpintax(line.MessageContent),
		lineID:   line.ID,
		sequence: line.SequenceOrder,
		typing:   line.TypingDurationSec,
	}, nil
}

func calculateDelay(room *warmingModel.WarmingRoom) time.Duration {
	min := room.ReplyDelayMin
	max := room.ReplyDelayMax

	if max <= min {
		return time.Duration(min) * time.Second
	}

	// math/rand mirrors the pattern used by calculateNextRun; the wall-clock based
	// modulo produced near-deterministic choices under bursty load.
	// Reply-delay jitter, not a secret.
	// #nosec G404
	randomDelay := min + rand.Intn(max-min+1)
	return time.Duration(randomDelay) * time.Second
}

func sendReply(instanceID string, address types.JID, reply autoReply, room *warmingModel.WarmingRoom) error {
	message, lineID, recipient := reply.text, reply.lineID, address.User
	var userID int64
	if room.CreatedBy.Valid {
		userID = room.CreatedBy.Int64
	}

	if !room.SendRealMessage {
		logWarming(room.ID, lineID, instanceID, recipient, message, "SUCCESS", warmingModel.DryRunNote, userID)
		publishHumanVsBotEvent(room, instanceID, recipient, message, "SUCCESS", warmingModel.DryRunNote, "BOT")
		return nil
	}

	success, errMsg := SendWarmingMessageToPerson(instanceID, address, message, reply.typing)

	if !success {
		logWarming(room.ID, lineID, instanceID, recipient, message, "FAILED", errMsg, userID)
		publishHumanVsBotEvent(room, instanceID, recipient, message, "FAILED", errMsg, "BOT")
		return errors.New(errMsg)
	}

	logWarming(room.ID, lineID, instanceID, recipient, message, "SUCCESS", "", userID)
	publishHumanVsBotEvent(room, instanceID, recipient, message, "SUCCESS", "", "BOT")

	return nil
}

// logWarming records one bot warming log line. A logging failure must not abort
// the reply, so it is reported and then dropped.
func logWarming(roomID uuid.UUID, lineID int64, instanceID, recipient, message, status, errorMessage string, userID int64) {
	err := warmingModel.CreateWarmingLog(roomID, lineID, instanceID, recipient, message, status, errorMessage, "bot", userID)
	if err != nil {
		log.Printf("[HUMAN_VS_BOT] Failed to write warming log: %v", err)
	}
}

func publishHumanVsBotEvent(room *warmingModel.WarmingRoom, senderID, receiverID, message, status, errorMsg, actorRole string) {
	if Realtime == nil {
		return
	}

	event := ws.WsEvent{
		Event:     ws.EventWarmingMessage,
		Timestamp: time.Now().UTC(),
		// The sender can be a person, who is no instance that a user has access to.
		InstanceID: room.SenderInstanceID,
		Data: ws.WarmingMessageData{
			RoomID:             room.ID.String(),
			RoomName:           room.Name,
			SenderInstanceID:   senderID,
			ReceiverInstanceID: receiverID,
			Message:            message,
			SequenceOrder:      room.CurrentSequence,
			ActorRole:          actorRole,
			Status:             status,
			ErrorMessage:       errorMsg,
			Timestamp:          time.Now().UTC(),
		},
	}

	Realtime.Publish(event)
}
