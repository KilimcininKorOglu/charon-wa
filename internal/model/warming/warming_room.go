package warming

import (
	"charon/database"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/lib/pq"
)

// ErrNumberInUse reports a whitelisted number that another active HUMAN_VS_BOT
// room answers already.
var ErrNumberInUse = errors.New("another active room already uses this number")

// numberConflict turns a violation of the unique index on the number of the
// active rooms into ErrNumberInUse. It returns every other error unchanged.
func numberConflict(err error) error {
	if conflict, ok := errors.AsType[*pq.Error](err); ok && conflict.Constraint == "idx_unique_active_human_room_per_instance" {
		return ErrNumberInUse
	}
	return err
}

// WarmingRoom represents warming_rooms table
type WarmingRoom struct {
	ID                 uuid.UUID
	Name               string
	SenderInstanceID   string
	ReceiverInstanceID string
	ScriptID           int64 // Mandatory: required for all room types
	CurrentSequence    int
	Status             string // STOPPED, ACTIVE, PAUSED, FINISHED
	IntervalMinSeconds int
	IntervalMaxSeconds int
	SendRealMessage    bool
	RoomType           string
	WhitelistedNumber  sql.NullString
	ReplyDelayMin      int
	ReplyDelayMax      int
	// AI Configuration
	AIEnabled        bool
	AIProvider       string
	AIModel          string
	AISystemPrompt   string
	AITemperature    float64
	AIMaxTokens      int
	FallbackToScript bool
	CreatedBy        sql.NullInt64
	NextRunAt        sql.NullTime
	LastRunAt        sql.NullTime
	CreatedAt        time.Time
	UpdatedAt        time.Time
}

// WarmingRoomResponse for JSON response
type WarmingRoomResponse struct {
	ID                 string `json:"id"`
	Name               string `json:"name"`
	SenderInstanceID   string `json:"senderInstanceId"`
	ReceiverInstanceID string `json:"receiverInstanceId"`
	ScriptID           int64  `json:"scriptId"`
	CurrentSequence    int    `json:"currentSequence"`
	Status             string `json:"status"`
	IntervalMinSeconds int    `json:"intervalMinSeconds"`
	IntervalMaxSeconds int    `json:"intervalMaxSeconds"`
	SendRealMessage    bool   `json:"sendRealMessage"`
	RoomType           string `json:"roomType"`
	WhitelistedNumber  string `json:"whitelistedNumber,omitempty"`
	ReplyDelayMin      int    `json:"replyDelayMin"`
	ReplyDelayMax      int    `json:"replyDelayMax"`
	// AI Configuration (New)
	AIEnabled        bool       `json:"aiEnabled"`
	AIProvider       string     `json:"aiProvider,omitempty"`
	AIModel          string     `json:"aiModel,omitempty"`
	AISystemPrompt   string     `json:"aiSystemPrompt,omitempty"`
	AITemperature    float64    `json:"aiTemperature"`
	AIMaxTokens      int        `json:"aiMaxTokens,omitempty"`
	FallbackToScript bool       `json:"fallbackToScript"`
	CreatedBy        *int64     `json:"createdBy,omitempty"`
	NextRunAt        *time.Time `json:"nextRunAt"`
	LastRunAt        *time.Time `json:"lastRunAt"`
	CreatedAt        time.Time  `json:"createdAt"`
	UpdatedAt        time.Time  `json:"updatedAt"`
}

// CreateWarmingRoomRequest for POST request
type CreateWarmingRoomRequest struct {
	Name               string `json:"name"`
	SenderInstanceID   string `json:"senderInstanceId"`
	ReceiverInstanceID string `json:"receiverInstanceId"`
	ScriptID           int64  `json:"scriptId"`
	IntervalMinSeconds int    `json:"intervalMinSeconds"`
	IntervalMaxSeconds int    `json:"intervalMaxSeconds"`
	SendRealMessage    bool   `json:"sendRealMessage"`
	RoomType           string `json:"roomType,omitempty"`
	WhitelistedNumber  string `json:"whitelistedNumber,omitempty"`
	ReplyDelayMin      int    `json:"replyDelayMin,omitempty"`
	ReplyDelayMax      int    `json:"replyDelayMax,omitempty"`
	// AI Configuration
	AIEnabled        bool    `json:"aiEnabled,omitempty"`
	AIProvider       string  `json:"aiProvider,omitempty"`
	AIModel          string  `json:"aiModel,omitempty"`
	AISystemPrompt   string  `json:"aiSystemPrompt,omitempty"`
	AITemperature    float64 `json:"aiTemperature,omitempty"`
	AIMaxTokens      int     `json:"aiMaxTokens,omitempty"`
	FallbackToScript bool    `json:"fallbackToScript,omitempty"`
}

