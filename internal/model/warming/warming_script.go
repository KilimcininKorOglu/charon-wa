package warming

import (
	"charon/database"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/lib/pq"
)

// WarmingScript represents warming_scripts table
type WarmingScript struct {
	ID          int64
	Title       string
	Description sql.NullString
	Category    sql.NullString
	CreatedBy   sql.NullInt64
	CreatedAt   time.Time
	UpdatedAt   time.Time
}

// WarmingScriptResponse for JSON response
type WarmingScriptResponse struct {
	ID          int64     `json:"id"`
	Title       string    `json:"title"`
	Description string    `json:"description"`
	Category    string    `json:"category"`
	CreatedBy   *int64    `json:"createdBy,omitempty"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

// CreateWarmingScriptRequest for POST request
type CreateWarmingScriptRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

// UpdateWarmingScriptRequest for PUT request
type UpdateWarmingScriptRequest struct {
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
}

// CreateWarmingScript inserts new warming script
func CreateWarmingScript(req *CreateWarmingScriptRequest, userID int64) (*WarmingScript, error) {
	query := `
		INSERT INTO warming_scripts (title, description, category, created_by, created_at, updated_at)
		VALUES ($1, $2, $3, $4, NOW(), NOW())
		RETURNING id, title, description, category, created_by, created_at, updated_at
	`

	script := &WarmingScript{}
	err := database.AppDB.QueryRow(
		query,
		req.Title,
		nullString(req.Description),
		nullString(req.Category),
		userID,
	).Scan(
		&script.ID,
		&script.Title,
		&script.Description,
		&script.Category,
		&script.CreatedBy,
		&script.CreatedAt,
		&script.UpdatedAt,
	)

	if err != nil {
		return nil, fmt.Errorf("failed to create warming script: %w", err)
	}

	return script, nil
}

// GetAllWarmingScripts returns one page of the scripts that the user can see, with the
// number of all matches. An admin sees every script, another user also the shared
// ones. An empty q or category does not filter.
func GetAllWarmingScripts(q, category string, userID int64, isAdmin bool, limit, offset int) ([]WarmingScript, int, error) {
	q, category = strings.TrimSpace(q), strings.TrimSpace(category)

	var total int
	if err := database.AppDB.QueryRow(`
		SELECT COUNT(*) FROM warming_scripts
		WHERE ($1 OR created_by = $2 OR created_by IS NULL)
		  AND ($3::text = '' OR title ILIKE '%' || $3 || '%' OR description ILIKE '%' || $3 || '%')
		  AND ($4::text = '' OR category = $4)
	`, isAdmin, userID, q, category).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("failed to count warming scripts: %w", err)
	}

	// Scripts can share their time, so the ID keeps the pages stable.
	rows, err := database.AppDB.Query(`
		SELECT id, title, description, category, created_by, created_at, updated_at
		FROM warming_scripts
		WHERE ($1 OR created_by = $2 OR created_by IS NULL)
		  AND ($3::text = '' OR title ILIKE '%' || $3 || '%' OR description ILIKE '%' || $3 || '%')
		  AND ($4::text = '' OR category = $4)
		ORDER BY created_at DESC, id DESC LIMIT $5 OFFSET $6
	`, isAdmin, userID, q, category, limit, offset)
	if err != nil {
		return nil, 0, fmt.Errorf("failed to query warming scripts: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var scripts []WarmingScript
	for rows.Next() {
		var script WarmingScript
		err := rows.Scan(
			&script.ID,
			&script.Title,
			&script.Description,
			&script.Category,
			&script.CreatedBy,
			&script.CreatedAt,
			&script.UpdatedAt,
		)
		if err != nil {
			return nil, 0, fmt.Errorf("failed to scan warming script: %w", err)
		}
		scripts = append(scripts, script)
	}

	return scripts, total, rows.Err()
}

// ErrScriptNotFound means that no script has the ID.
var ErrScriptNotFound = errors.New("warming script not found")

// GetWarmingScriptByID retrieves single script by ID
func GetWarmingScriptByID(id int) (*WarmingScript, error) {
	query := `
		SELECT id, title, description, category, created_by, created_at, updated_at
		FROM warming_scripts
		WHERE id = $1
	`

	script := &WarmingScript{}
	err := database.AppDB.QueryRow(query, id).Scan(
		&script.ID,
		&script.Title,
		&script.Description,
		&script.Category,
		&script.CreatedBy,
		&script.CreatedAt,
		&script.UpdatedAt,
	)

	if err != nil {
		if err == sql.ErrNoRows {
			return nil, ErrScriptNotFound
		}
		return nil, fmt.Errorf("failed to get warming script: %w", err)
	}

	return script, nil
}

// UpdateWarmingScript updates existing script
func UpdateWarmingScript(id int, req *UpdateWarmingScriptRequest) error {
	query := `
		UPDATE warming_scripts
		SET title = $1, description = $2, category = $3, updated_at = NOW()
		WHERE id = $4
	`

	result, err := database.AppDB.Exec(
		query,
		req.Title,
		nullString(req.Description),
		nullString(req.Category),
		id,
	)
	if err != nil {
		return fmt.Errorf("failed to update warming script: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("warming script not found")
	}

	return nil
}

// ErrScriptInUse means that a room, also a finished one, still uses the script.
var ErrScriptInUse = errors.New("a warming room still uses this script")

// DeleteWarmingScript deletes script by ID (CASCADE to warming_script_lines)
func DeleteWarmingScript(id int) error {
	query := `DELETE FROM warming_scripts WHERE id = $1`

	result, err := database.AppDB.Exec(query, id)
	if conflict, ok := errors.AsType[*pq.Error](err); ok && conflict.Constraint == "fk_rooms_script" {
		return ErrScriptInUse
	}
	if err != nil {
		return fmt.Errorf("failed to delete warming script: %w", err)
	}

	rows, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("failed to get rows affected: %w", err)
	}

	if rows == 0 {
		return fmt.Errorf("warming script not found")
	}

	return nil
}

// ToWarmingScriptResponse converts WarmingScript to response format
func ToWarmingScriptResponse(script WarmingScript) WarmingScriptResponse {
	resp := WarmingScriptResponse{
		ID:        script.ID,
		Title:     script.Title,
		CreatedAt: script.CreatedAt,
		UpdatedAt: script.UpdatedAt,
	}

	if script.Description.Valid {
		resp.Description = script.Description.String
	}

	if script.Category.Valid {
		resp.Category = script.Category.String
	}

	if script.CreatedBy.Valid {
		createdBy := script.CreatedBy.Int64
		resp.CreatedBy = &createdBy
	}

	return resp
}

// Helper function to convert string to sql.NullString
func nullString(s string) sql.NullString {
	if strings.TrimSpace(s) == "" {
		return sql.NullString{Valid: false}
	}
	return sql.NullString{String: s, Valid: true}
}
