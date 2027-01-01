package model

import (
	"charon/database"
	"charon/internal/helper"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

// Instance struct matching database table fields
type Instance struct {
	ID              int64
	InstanceID      string
	PhoneNumber     sql.NullString
	JID             sql.NullString
	Status          string
	IsConnected     bool
	Name            sql.NullString
	ProfilePicture  sql.NullString
	About           sql.NullString
	Platform        sql.NullString
	BatteryLevel    sql.NullInt64
	BatteryCharging sql.NullBool
	QRCode          sql.NullString
	QRExpiresAt     sql.NullTime
	CreatedAt       time.Time
	ConnectedAt     sql.NullTime
	DisconnectedAt  sql.NullTime
	LastSeen        sql.NullTime
	SessionData     []byte
	Circle          string
	WebhookURL      sql.NullString
	WebhookSecret   sql.NullString
	Used            bool           `json:"used"`
	Description     sql.NullString `json:"description"`
	CreatedBy       sql.NullInt64  `json:"created_by"`
}

type InstanceResp struct {
	ID                int64      `json:"id"`
	InstanceID        string     `json:"instanceId"`
	PhoneNumber       string     `json:"phoneNumber"`
	JID               string     `json:"jid"`
	Status            string     `json:"status"`
	IsConnected       bool       `json:"isConnected"`
	Name              string     `json:"name"`
	ProfilePicture    string     `json:"profilePicture"`
	About             string     `json:"about"`
	Platform          string     `json:"platform"`
	BatteryLevel      int64      `json:"batteryLevel"`
	BatteryCharging   bool       `json:"batteryCharging"`
	QRCode            string     `json:"qrCode"`
	QRExpiresAt       *time.Time `json:"qrExpiresAt"` // these times are null until they exist
	CreatedAt         time.Time  `json:"createdAt"`
	ConnectedAt       *time.Time `json:"connectedAt"`
	DisconnectedAt    *time.Time `json:"disconnectedAt"`
	LastSeen          *time.Time `json:"lastSeen"`
	ExistsInWhatsmeow bool       `json:"existsInWhatsmeow"`
	Circle            string     `json:"circle"`
	Used              bool       `json:"used"`
	Description       string     `json:"description"`
	CreatedBy         int64      `json:"createdBy,omitempty"`
	WebhookURL        string     `json:"webhookUrl"`
}

var ErrNoActiveInstance = errors.New("no active instance for this phone number")

// GetActiveInstanceByPhoneNumber returns the active (latest) instance for a
// given number. The number is looked up in its canonical form first, so a
// caller may pass any format the operator typed: "0555 123 45 67" finds the
// instance stored as "905551234567".
//
// The raw input is tried afterwards, because a row written before the
// normalisation backfill, or a LID, is not canonical and would otherwise stop
// resolving.
//
// userID limits the search to the instances assigned to this user, and nil searches
// all. Several users can link the same number, so the latest instance of all can
// belong to somebody else.
func GetActiveInstanceByPhoneNumber(phoneNumber string, userID *int64) (*Instance, error) {
	lastErr := ErrNoActiveInstance

	for _, candidate := range phoneLookupCandidates(phoneNumber) {
		inst, err := getActiveInstanceByExactPhone(candidate, userID)
		if err == nil {
			return inst, nil
		}
		if !errors.Is(err, ErrNoActiveInstance) {
			return nil, err
		}
		lastErr = err
	}

	return nil, lastErr
}

// phoneLookupCandidates lists the stored values that may hold this number, the
// canonical form first. The raw input is only added when it differs.
func phoneLookupCandidates(raw string) []string {
	trimmed := strings.TrimSpace(raw)

	normalized, err := helper.NormalizePhone(trimmed)
	if err != nil || normalized == trimmed {
		return []string{trimmed}
	}
	return []string{normalized, trimmed}
}

func getActiveInstanceByExactPhone(phoneNumber string, userID *int64) (*Instance, error) {
	query := `
        SELECT
            id,
            instance_id,
            phone_number,
            jid,
            status,
            is_connected,
            name,
            profile_picture,
            about,
            platform,
            battery_level,
            battery_charging,
            qr_code,
            qr_expires_at,
            created_at,
            connected_at,
            disconnected_at,
            last_seen,
            session_data
        FROM instances
        WHERE phone_number = $1
          AND status = 'online'
          AND is_connected = true
          AND ($2::bigint IS NULL OR EXISTS (
                SELECT 1 FROM user_instances ui
                WHERE ui.user_id = $2 AND ui.instance_id = instances.instance_id))
        ORDER BY connected_at DESC, created_at DESC
        LIMIT 1
    `

	inst := &Instance{}
	err := database.AppDB.QueryRow(query, phoneNumber, userID).Scan(
		&inst.ID,
		&inst.InstanceID,
		&inst.PhoneNumber,
		&inst.JID,
		&inst.Status,
		&inst.IsConnected,
		&inst.Name,
		&inst.ProfilePicture,
		&inst.About,
		&inst.Platform,
		&inst.BatteryLevel,
		&inst.BatteryCharging,
		&inst.QRCode,
		&inst.QRExpiresAt,
		&inst.CreatedAt,
		&inst.ConnectedAt,
		&inst.DisconnectedAt,
		&inst.LastSeen,
		&inst.SessionData,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrNoActiveInstance
		}
		return nil, err
	}

	return inst, nil
}

