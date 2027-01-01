package warming

import (
	"charon/database"
	"database/sql"
	"encoding/json"
	"fmt"
	// The random numbers only pick a template text and a typing time and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
)

// TemplateLine represents a single line in template
type TemplateLine struct {
	ActorRole      string   `json:"actorRole"`
	MessageType    string   `json:"messageType,omitempty"` // QUESTION, ANSWER, ANSWER_AND_QUESTION, STATEMENT
	MessageOptions []string `json:"messageOptions"`
}

// randomTemplate returns the lines of a random template of the category. As in the
// list of templates, a user gets only their own and the shared ones, because a
// template holds message texts. A template without lines is left out.
func randomTemplate(category string, userID int64, isAdmin bool) ([]TemplateLine, error) {
	query := `
		SELECT structure
		FROM warming_templates
		WHERE category = $1
		  AND ($2 OR created_by = $3 OR created_by IS NULL)
		  AND structure NOT IN ('[]'::jsonb, 'null'::jsonb)
		ORDER BY RANDOM()
		LIMIT 1
	`

	var structureJSON []byte
	err := database.AppDB.QueryRow(query, category, isAdmin, userID).Scan(&structureJSON)
	if err != nil {
		if err == sql.ErrNoRows {
			return nil, fmt.Errorf("%w: %s", ErrTemplateNotFound, category)
		}
		return nil, fmt.Errorf("failed to query template: %w", err)
	}

	var lines []TemplateLine
	if err := json.Unmarshal(structureJSON, &lines); err != nil {
		return nil, fmt.Errorf("failed to unmarshal template structure: %w", err)
	}

	return lines, nil
}

// GenerateConversationLines generates conversation lines based on template from database.
// Errors are propagated so callers can surface missing-category / malformed-template problems
// instead of silently persisting an unchanged script.
func GenerateConversationLines(category string, lineCount int, userID int64, isAdmin bool) ([]TemplateLine, error) {
	templateLines, err := randomTemplate(category, userID, isAdmin)
	if err != nil {
		return nil, err
	}

	var result []TemplateLine
	templateIndex := 0

	for range lineCount {
		// Loop through template lines
		if templateIndex >= len(templateLines) {
			templateIndex = 0 // Restart from beginning
		}

		templateLine := templateLines[templateIndex]
		if len(templateLine.MessageOptions) == 0 {
			return nil, fmt.Errorf("template for %q has an entry without messageOptions", category)
		}

		// Random select from message options
		// Picks message wording, not a secret.
		// #nosec G404
		selectedMessage := templateLine.MessageOptions[rand.Intn(len(templateLine.MessageOptions))]

		result = append(result, TemplateLine{
			ActorRole:      templateLine.ActorRole,
			MessageOptions: []string{selectedMessage},
		})

		templateIndex++
	}

	return result, nil
}

// RandomTypingDuration returns random typing duration between 3-7 seconds
func RandomTypingDuration() int {
	// Conversation pacing jitter, not a secret.
	// #nosec G404
	return rand.Intn(5) + 3 // 3-7 seconds
}