// UpdateWarmingRoomRequest for PUT request. Fill it with UpdateRequest before the
// body is read, so that a field that the client omits keeps its stored value.
type UpdateWarmingRoomRequest struct {
	Name               string `json:"name"`
	ScriptID           int64  `json:"scriptId"`
	IntervalMinSeconds int    `json:"intervalMinSeconds"`
	IntervalMaxSeconds int    `json:"intervalMaxSeconds"`
	SendRealMessage    bool   `json:"sendRealMessage"`
	RoomType           string `json:"roomType,omitempty"`
	WhitelistedNumber  string `json:"whitelistedNumber,omitempty"`
	ReplyDelayMin      int    `json:"replyDelayMin,omitempty"`
	ReplyDelayMax      int    `json:"replyDelayMax,omitempty"`
	// AI Configuration
	AIEnabled        bool    `json:"aiEnabled,omitempty"`
	AIProvider       string  `json:"aiProvider,omitempty"`
	AIModel          string  `json:"aiModel,omitempty"`
	AISystemPrompt   string  `json:"aiSystemPrompt,omitempty"`
	AITemperature    float64 `json:"aiTemperature,omitempty"`
	AIMaxTokens      int     `json:"aiMaxTokens,omitempty"`
	FallbackToScript bool    `json:"fallbackToScript,omitempty"`
}

// UpdateRequest returns an update that changes nothing.
func (room *WarmingRoom) UpdateRequest() UpdateWarmingRoomRequest {
	return UpdateWarmingRoomRequest{
		Name:               room.Name,
		ScriptID:           room.ScriptID,
		IntervalMinSeconds: room.IntervalMinSeconds,
		IntervalMaxSeconds: room.IntervalMaxSeconds,
		SendRealMessage:    room.SendRealMessage,
		RoomType:           room.RoomType,
		WhitelistedNumber:  room.WhitelistedNumber.String,
		ReplyDelayMin:      room.ReplyDelayMin,
		ReplyDelayMax:      room.ReplyDelayMax,
		AIEnabled:          room.AIEnabled,
		AIProvider:         room.AIProvider,
		AIModel:            room.AIModel,
		AISystemPrompt:     room.AISystemPrompt,
		AITemperature:      room.AITemperature,
		AIMaxTokens:        room.AIMaxTokens,
		FallbackToScript:   room.FallbackToScript,
	}
}

// CreateWarmingRoom inserts new room
func CreateWarmingRoom(req *CreateWarmingRoomRequest, userID int64) (*WarmingRoom, error) {
	// The number arrives already normalised from the service layer, which is
	// the single place that decides its canonical form for both create and
	// update.
	if req.RoomType == "HUMAN_VS_BOT" && req.WhitelistedNumber != "" {
		if err := ensureWhitelistedNumberFree(req.WhitelistedNumber, req.SenderInstanceID, nil, ""); err != nil {
			return nil, err
		}
	}

	query := `
		INSERT INTO warming_rooms 
		(name, sender_instance_id, receiver_instance_id, script_id,
		 interval_min_seconds, interval_max_seconds, send_real_message,
		 room_type, whitelisted_number, reply_delay_min, reply_delay_max,
		 ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
		 created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $17, $18, $19, NOW(), NOW())
		RETURNING id, name, sender_instance_id, receiver_instance_id, script_id,
		          current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
		          room_type, whitelisted_number, reply_delay_min, reply_delay_max,
		          ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
		          created_by, next_run_at, last_run_at, created_at, updated_at
	`

	room := &WarmingRoom{}
	err := database.AppDB.QueryRow(
		query,
		req.Name,
		req.SenderInstanceID,
		req.ReceiverInstanceID,
		req.ScriptID,
		req.IntervalMinSeconds,
		req.IntervalMaxSeconds,
		req.SendRealMessage,
		req.RoomType,
		sql.NullString{String: req.WhitelistedNumber, Valid: req.WhitelistedNumber != ""},
		req.ReplyDelayMin,
		req.ReplyDelayMax,
		req.AIEnabled,
		req.AIProvider,
		req.AIModel,
		req.AISystemPrompt,
		req.AITemperature,
		req.AIMaxTokens,
		req.FallbackToScript,
		userID,
	).Scan(
		&room.ID,
		&room.Name,
		&room.SenderInstanceID,
		&room.ReceiverInstanceID,
		&room.ScriptID,
		&room.CurrentSequence,
		&room.Status,
		&room.IntervalMinSeconds,
		&room.IntervalMaxSeconds,
		&room.SendRealMessage,
		&room.RoomType,
		&room.WhitelistedNumber,
		&room.ReplyDelayMin,
		&room.ReplyDelayMax,
		&room.AIEnabled,
		&room.AIProvider,
		&room.AIModel,
		&room.AISystemPrompt,
		&room.AITemperature,
		&room.AIMaxTokens,
		&room.FallbackToScript,
		&room.CreatedBy,
		&room.NextRunAt,
		&room.LastRunAt,
		&room.CreatedAt,
		&room.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create warming room: %w", err)
	}

	return room, nil
}