// Insert instance info into custom database table
func InsertInstance(in *Instance) error {
	query := `
    INSERT INTO instances (
        instance_id, status, is_connected, created_at, session_data, circle, used, created_by
    ) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`
	_, err := database.AppDB.Exec(
		query,
		in.InstanceID,
		in.Status,
		in.IsConnected,
		in.CreatedAt,
		in.SessionData,
		in.Circle,
		true, // Default used = true
		in.CreatedBy,
	)
	return err
}

// Update QR status (e.g. expired)
func UpdateInstanceQR(instanceID, qr string, expiresAt time.Time) error {
	query := `
        UPDATE instances
        SET qr_code = $1, qr_expires_at = $2, status = $3
        WHERE instance_id = $4
    `
	_, err := database.AppDB.Exec(query, qr, expiresAt, "qr_required", instanceID)
	return err
}

// InstanceFilter selects a page of the instances that a caller may see.
type InstanceFilter struct {
	UserID *int64   // only the instances assigned to this user; nil means all
	Only   []string // only these instance IDs; nil means all
	Limit  int
	Offset int
}

const instanceFilterSQL = `
        WHERE ($1::bigint IS NULL OR EXISTS (
                SELECT 1 FROM user_instances ui
                WHERE ui.user_id = $1 AND ui.instance_id = instances.instance_id))
          AND ($2::text[] IS NULL OR instance_id = ANY($2))`

// ListInstances returns one page of the matching instances and the number of
// all matching instances. It never reads the WhatsApp session blob.
func ListInstances(filter InstanceFilter) ([]Instance, int, error) {
	only := pq.Array(filter.Only)

	var total int
	err := database.AppDB.QueryRow(`SELECT COUNT(*) FROM instances`+instanceFilterSQL, filter.UserID, only).Scan(&total)
	if err != nil {
		return nil, 0, err
	}

	query := `
        SELECT
            id,
            instance_id,
            phone_number,
            jid,
            status,
            is_connected,
            name,
            profile_picture,
            about,
            platform,
            battery_level,
            battery_charging,
            qr_code,
            qr_expires_at,
            created_at,
            connected_at,
            disconnected_at,
            last_seen,
            COALESCE(circle, ''),
            used,
            description,
            created_by,
            webhook_url
        FROM instances` + instanceFilterSQL + `
        ORDER BY
            CASE WHEN circle = 'one' THEN 0 ELSE 1 END,
            circle ASC,
            used DESC,
            is_connected DESC,
            created_at DESC,
            id DESC
        LIMIT $3 OFFSET $4
    `

	rows, err := database.AppDB.Query(query, filter.UserID, only, filter.Limit, filter.Offset)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = rows.Close() }()

	var instances []Instance
	for rows.Next() {
		var inst Instance

		err = rows.Scan(
			&inst.ID,
			&inst.InstanceID,
			&inst.PhoneNumber,
			&inst.JID,
			&inst.Status,
			&inst.IsConnected,
			&inst.Name,
			&inst.ProfilePicture,
			&inst.About,
			&inst.Platform,
			&inst.BatteryLevel,
			&inst.BatteryCharging,
			&inst.QRCode,
			&inst.QRExpiresAt,
			&inst.CreatedAt,
			&inst.ConnectedAt,
			&inst.DisconnectedAt,
			&inst.LastSeen,
			&inst.Circle,
			&inst.Used,
			&inst.Description,
			&inst.CreatedBy,
			&inst.WebhookURL,
		)

		if err != nil {
			return nil, 0, fmt.Errorf("scan instance: %w", err)
		}

		instances = append(instances, inst)
	}

	return instances, total, rows.Err()
}

