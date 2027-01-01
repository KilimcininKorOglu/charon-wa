package warming

import (
	"database/sql"
	"errors"
	"fmt"
	"log"
	"strings"
	"time"

	"charon/config"
	"charon/internal/helper"
	"charon/internal/model"
	warmingModel "charon/internal/model/warming"
)

var (
	ErrRoomNameRequired     = errors.New("name is required")
	ErrRoomSenderRequired   = errors.New("sender_instance_id is required")
	ErrRoomReceiverRequired = errors.New("receiver_instance_id is required")
	ErrRoomScriptRequired   = errors.New("script_id is required")
	ErrRoomIntervalInvalid  = errors.New("interval_max_seconds must be >= interval_min_seconds")
	ErrRoomNotFound         = errors.New("warming room not found")
	ErrRoomAlreadyActive    = errors.New("room is already active")
	ErrRoomNotActive        = errors.New("room is not active")
	ErrRoomSameInstance     = errors.New("sender and receiver cannot be the same instance")
	ErrRoomInstanceAccess   = errors.New("no permission to use the instances of the room")
	ErrRoomInstanceNotFound = errors.New("WhatsApp account not found")
)

// InvalidInput tells the client which value of its request is wrong. The text
// goes into the answer, so it never holds an error of the database.
type InvalidInput string

func (e InvalidInput) Error() string { return string(e) }

// Gemini/AI safety bounds: temperatures outside 0..2 produce degenerate output
// and token budgets outside 1..4096 either waste quota or drop completions.
const (
	aiTemperatureMin = 0.0
	aiTemperatureMax = 2.0
	aiMaxTokensMin   = 1
	aiMaxTokensMax   = 4096
)

func clampTemperature(v float64) float64 {
	if v < aiTemperatureMin {
		return aiTemperatureMin
	}
	if v > aiTemperatureMax {
		return aiTemperatureMax
	}
	return v
}

func clampMaxTokens(v int) int {
	if v < aiMaxTokensMin {
		return aiMaxTokensMin
	}
	if v > aiMaxTokensMax {
		return aiMaxTokensMax
	}
	return v
}

// validateRoomType rejects any room type the executor cannot run.
func validateRoomType(roomType string) error {
	if roomType != "BOT_VS_BOT" && roomType != "HUMAN_VS_BOT" {
		return InvalidInput("roomType must be BOT_VS_BOT or HUMAN_VS_BOT")
	}
	return nil
}

// validateRoomInstance checks that an instance exists, is online, and that the
// caller may use it. role names the instance in the error text ("sender"/"receiver").
// The access comes first, so the answer tells nothing about a foreign instance.
func validateRoomInstance(instanceID, role string, userID int64, isAdmin bool) error {
	if err := requireInstancePermission(instanceID, role, userID, isAdmin); err != nil {
		return err
	}
	instance, err := model.GetInstanceByInstanceID(instanceID)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("%w: %s %s", ErrRoomInstanceNotFound, role, instanceID)
	}
	if err != nil {
		return fmt.Errorf("failed to read the %s instance: %w", role, err)
	}
	if instance.Status != "online" {
		return InvalidInput(fmt.Sprintf("The %s WhatsApp account %s is not online", role, instanceID))
	}
	return nil
}

// requireInstancePermission refuses an instance that the caller may not use.
func requireInstancePermission(instanceID, role string, userID int64, isAdmin bool) error {
	if isAdmin {
		return nil
	}
	_, err := model.CheckUserInstancePermission(userID, instanceID)
	if errors.Is(err, model.ErrNoPermission) {
		return fmt.Errorf("%w: %s %s", ErrRoomInstanceAccess, role, instanceID)
	}
	if err != nil {
		return fmt.Errorf("failed to check the access to the %s instance: %w", role, err)
	}
	return nil
}

// requireOwnerAccess refuses a room whose owner may no longer use its instances.
// A room runs with the rights of its owner, so the caller does not matter here,
// not even an admin.
func requireOwnerAccess(id string) error {
	allowed, err := warmingModel.OwnerMayUseInstances(id)
	if err != nil {
		return fmt.Errorf("service: %w", err)
	}
	if !allowed {
		return ErrRoomInstanceAccess
	}
	return nil
}