// GetAllWarmingRooms retrieves all rooms with optional status filter
func GetAllWarmingRooms(status string, userID int64, isAdmin bool) ([]WarmingRoom, error) {
	var query string
	var args []any
	argIndex := 1

	if status != "" {
		query = `
			SELECT id, name, sender_instance_id, receiver_instance_id, script_id,
			       current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
			       room_type, whitelisted_number, reply_delay_min, reply_delay_max,
			       ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
			       created_by, next_run_at, last_run_at, created_at, updated_at
			FROM warming_rooms
			WHERE status = $1
		`
		args = append(args, status)
		argIndex++
	} else {
		query = `
			SELECT id, name, sender_instance_id, receiver_instance_id, script_id,
			       current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
			       room_type, whitelisted_number, reply_delay_min, reply_delay_max,
			       ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
			       created_by, next_run_at, last_run_at, created_at, updated_at
			FROM warming_rooms
			WHERE 1=1
		`
	}

	// A room without an owner belonged to a deleted user. Only admins see it,
	// because a room has no shared kind, as a script or a template has.
	if !isAdmin {
		query += fmt.Sprintf(" AND created_by = $%d", argIndex)
		args = append(args, userID)
	}

	query += " ORDER BY created_at DESC LIMIT 500"

	rows, err := database.AppDB.Query(query, args...)
	if err != nil {
		return nil, fmt.Errorf("failed to query warming rooms: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var rooms []WarmingRoom
	for rows.Next() {
		var room WarmingRoom
		err := rows.Scan(
			&room.ID,
			&room.Name,
			&room.SenderInstanceID,
			&room.ReceiverInstanceID,
			&room.ScriptID,
			&room.CurrentSequence,
			&room.Status,
			&room.IntervalMinSeconds,
			&room.IntervalMaxSeconds,
			&room.SendRealMessage,
			&room.RoomType,
			&room.WhitelistedNumber,
			&room.ReplyDelayMin,
			&room.ReplyDelayMax,
			&room.AIEnabled,
			&room.AIProvider,
			&room.AIModel,
			&room.AISystemPrompt,
			&room.AITemperature,
			&room.AIMaxTokens,
			&room.FallbackToScript,
			&room.CreatedBy,
			&room.NextRunAt,
			&room.LastRunAt,
			&room.CreatedAt,
			&room.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan warming room: %w", err)
		}
		rooms = append(rooms, room)
	}

	return rooms, rows.Err()
}

// GetWarmingRoomByID retrieves single room by ID
func GetWarmingRoomByID(id string) (*WarmingRoom, error) {
	roomID, err := uuid.Parse(id)
	if err != nil {
		return nil, fmt.Errorf("invalid room ID format: %w", err)
	}

	query := `
		SELECT id, name, sender_instance_id, receiver_instance_id, script_id,
		       current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
		       room_type, whitelisted_number, reply_delay_min, reply_delay_max,
		       ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
		       created_by, next_run_at, last_run_at, created_at, updated_at
		FROM warming_rooms
		WHERE id = $1
	`

	room := &WarmingRoom{}
	err = database.AppDB.QueryRow(query, roomID).Scan(
		&room.ID,
		&room.Name,
		&room.SenderInstanceID,
		&room.ReceiverInstanceID,
		&room.ScriptID,
		&room.CurrentSequence,
		&room.Status,
		&room.IntervalMinSeconds,
		&room.IntervalMaxSeconds,
		&room.SendRealMessage,
		&room.RoomType,
		&room.WhitelistedNumber,
		&room.ReplyDelayMin,
		&room.ReplyDelayMax,
		&room.AIEnabled,
		&room.AIProvider,
		&room.AIModel,
		&room.AISystemPrompt,
		&room.AITemperature,
		&room.AIMaxTokens,
		&room.FallbackToScript,
		&room.CreatedBy,
		&room.NextRunAt,
		&room.LastRunAt,
		&room.CreatedAt,
		&room.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("warming room not found")
		}
		return nil, fmt.Errorf("failed to get warming room: %w", err)
	}

	return room, nil
}

// requireAffectedRoom turns an empty update into the shared "not found" error.
func requireAffectedRoom(result sql.Result) error {
	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}
	if rows == 0 {
		return fmt.Errorf("warming room not found")
	}
	return nil
}

