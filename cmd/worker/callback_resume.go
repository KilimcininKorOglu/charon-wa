package main

import (
	"context"
	"database/sql"
	"errors"
	"log"
	"strings"

	"charon/internal/webhooks"
)

// resumeCallbacks sends the callbacks that an ended worker left behind.
func resumeCallbacks(ctx context.Context) {
	deliveries, err := callbacks().Abandoned()
	if err != nil {
		log.Printf("Interrupted callbacks could not be read: %v", err)
		return
	}
	for _, d := range deliveries {
		resumeCallback(ctx, d)
	}
}

// resumeCallback uses the current settings of the config, also of a disabled one,
// because its message was sent. It drops a callback that has no receiver any more.
func resumeCallback(ctx context.Context, d webhooks.Delivery) {
	config, err := fetchCallbackConfig(ctx, d.Source)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		log.Printf("Interrupted callback %d waits, its worker config could not be read: %v", d.ID, err)
	case err != nil, strings.TrimSpace(config.WebhookURL.String) == "":
		if err := callbacks().Remove(d.ID); err != nil {
			log.Printf("Callback %d without a receiver could not be removed: %v", d.ID, err)
		}
	default:
		go NewWorkerInstance(config, nil).postCallback(callbacks(), d.ID, d.Body)
	}
}

// fetchCallbackConfig reads the part of a worker config that a callback needs.
func fetchCallbackConfig(ctx context.Context, id string) (WorkerConfig, error) {
	var config WorkerConfig
	err := ConfigDB.QueryRowContext(ctx, `
		SELECT id, worker_name, webhook_url, webhook_secret FROM outbox_worker_config WHERE id::text = $1
	`, id).Scan(&config.ID, &config.WorkerName, &config.WebhookURL, &config.WebhookSecret)
	return config, err
}