// normalizeReplyDelays applies the HUMAN_VS_BOT reply delay defaults in place
// and rejects an inverted range.
func normalizeReplyDelays(minDelay, maxDelay *int) error {
	if *minDelay <= 0 {
		*minDelay = 10
	}
	if *maxDelay <= 0 {
		*maxDelay = 60
	}
	if *maxDelay < *minDelay {
		return InvalidInput("replyDelayMax must be at least replyDelayMin")
	}
	return nil
}

// normalizeIntervals applies the message interval defaults in place and rejects
// an inverted range.
func normalizeIntervals(minSeconds, maxSeconds *int) error {
	if *minSeconds <= 0 {
		*minSeconds = 5
	}
	if *maxSeconds <= 0 {
		*maxSeconds = 15
	}
	if *maxSeconds < *minSeconds {
		return ErrRoomIntervalInvalid
	}
	return nil
}

// verifyScriptAccess confirms the script exists and, for non-admins, that the
// caller owns it. A missing script and a foreign script report the same error
// so ownership cannot be probed.
func verifyScriptAccess(scriptID int, userID int64, isAdmin bool) error {
	if isAdmin {
		if _, err := warmingModel.GetWarmingScriptByID(scriptID); err != nil {
			if strings.Contains(err.Error(), "not found") {
				return errors.New("script not found")
			}
			return fmt.Errorf("failed to verify script: %w", err)
		}
		return nil
	}

	isOwner, err := warmingModel.CheckScriptOwnership(scriptID, userID)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return errors.New("script not found")
		}
		return fmt.Errorf("failed to verify script ownership: %w", err)
	}
	if !isOwner {
		return errors.New("script not found")
	}
	return nil
}

// validateBotVsBotRoom checks the two instances a BOT_VS_BOT room drives.
func validateBotVsBotRoom(req *warmingModel.CreateWarmingRoomRequest, userID int64, isAdmin bool) error {
	if strings.TrimSpace(req.SenderInstanceID) == "" {
		return ErrRoomSenderRequired
	}
	if strings.TrimSpace(req.ReceiverInstanceID) == "" {
		return ErrRoomReceiverRequired
	}
	if req.SenderInstanceID == req.ReceiverInstanceID {
		return ErrRoomSameInstance
	}
	if err := validateRoomInstance(req.SenderInstanceID, "sender", userID, isAdmin); err != nil {
		return err
	}
	return validateRoomInstance(req.ReceiverInstanceID, "receiver", userID, isAdmin)
}

// normalizeWhitelistedNumber rewrites the whitelisted number into its canonical
// bare E.164 form, in place. Auto-reply matching compares this value against an
// incoming message's sender verbatim, so create and update must produce exactly
// the same shape.
//
// A value that cannot be parsed as a phone number but is all digits is kept
// verbatim: an operator pastes a raw LID here when LID to phone-number
// resolution fails, and that LID is the only way the room can work.
func normalizeWhitelistedNumber(number *string) error {
	trimmed := strings.TrimSpace(*number)

	normalized, err := helper.NormalizePhone(trimmed)
	if err == nil {
		*number = normalized
		return nil
	}

	if isAllDigits(trimmed) {
		log.Printf("warming: whitelisted number %s is not a valid phone number, keeping it verbatim (LID?): %v",
			helper.SanitizeLogValue(trimmed), err)
		*number = trimmed
		return nil
	}

	return InvalidInput(fmt.Sprintf("whitelistedNumber is not valid: %v", err))
}

// normalizeAIProvider refuses a provider that Charon does not support, because its
// room would send the messages to another company than it shows.
func normalizeAIProvider(provider *string) error {
	if name := strings.TrimSpace(*provider); name != "" && !strings.EqualFold(name, config.ProviderGemini) {
		return InvalidInput("aiProvider must be " + config.ProviderGemini)
	}
	*provider = config.ProviderGemini
	return nil
}

func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// validateHumanVsBotRoom checks the bot side of a HUMAN_VS_BOT room and applies
// its reply delay defaults. The human is the receiver, so the receiver instance
// is cleared.
func validateHumanVsBotRoom(req *warmingModel.CreateWarmingRoomRequest, userID int64, isAdmin bool) error {
	if strings.TrimSpace(req.SenderInstanceID) == "" {
		return ErrRoomSenderRequired
	}
	if strings.TrimSpace(req.WhitelistedNumber) == "" {
		return InvalidInput("whitelistedNumber is required for HUMAN_VS_BOT")
	}
	if err := normalizeWhitelistedNumber(&req.WhitelistedNumber); err != nil {
		return err
	}
	if err := validateRoomInstance(req.SenderInstanceID, "sender", userID, isAdmin); err != nil {
		return err
	}
	if err := normalizeReplyDelays(&req.ReplyDelayMin, &req.ReplyDelayMax); err != nil {
		return err
	}

	req.ReceiverInstanceID = ""
	return nil
}