// ensureWhitelistedNumberFree rejects a number that another active or paused
// HUMAN_VS_BOT room answers on the same WhatsApp account. Rooms on different
// accounts do not conflict, so customers can have a contact in common. roomID is
// the room to leave out, or nil.
func ensureWhitelistedNumberFree(number, instanceID string, roomID *uuid.UUID, context string) error {
	var taken bool
	err := database.AppDB.QueryRow(`
		SELECT EXISTS (
			SELECT 1 FROM warming_rooms
			WHERE room_type = 'HUMAN_VS_BOT'
			  AND whitelisted_number = $1
			  AND sender_instance_id = $2
			  AND status IN ('ACTIVE', 'PAUSED')
			  AND id IS DISTINCT FROM $3
		)`, number, instanceID, roomID).Scan(&taken)
	if err != nil {
		return fmt.Errorf("failed to check duplicate whitelisted number: %w", err)
	}
	if taken {
		return fmt.Errorf("%s%w", context, ErrNumberInUse)
	}
	return nil
}

// UpdateWarmingRoom updates existing room. A new script starts at its first line,
// because the position in the old one means nothing there.
func UpdateWarmingRoom(id string, req *UpdateWarmingRoomRequest) error {
	roomID, err := uuid.Parse(id)
	if err != nil {
		return fmt.Errorf("invalid room ID format: %w", err)
	}

	// Check for duplicate whitelisted number if updating HUMAN_VS_BOT room
	if req.RoomType == "HUMAN_VS_BOT" && req.WhitelistedNumber != "" {
		// An update cannot change the account of the room.
		room, err := GetWarmingRoomByID(id)
		if err != nil {
			return err
		}
		if err := ensureWhitelistedNumberFree(req.WhitelistedNumber, room.SenderInstanceID, &roomID, ""); err != nil {
			return err
		}
	}

	query := `
		UPDATE warming_rooms
		SET name = $1, script_id = $2, interval_min_seconds = $3, interval_max_seconds = $4, send_real_message = $5,
		    room_type = $6, whitelisted_number = $7, reply_delay_min = $8, reply_delay_max = $9,
		    ai_enabled = $10, ai_provider = $11, ai_model = $12, ai_system_prompt = $13,
		    ai_temperature = $14, ai_max_tokens = $15, fallback_to_script = $16,
		    current_sequence = CASE WHEN script_id = $2 THEN current_sequence ELSE 0 END,
		    updated_at = NOW()
		WHERE id = $17
	`

	result, err := database.AppDB.Exec(
		query,
		req.Name,
		req.ScriptID,
		req.IntervalMinSeconds,
		req.IntervalMaxSeconds,
		req.SendRealMessage,
		req.RoomType,
		sql.NullString{String: req.WhitelistedNumber, Valid: req.WhitelistedNumber != ""},
		req.ReplyDelayMin,
		req.ReplyDelayMax,
		req.AIEnabled,
		req.AIProvider,
		req.AIModel,
		req.AISystemPrompt,
		req.AITemperature,
		req.AIMaxTokens,
		req.FallbackToScript,
		roomID,
	)
	if err != nil {
		return fmt.Errorf("failed to update warming room: %w", numberConflict(err))
	}

	return requireAffectedRoom(result)
}

