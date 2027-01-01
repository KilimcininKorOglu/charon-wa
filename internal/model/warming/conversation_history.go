package warming

import (
	"fmt"
	"log"
	"time"

	"charon/database"
	"charon/internal/service/ai"

	"github.com/google/uuid"
)

// ConversationHistory represents a conversation log entry
type ConversationHistory struct {
	ID        int64
	RoomID    uuid.UUID
	Sender    string // "human" or "bot"
	Message   string
	CreatedAt time.Time
}

// DryRunNote marks a log entry of an answer that was only simulated.
const DryRunNote = "dry-run mode"

// GetConversationHistory retrieves the last N messages between the room and the
// contact. The number of a room can change, and the next person must not get answers
// from the messages of the one before. A failed message is no part of the history,
// because the person never received it. The same holds for the answers of a dry run,
// which only the room that still simulates asks for.
func GetConversationHistory(roomID uuid.UUID, contact string, limit int, withSimulated bool) ([]ai.ConversationMessage, error) {
	query := `
		SELECT sender_type, message_content, executed_at 
		FROM warming_logs 
		WHERE room_id = $1 
		AND ((sender_type = 'human' AND sender_instance_id = $2)
		  OR (sender_type = 'bot' AND receiver_instance_id = $2))
		AND status = 'SUCCESS'
		AND ($4 OR error_message IS DISTINCT FROM $5)
		ORDER BY executed_at DESC
		LIMIT $3
	`

	rows, err := database.AppDB.Query(query, roomID, contact, limit, withSimulated, DryRunNote)
	if err != nil {
		return nil, fmt.Errorf("failed to query conversation history: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var messages []ai.ConversationMessage
	for rows.Next() {
		var msg ai.ConversationMessage
		var executedAt time.Time

		if err := rows.Scan(&msg.Sender, &msg.Message, &executedAt); err != nil {
			log.Printf("Warning: failed to scan conversation message: %v", err)
			continue
		}

		messages = append(messages, msg)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("failed to read conversation history: %w", err)
	}

	// Reverse to get chronological order (oldest first)
	for i, j := 0, len(messages)-1; i < j; i, j = i+1, j-1 {
		messages[i], messages[j] = messages[j], messages[i]
	}

	return messages, nil
}

// SaveHumanMessage saves incoming human message to conversation history
func SaveHumanMessage(roomID uuid.UUID, instanceID, sender, message string, userID int64) error {
	// This will be saved via CreateWarmingLog with sender_type='human'
	// sender (human phone) should be senderInstanceID
	// instanceID (bot) should be receiverInstanceID
	return CreateWarmingLog(roomID, 0, sender, instanceID, message, "SUCCESS", "", "human", userID)
}
