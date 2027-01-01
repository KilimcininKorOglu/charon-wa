package service

import (
	"database/sql"
	"testing"

	"charon/internal/model"
)

// The API confirms a webhook change, so each later message must use the new URL. A
// message that read the old one just before the change must not bring it back.
func TestWebhookChangeDuringAReadIsNotOverwritten(t *testing.T) {
	stored := "https://old.example.com"
	read := func(string) (*model.Instance, error) {
		return &model.Instance{WebhookURL: sql.NullString{String: stored, Valid: true}}, nil
	}
	t.Cleanup(func() { InvalidateWebhookCache("changing") })

	_, err := cachedWebhookConfig("changing", func(id string) (*model.Instance, error) {
		old, err := read(id)
		stored = "https://new.example.com"
		InvalidateWebhookCache(id)
		return old, err
	})
	if err != nil {
		t.Fatal(err)
	}

	config, err := cachedWebhookConfig("changing", read)
	if err != nil {
		t.Fatal(err)
	}
	if config.URL != "https://new.example.com" {
		t.Errorf("the next message goes to %s, want the new URL", config.URL)
	}
}

// Without a change the config is read once.
func TestWebhookConfigIsReadOnce(t *testing.T) {
	t.Cleanup(func() { InvalidateWebhookCache("steady") })
	reads := 0
	for range 3 {
		_, err := cachedWebhookConfig("steady", func(string) (*model.Instance, error) {
			reads++
			return &model.Instance{}, nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if reads != 1 {
		t.Errorf("the config was read %d times, want once", reads)
	}
}