// DeleteWarmingRoom deletes room by ID (CASCADE to warming_logs)
func DeleteWarmingRoom(id string) error {
	roomID, err := uuid.Parse(id)
	if err != nil {
		return fmt.Errorf("invalid room ID format: %w", err)
	}

	query := `DELETE FROM warming_rooms WHERE id = $1`

	result, err := database.AppDB.Exec(query, roomID)
	if err != nil {
		return fmt.Errorf("failed to delete warming room: %w", err)
	}

	return requireAffectedRoom(result)
}

// CheckRoomOwnership validates if user owns the room (Admin bypass)
func CheckRoomOwnership(roomID string, userID int64) (bool, error) {
	parsedID, err := uuid.Parse(roomID)
	if err != nil {
		return false, fmt.Errorf("invalid room ID format")
	}

	var ownerID sql.NullInt64
	err = database.AppDB.QueryRow("SELECT created_by FROM warming_rooms WHERE id = $1", parsedID).Scan(&ownerID)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, fmt.Errorf("room not found")
		}
		return false, err
	}

	// If created_by is NULL, deny ownership
	if !ownerID.Valid {
		return false, nil
	}

	return ownerID.Int64 == userID, nil
}

// UpdateRoomStatus updates room status and related fields
func UpdateRoomStatus(id string, status string, nextRunAt *time.Time) error {
	roomID, err := uuid.Parse(id)
	if err != nil {
		return fmt.Errorf("invalid room ID format: %w", err)
	}

	if status == "ACTIVE" {
		if err := checkActivationWhitelist(id, roomID); err != nil {
			return err
		}
	}

	query, args := roomStatusUpdate(status, roomID, nextRunAt)

	result, err := database.AppDB.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to update room status: %w", numberConflict(err))
	}

	return requireAffectedRoom(result)
}

// checkActivationWhitelist blocks activating a HUMAN_VS_BOT room whose
// whitelisted number is already claimed by another active room.
func checkActivationWhitelist(id string, roomID uuid.UUID) error {
	room, err := GetWarmingRoomByID(id)
	if err != nil {
		return fmt.Errorf("failed to get room: %w", err)
	}

	if room.RoomType != "HUMAN_VS_BOT" || room.WhitelistedNumber.String == "" {
		return nil
	}
	return ensureWhitelistedNumberFree(room.WhitelistedNumber.String, room.SenderInstanceID, &roomID, "cannot activate room: ")
}

// roomStatusUpdate builds the status update statement. A nil nextRunAt clears
// the column instead of writing a value.
func roomStatusUpdate(status string, roomID uuid.UUID, nextRunAt *time.Time) (string, []any) {
	if nextRunAt != nil {
		return `
			UPDATE warming_rooms
			SET status = $1, next_run_at = $2, updated_at = NOW()
			WHERE id = $3
		`, []any{status, nextRunAt, roomID}
	}
	return `
		UPDATE warming_rooms
		SET status = $1, next_run_at = NULL, updated_at = NOW()
		WHERE id = $2
	`, []any{status, roomID}
}