// validateCreateRoomRequest runs every check the create path needs and applies
// the request defaults in place.
func validateCreateRoomRequest(req *warmingModel.CreateWarmingRoomRequest, userID int64, isAdmin bool) error {
	if strings.TrimSpace(req.Name) == "" {
		return ErrRoomNameRequired
	}

	// Set default room_type if not provided
	if req.RoomType == "" {
		req.RoomType = "BOT_VS_BOT"
	}
	if err := validateRoomType(req.RoomType); err != nil {
		return err
	}

	if req.RoomType == "BOT_VS_BOT" {
		if err := validateBotVsBotRoom(req, userID, isAdmin); err != nil {
			return err
		}
	} else if err := validateHumanVsBotRoom(req, userID, isAdmin); err != nil {
		return err
	}

	if req.ScriptID <= 0 {
		return ErrRoomScriptRequired
	}
	if err := normalizeIntervals(&req.IntervalMinSeconds, &req.IntervalMaxSeconds); err != nil {
		return err
	}
	if err := normalizeAIProvider(&req.AIProvider); err != nil {
		return err
	}
	return verifyScriptAccess(int(req.ScriptID), userID, isAdmin)
}

// CreateWarmingRoomService creates new room with validation
func CreateWarmingRoomService(req *warmingModel.CreateWarmingRoomRequest, userID int64, isAdmin bool) (*warmingModel.WarmingRoom, error) {
	if err := validateCreateRoomRequest(req, userID, isAdmin); err != nil {
		return nil, err
	}

	// Clamp AI parameters to safe bounds before persisting.
	if req.AIEnabled {
		req.AITemperature = clampTemperature(req.AITemperature)
		if req.AIMaxTokens != 0 {
			req.AIMaxTokens = clampMaxTokens(req.AIMaxTokens)
		}
	}

	room, err := warmingModel.CreateWarmingRoom(req, userID)
	if err != nil {
		return nil, fmt.Errorf("service: %w", err)
	}

	return room, nil
}

// GetAllWarmingRoomsService retrieves all rooms with optional filter
func GetAllWarmingRoomsService(status string, userID int64, isAdmin bool) ([]warmingModel.WarmingRoom, error) {
	// Validate status if provided
	if status != "" {
		validStatuses := map[string]bool{
			"STOPPED":  true,
			"ACTIVE":   true,
			"PAUSED":   true,
			"FINISHED": true,
		}
		if !validStatuses[status] {
			return nil, fmt.Errorf("invalid status: must be STOPPED, ACTIVE, PAUSED, or FINISHED")
		}
	}

	rooms, err := warmingModel.GetAllWarmingRooms(status, userID, isAdmin)
	if err != nil {
		return nil, fmt.Errorf("service: %w", err)
	}

	return rooms, nil
}

// GetWarmingRoomByIDService retrieves single room by ID
func GetWarmingRoomByIDService(id string) (*warmingModel.WarmingRoom, error) {
	if strings.TrimSpace(id) == "" {
		return nil, errors.New("invalid room ID")
	}

	room, err := warmingModel.GetWarmingRoomByID(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, ErrRoomNotFound
		}
		return nil, fmt.Errorf("service: %w", err)
	}

	return room, nil
}

// validateHumanVsBotUpdate applies the HUMAN_VS_BOT checks of the update path.
// It is the update-side counterpart of validateHumanVsBotRoom, so both paths
// normalise the whitelisted number the same way. A stored number stays as it is,
// because its digits without a + could be read as a national number.
func validateHumanVsBotUpdate(req *warmingModel.UpdateWarmingRoomRequest, stored string) error {
	if strings.TrimSpace(req.WhitelistedNumber) == "" {
		return InvalidInput("whitelistedNumber is required for HUMAN_VS_BOT")
	}
	if req.WhitelistedNumber != stored {
		if err := normalizeWhitelistedNumber(&req.WhitelistedNumber); err != nil {
			return err
		}
	}
	return normalizeReplyDelays(&req.ReplyDelayMin, &req.ReplyDelayMax)
}