// Update for WhatsApp eventHandler
func UpdateInstanceOnConnected(instanceID, jid, phoneNumber, platform string) error {
	query := `
        UPDATE instances
        SET
            jid = $1,
            phone_number = $2,
            platform = $3,
            status = 'online',
            is_connected = true,
            connected_at = NOW() AT TIME ZONE 'UTC',
            last_seen = NOW() AT TIME ZONE 'UTC'
        WHERE instance_id = $4
    `
	_, err := database.AppDB.Exec(query, jid, phoneNumber, platform, instanceID)
	return err
}

func UpdateInstanceOnDisconnected(instanceID string) error {
	query := `
        UPDATE instances
        SET
            status = 'disconnected',
            is_connected = false,
            disconnected_at = NOW() AT TIME ZONE 'UTC'
        WHERE instance_id = $1
    `
	_, err := database.AppDB.Exec(query, instanceID)
	return err
}

func UpdateInstanceOnLoggedOut(instanceID string) error {
	query := `
        UPDATE instances
        SET
            status = 'logged_out',
            is_connected = false,
            disconnected_at = NOW() AT TIME ZONE 'UTC'
        WHERE instance_id = $1
    `
	_, err := database.AppDB.Exec(query, instanceID)
	return err
}

// Update status via logout API
func UpdateInstanceStatus(instanceID, status string, isConnected bool, disconnectedAt time.Time) error {
	query := `
        UPDATE instances
        SET status = $1, is_connected = $2, disconnected_at = $3
        WHERE instance_id = $4
    `
	_, err := database.AppDB.Exec(query, status, isConnected, disconnectedAt, instanceID)
	return err
}

// Get instance by JID
func GetInstanceByJID(jid string) (*Instance, error) {

	query := `
        SELECT
            id,
            instance_id,
            phone_number,
            jid,
            status,
            is_connected,
            name,
            profile_picture,
            about,
            platform,
            battery_level,
            battery_charging,
            qr_code,
            qr_expires_at,
            created_at,
            connected_at,
            disconnected_at,
            last_seen,
            session_data
        FROM instances
        WHERE jid = $1
        ORDER BY created_at DESC
        LIMIT 1
    `

	inst := &Instance{}
	err := database.AppDB.QueryRow(query, jid).Scan(
		&inst.ID,
		&inst.InstanceID,
		&inst.PhoneNumber,
		&inst.JID,
		&inst.Status,
		&inst.IsConnected,
		&inst.Name,
		&inst.ProfilePicture,
		&inst.About,
		&inst.Platform,
		&inst.BatteryLevel,
		&inst.BatteryCharging,
		&inst.QRCode,
		&inst.QRExpiresAt,
		&inst.CreatedAt,
		&inst.ConnectedAt,
		&inst.DisconnectedAt,
		&inst.LastSeen,
		&inst.SessionData,
	)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, err // so caller can distinguish ErrNoRows
		}
		return nil, fmt.Errorf("GetInstanceByJID scan error: %w", err)
	}

	return inst, nil
}