func ToWarmingRoomResponse(room WarmingRoom) WarmingRoomResponse {
	var nextRunAt *time.Time
	if room.NextRunAt.Valid {
		nextRunAt = &room.NextRunAt.Time
	}

	var lastRunAt *time.Time
	if room.LastRunAt.Valid {
		lastRunAt = &room.LastRunAt.Time
	}

	var whitelistedNumber string
	if room.WhitelistedNumber.Valid {
		whitelistedNumber = room.WhitelistedNumber.String
	}

	resp := WarmingRoomResponse{
		ID:                 room.ID.String(),
		Name:               room.Name,
		SenderInstanceID:   room.SenderInstanceID,
		ReceiverInstanceID: room.ReceiverInstanceID,
		ScriptID:           room.ScriptID,
		CurrentSequence:    room.CurrentSequence,
		Status:             room.Status,
		IntervalMinSeconds: room.IntervalMinSeconds,
		IntervalMaxSeconds: room.IntervalMaxSeconds,
		SendRealMessage:    room.SendRealMessage,
		RoomType:           room.RoomType,
		WhitelistedNumber:  whitelistedNumber,
		ReplyDelayMin:      room.ReplyDelayMin,
		ReplyDelayMax:      room.ReplyDelayMax,
		// AI Configuration (New)
		AIEnabled:        room.AIEnabled,
		AIProvider:       room.AIProvider,
		AIModel:          room.AIModel,
		AISystemPrompt:   room.AISystemPrompt,
		AITemperature:    room.AITemperature,
		AIMaxTokens:      room.AIMaxTokens,
		FallbackToScript: room.FallbackToScript,
		NextRunAt:        nextRunAt,
		LastRunAt:        lastRunAt,
		CreatedAt:        room.CreatedAt,
		UpdatedAt:        room.UpdatedAt,
	}

	if room.CreatedBy.Valid {
		createdBy := room.CreatedBy.Int64
		resp.CreatedBy = &createdBy
	}

	return resp
}

// TryLockRoom acquires a session-level pg advisory lock for a warming room so
// concurrent workers cannot execute the same room simultaneously. The returned
// *sql.Conn MUST be released via UnlockRoom once the critical section is done;
// leaving it open leaks a pooled connection and holds the advisory lock.
func TryLockRoom(ctx context.Context, roomID uuid.UUID) (*sql.Conn, bool, error) {
	conn, err := database.AppDB.Conn(ctx)
	if err != nil {
		return nil, false, err
	}

	var locked bool
	err = conn.QueryRowContext(ctx, `SELECT pg_try_advisory_lock(hashtext($1)::bigint)`, roomID.String()).Scan(&locked)
	if err != nil {
		_ = conn.Close()
		return nil, false, err
	}
	if !locked {
		_ = conn.Close()
		return nil, false, nil
	}
	return conn, true, nil
}

// UnlockRoom releases the session-level advisory lock acquired by TryLockRoom
// and returns the connection to the pool.
func UnlockRoom(conn *sql.Conn, roomID uuid.UUID) {
	if conn == nil {
		return
	}
	_, _ = conn.ExecContext(context.Background(), `SELECT pg_advisory_unlock(hashtext($1)::bigint)`, roomID.String())
	_ = conn.Close()
}

