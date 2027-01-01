package warming

import (
	"errors"
	"fmt"
	"strings"

	warmingModel "charon/internal/model/warming"
)

var (
	ErrLogNotFound = errors.New("warming log not found")
)

// GetAllWarmingLogsService retrieves one page of the matching logs and the
// number of all matching logs. The handler checks page and limit.
func GetAllWarmingLogsService(roomID, status string, page, limit int, userID int64, isAdmin bool) ([]warmingModel.WarmingLog, int, error) {
	// Validate status if provided
	if status != "" {
		validStatuses := map[string]bool{
			"SUCCESS": true,
			"FAILED":  true,
		}
		if !validStatuses[status] {
			return nil, 0, fmt.Errorf("invalid status: must be SUCCESS or FAILED")
		}
	}

	logs, total, err := warmingModel.GetAllWarmingLogs(roomID, status, limit, (page-1)*limit, userID, isAdmin)
	if err != nil {
		return nil, 0, fmt.Errorf("service: %w", err)
	}

	return logs, total, nil
}

// GetWarmingLogByIDService retrieves single log by ID with RBAC
func GetWarmingLogByIDService(id int64, userID int64, isAdmin bool) (*warmingModel.WarmingLog, error) {
	if id <= 0 {
		return nil, errors.New("invalid log ID")
	}

	log, err := warmingModel.GetWarmingLogByID(id)
	if err != nil {
		if strings.Contains(err.Error(), "not found") {
			return nil, ErrLogNotFound
		}
		return nil, fmt.Errorf("service: %w", err)
	}

	// RBAC: Check ownership for non-admin users.
	// When created_by is NULL (worker-created log), fall back to room ownership.
	if !isAdmin {
		if log.CreatedBy.Valid {
			if log.CreatedBy.Int64 != userID {
				return nil, errors.New("forbidden: you do not own this log")
			}
		} else {
			// Worker-created log — check whether the user owns the parent room.
			isOwner, err := warmingModel.CheckRoomOwnership(log.RoomID.String(), userID)
			if err != nil {
				return nil, fmt.Errorf("failed to check the owner of the room: %w", err)
			}
			if !isOwner {
				return nil, errors.New("forbidden: you do not own this log")
			}
		}
	}

	return log, nil
}