// Get instance by INSTANCE ID
func GetInstanceByInstanceID(instanceID string) (*Instance, error) {

	query := `
        SELECT
            id,
            instance_id,
            phone_number,
            jid,
            status,
            is_connected,
            name,
            profile_picture,
            about,
            platform,
            battery_level,
            battery_charging,
            qr_code,
            qr_expires_at,
            created_at,
            connected_at,
            disconnected_at,
            last_seen,
            session_data,
			webhook_url,
			webhook_secret,
			used,
			description,
			created_by
        FROM instances
        WHERE instance_id = $1
        LIMIT 1
    `

	inst := &Instance{}
	err := database.AppDB.QueryRow(query, instanceID).Scan(
		&inst.ID,
		&inst.InstanceID,
		&inst.PhoneNumber,
		&inst.JID,
		&inst.Status,
		&inst.IsConnected,
		&inst.Name,
		&inst.ProfilePicture,
		&inst.About,
		&inst.Platform,
		&inst.BatteryLevel,
		&inst.BatteryCharging,
		&inst.QRCode,
		&inst.QRExpiresAt,
		&inst.CreatedAt,
		&inst.ConnectedAt,
		&inst.DisconnectedAt,
		&inst.LastSeen,
		&inst.SessionData,
		&inst.WebhookURL,
		&inst.WebhookSecret,
		&inst.Used,
		&inst.Description,
		&inst.CreatedBy,
	)
	if err != nil {
		return nil, err
	}

	return inst, nil
}

// Delete instance from custom table
func DeleteInstanceByInstanceID(instanceID string) error {
	_, err := database.AppDB.Exec(`DELETE FROM instances WHERE instance_id = $1`, instanceID)
	return err
}

// timeOrNil returns nil for a NULL column.
func timeOrNil(value sql.NullTime) *time.Time {
	if !value.Valid {
		return nil
	}
	return &value.Time
}

// ToResponse converts the internal row into its JSON form. A NULL text or number
// becomes the zero value of its type, and a NULL time becomes null.
func ToResponse(inst Instance) InstanceResp {
	return InstanceResp{
		ID:              inst.ID,
		InstanceID:      inst.InstanceID,
		JID:             inst.JID.String,
		Status:          inst.Status,
		IsConnected:     inst.IsConnected,
		Circle:          inst.Circle,
		PhoneNumber:     inst.PhoneNumber.String,
		Name:            inst.Name.String,
		ProfilePicture:  inst.ProfilePicture.String,
		About:           inst.About.String,
		Platform:        inst.Platform.String,
		BatteryLevel:    inst.BatteryLevel.Int64,
		BatteryCharging: inst.BatteryCharging.Bool,
		QRCode:          inst.QRCode.String,
		QRExpiresAt:     timeOrNil(inst.QRExpiresAt),
		CreatedAt:       inst.CreatedAt,
		ConnectedAt:     timeOrNil(inst.ConnectedAt),
		DisconnectedAt:  timeOrNil(inst.DisconnectedAt),
		LastSeen:        timeOrNil(inst.LastSeen),
		Description:     inst.Description.String,
		Used:            inst.Used,
		CreatedBy:       inst.CreatedBy.Int64,
		WebhookURL:      inst.WebhookURL.String,
	}
}

// UpdateInstanceFieldsRequest for PATCH /instances/:instanceId
type UpdateInstanceFieldsRequest struct {
	Used        *bool   `json:"used"`        // pointer to allow null (optional)
	Description *string `json:"description"` // pointer to allow null (optional)
	Circle      *string `json:"circle"`      // pointer to allow null (optional)
}

// UpdateInstanceFields updates the used, description, and circle fields
func UpdateInstanceFields(instanceID string, req *UpdateInstanceFieldsRequest) error {
	// Build dynamic query based on what fields are provided
	query := "UPDATE instances SET "
	args := []any{}
	argCount := 1
	updates := []string{}

	if req.Used != nil {
		updates = append(updates, fmt.Sprintf("used = $%d", argCount))
		args = append(args, *req.Used)
		argCount++
	}

	if req.Description != nil {
		updates = append(updates, fmt.Sprintf("description = $%d", argCount))
		args = append(args, *req.Description)
		argCount++
	}

	if req.Circle != nil {
		updates = append(updates, fmt.Sprintf("circle = $%d", argCount))
		args = append(args, *req.Circle)
		argCount++
	}

	if len(updates) == 0 {
		return fmt.Errorf("no fields to update")
	}

	// Each fragment holds only a $N placeholder. Every value travels in args.
	// #nosec G202
	query += strings.Join(updates, ", ") + fmt.Sprintf(" WHERE instance_id = $%d", argCount)
	args = append(args, instanceID)

	result, err := database.AppDB.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("failed to update instance: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return sql.ErrNoRows
	}

	return nil
}