// GetActiveRoomsForWorker retrieves rooms ready for execution. One worker runs the
// rooms of all users, so the owners take turns: the room of each owner that waits
// longest comes before the second room of any owner.
func GetActiveRoomsForWorker(limit int) ([]WarmingRoom, error) {
	// The joined text is a constant of this package.
	// nosemgrep: go.lang.security.audit.database.string-formatted-query.string-formatted-query
	const query = `
		SELECT id, name, sender_instance_id, receiver_instance_id, script_id,
		       current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
		       room_type, whitelisted_number, reply_delay_min, reply_delay_max,
		       ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
		       created_by,
		       next_run_at, last_run_at, created_at, updated_at
		FROM (
			SELECT *, ROW_NUMBER() OVER (PARTITION BY created_by ORDER BY next_run_at) AS turn
			FROM warming_rooms
			WHERE status = 'ACTIVE'
			  AND room_type != 'HUMAN_VS_BOT'
			  AND next_run_at <= NOW()
			  AND ` + ownerMayUseInstances + `
		) AS due
		ORDER BY turn, next_run_at
		LIMIT $1
	`

	rows, err := database.AppDB.Query(query, limit)
	if err != nil {
		return nil, fmt.Errorf("failed to query active rooms: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var rooms []WarmingRoom
	for rows.Next() {
		var room WarmingRoom
		err := rows.Scan(
			&room.ID,
			&room.Name,
			&room.SenderInstanceID,
			&room.ReceiverInstanceID,
			&room.ScriptID,
			&room.CurrentSequence,
			&room.Status,
			&room.IntervalMinSeconds,
			&room.IntervalMaxSeconds,
			&room.SendRealMessage,
			&room.RoomType,
			&room.WhitelistedNumber,
			&room.ReplyDelayMin,
			&room.ReplyDelayMax,
			&room.AIEnabled,
			&room.AIProvider,
			&room.AIModel,
			&room.AISystemPrompt,
			&room.AITemperature,
			&room.AIMaxTokens,
			&room.FallbackToScript,
			&room.CreatedBy,
			&room.NextRunAt,
			&room.LastRunAt,
			&room.CreatedAt,
			&room.UpdatedAt,
		)
		if err != nil {
			return nil, fmt.Errorf("failed to scan room: %w", err)
		}
		rooms = append(rooms, room)
	}

	return rooms, rows.Err()
}

// UpdateRoomProgress updates room current sequence and next run time. room is the copy
// that chose the line. When the room was restarted or got another script during the
// send, its stored position stays.
func UpdateRoomProgress(room *WarmingRoom, sequence int, nextRunAt time.Time) error {
	query := `
		UPDATE warming_rooms
		SET current_sequence = $1, next_run_at = $2, last_run_at = NOW(), updated_at = NOW()
		WHERE id = $3 AND current_sequence = $4 AND script_id = $5
	`

	_, err := database.AppDB.Exec(query, sequence, nextRunAt, room.ID, room.CurrentSequence, room.ScriptID)
	return err
}

// FinishRoom marks an active room as finished. A room that its owner paused or
// stopped in the meantime keeps that status.
func FinishRoom(roomID uuid.UUID) error {
	query := `
		UPDATE warming_rooms
		SET status = 'FINISHED', next_run_at = NULL, updated_at = NOW()
		WHERE id = $1 AND status = 'ACTIVE'
	`

	_, err := database.AppDB.Exec(query, roomID)
	return err
}

// RestartRoom resets room to start from beginning
func RestartRoom(id string) error {
	query := `
		UPDATE warming_rooms
		SET current_sequence = 0,
		    status = 'ACTIVE',
		    next_run_at = NOW(),
		    updated_at = NOW()
		WHERE id = $1
	`

	result, err := database.AppDB.Exec(query, id)
	if err != nil {
		return fmt.Errorf("failed to restart room: %w", numberConflict(err))
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rowsAffected == 0 {
		return fmt.Errorf("room not found")
	}

	return nil
}

// GetActiveHumanRoom returns the active HUMAN_VS_BOT room that answers the given
// number from the given instance, or nil. Another user can receive messages from
// the same number on their own instance, and those must not reach this room.
func GetActiveHumanRoom(instanceID, senderNumber string) (*WarmingRoom, error) {
	query := `
		SELECT id, name, sender_instance_id, receiver_instance_id, script_id,
		       current_sequence, status, interval_min_seconds, interval_max_seconds, send_real_message,
		       room_type, whitelisted_number, reply_delay_min, reply_delay_max,
		       ai_enabled, ai_provider, ai_model, ai_system_prompt, ai_temperature, ai_max_tokens, fallback_to_script,
		       created_by,
		       next_run_at, last_run_at, created_at, updated_at
		FROM warming_rooms
		WHERE room_type = 'HUMAN_VS_BOT'
		  AND status = 'ACTIVE'
		  AND whitelisted_number = $1
		  AND sender_instance_id = $2
		  AND ` + ownerMayUseInstances + `
		LIMIT 1
	`

	room := &WarmingRoom{}
	err := database.AppDB.QueryRow(query, senderNumber, instanceID).Scan(
		&room.ID,
		&room.Name,
		&room.SenderInstanceID,
		&room.ReceiverInstanceID,
		&room.ScriptID,
		&room.CurrentSequence,
		&room.Status,
		&room.IntervalMinSeconds,
		&room.IntervalMaxSeconds,
		&room.SendRealMessage,
		&room.RoomType,
		&room.WhitelistedNumber,
		&room.ReplyDelayMin,
		&room.ReplyDelayMax,
		&room.AIEnabled,
		&room.AIProvider,
		&room.AIModel,
		&room.AISystemPrompt,
		&room.AITemperature,
		&room.AIMaxTokens,
		&room.FallbackToScript,
		&room.CreatedBy,
		&room.NextRunAt,
		&room.LastRunAt,
		&room.CreatedAt,
		&room.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, nil
		}
		return nil, fmt.Errorf("failed to get active human room: %w", err)
	}

	return room, nil
}
