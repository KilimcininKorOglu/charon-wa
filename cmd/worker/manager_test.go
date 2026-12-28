package main

import (
	"database/sql"
	"strings"
	"testing"
)

func baseWorkerConfig() WorkerConfig {
	return WorkerConfig{
		ID:                 1,
		UserID:             7,
		WorkerName:         "sales",
		Circle:             "circle-a",
		Application:        "crm",
		MessageType:        "direct",
		IntervalSeconds:    10,
		IntervalMaxSeconds: 20,
		Enabled:            true,
		WebhookURL:         sql.NullString{String: "https://example.com/hook", Valid: true},
		WebhookSecret:      sql.NullString{String: "old-secret", Valid: true},
	}
}

// Every setting an operator can edit must reach the running worker on the next
// configuration reload.
func TestEditedSettingRestartsWorker(t *testing.T) {
	edits := map[string]func(*WorkerConfig){
		"interval":        func(c *WorkerConfig) { c.IntervalSeconds = 11 },
		"interval max":    func(c *WorkerConfig) { c.IntervalMaxSeconds = 21 },
		"circle":          func(c *WorkerConfig) { c.Circle = "circle-b" },
		"application":     func(c *WorkerConfig) { c.Application = "*" },
		"message type":    func(c *WorkerConfig) { c.MessageType = "group" },
		"worker name":     func(c *WorkerConfig) { c.WorkerName = "support" },
		"allow media":     func(c *WorkerConfig) { c.AllowMedia = true },
		"webhook url":     func(c *WorkerConfig) { c.WebhookURL.String = "https://example.com/new" },
		"webhook removed": func(c *WorkerConfig) { c.WebhookURL = sql.NullString{} },
		"webhook secret":  func(c *WorkerConfig) { c.WebhookSecret.String = "new-secret" },
	}

	for name, edit := range edits {
		t.Run(name, func(t *testing.T) {
			running := NewWorkerInstance(baseWorkerConfig(), nil)
			latest := baseWorkerConfig()
			edit(&latest)

			if !needsRestart(running.config, latest) {
				t.Errorf("worker keeps the old value after an edit of %s", name)
			}
		})
	}
}

// An unedited row must never restart the worker. The names cover values the
// worker sanitises for its log lines, which differ from the stored text.
func TestUneditedConfigKeepsWorkerRunning(t *testing.T) {
	names := map[string]string{
		"plain":           "sales",
		"tab and newline": "sales\tteam\nforged line",
		"oversized":       strings.Repeat("x", 2000),
		"empty":           "",
	}

	for name, workerName := range names {
		t.Run(name, func(t *testing.T) {
			stored := baseWorkerConfig()
			stored.WorkerName = workerName
			running := NewWorkerInstance(stored, nil)

			if needsRestart(running.config, stored) {
				t.Error("worker would restart on every reload without an edit")
			}
		})
	}
}