// validateUpdateRoomRequest runs every check the update path needs and applies
// the request defaults in place.
func validateUpdateRoomRequest(stored *warmingModel.WarmingRoom, req *warmingModel.UpdateWarmingRoomRequest, userID int64, isAdmin bool) error {
	if strings.TrimSpace(req.Name) == "" {
		return ErrRoomNameRequired
	}

	// The type is immutable after creation. An empty one means the stored one.
	if req.RoomType != "" && req.RoomType != stored.RoomType {
		return InvalidInput("roomType cannot be changed after creation. Create a new room instead")
	}
	req.RoomType = stored.RoomType

	if req.RoomType == "HUMAN_VS_BOT" {
		if err := validateHumanVsBotUpdate(req, stored.WhitelistedNumber.String); err != nil {
			return err
		}
	}

	if req.ScriptID <= 0 {
		return ErrRoomScriptRequired
	}
	if err := verifyScriptAccess(int(req.ScriptID), userID, isAdmin); err != nil {
		return err
	}
	if err := normalizeAIProvider(&req.AIProvider); err != nil {
		return err
	}
	return normalizeIntervals(&req.IntervalMinSeconds, &req.IntervalMaxSeconds)
}

// UpdateWarmingRoomService updates a room with validation. stored is the room before
// the update, whose UpdateRequest the request started from.
func UpdateWarmingRoomService(stored *warmingModel.WarmingRoom, req *warmingModel.UpdateWarmingRoomRequest, userID int64, isAdmin bool) error {
	id := stored.ID.String()
	if err := validateUpdateRoomRequest(stored, req, userID, isAdmin); err != nil {
		return err
	}
	if err := requireOwnerAccess(id); err != nil {
		return err
	}

	// Clamp AI parameters to safe bounds before persisting.
	req.AITemperature = clampTemperature(req.AITemperature)
	if req.AIMaxTokens != 0 {
		req.AIMaxTokens = clampMaxTokens(req.AIMaxTokens)
	}

	if err := warmingModel.UpdateWarmingRoom(id, req); err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrRoomNotFound
		}
		return fmt.Errorf("service: %w", err)
	}

	return nil
}

// DeleteWarmingRoomService deletes room by ID
func DeleteWarmingRoomService(id string) error {
	if strings.TrimSpace(id) == "" {
		return errors.New("invalid room ID")
	}

	err := warmingModel.DeleteWarmingRoom(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrRoomNotFound
		}
		return fmt.Errorf("service: %w", err)
	}

	return nil
}

// UpdateRoomStatusService updates room status with validation
func UpdateRoomStatusService(id string, newStatus string) error {
	// Validate status
	validStatuses := map[string]bool{
		"STOPPED":  true,
		"ACTIVE":   true,
		"PAUSED":   true,
		"FINISHED": true,
	}
	if !validStatuses[newStatus] {
		return fmt.Errorf("invalid status: must be STOPPED, ACTIVE, PAUSED, or FINISHED")
	}

	room, err := GetWarmingRoomByIDService(id)
	if err != nil {
		return err
	}

	// Validate status transitions
	if room.Status == newStatus {
		return fmt.Errorf("room is already in %s status", newStatus)
	}

	// Calculate next_run_at for ACTIVE status
	var nextRunAt *time.Time
	if newStatus == "ACTIVE" {
		if err := requireOwnerAccess(id); err != nil {
			return err
		}
		nextRun := time.Now().Add(time.Duration(room.IntervalMinSeconds) * time.Second)
		nextRunAt = &nextRun
	}

	err = warmingModel.UpdateRoomStatus(id, newStatus, nextRunAt)
	if err != nil {
		return fmt.Errorf("failed to update room status: %w", err)
	}

	return nil
}

// RestartRoomService restarts a room from beginning
func RestartRoomService(id string) error {
	if id == "" {
		return errors.New("invalid room ID")
	}

	// Check if room exists
	_, err := warmingModel.GetWarmingRoomByID(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrRoomNotFound
		}
		return fmt.Errorf("failed to verify room: %w", err)
	}

	if err := requireOwnerAccess(id); err != nil {
		return err
	}

	// Restart room
	err = warmingModel.RestartRoom(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return ErrRoomNotFound
		}
		return fmt.Errorf("service: %w", err)
	}

	return nil
}
