package main

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	"charon/internal/helper"
)

type WorkerManager struct {
	client  *CharonClient
	workers map[int]*WorkerInstance
	mu      sync.RWMutex
	running sync.WaitGroup // every worker that has not ended, also a replaced one
	ctx     context.Context
	cancel  context.CancelFunc
}

func NewWorkerManager(client *CharonClient) *WorkerManager {
	ctx, cancel := context.WithCancel(context.Background())
	return &WorkerManager{
		client:  client,
		workers: make(map[int]*WorkerInstance),
		ctx:     ctx,
		cancel:  cancel,
	}
}

func (m *WorkerManager) Start() {
	log.Println("Worker Blast Outbox Manager started. Polling for configurations...")

	// Sweep any pre-existing orphaned `status=3` rows on startup so crash-left
	// messages from the last run are requeued immediately.
	if n, err := ReapStaleClaims(m.ctx, 10*time.Minute); err != nil {
		log.Printf("Startup reaper error: %v", err)
	} else if n > 0 {
		log.Printf("Startup reaper requeued %d stale outbox rows", n)
	}

	// Initial load
	refreshPhoneRegion(m.ctx)
	m.reloadConfigs()
	resumeCallbacks(m.ctx)

	// Periodic reload every 30 seconds
	ticker := time.NewTicker(30 * time.Second)
	reaper := time.NewTicker(60 * time.Second)
	go func() {
		for {
			select {
			case <-ticker.C:
				refreshPhoneRegion(m.ctx)
				m.reloadConfigs()
				resumeCallbacks(m.ctx)
			case <-reaper.C:
				if n, err := ReapStaleClaims(m.ctx, 10*time.Minute); err != nil {
					log.Printf("Reaper error: %v", err)
				} else if n > 0 {
					log.Printf("Reaper requeued %d stale outbox rows", n)
				}
			case <-m.ctx.Done():
				ticker.Stop()
				reaper.Stop()
				return
			}
		}
	}()
}

func (m *WorkerManager) reloadConfigs() {
	log.Println("Reloading blast outbox configurations from database...")

	configs, err := FetchWorkerConfigs(m.ctx)
	if err != nil {
		msg := fmt.Sprintf("Error fetching worker configs: %v", err)
		log.Print(msg)
		LogWorkerEvent(0, "SYSTEM", "ERROR", msg)
		return
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	// Keep track of configs we found to identify ones that need to be removed
	activeConfigIDs := make(map[int]bool)

	for _, config := range configs {
		activeConfigIDs[config.ID] = true
		m.applyConfig(config)
	}

	// Stop workers whose configs are no longer in DB or are disabled
	for id, worker := range m.workers {
		if !activeConfigIDs[id] {
			log.Printf("Worker ID %d (%s) is no longer active. Stopping...", id, worker.config.WorkerName)
			worker.Stop()
			delete(m.workers, id)
		}
	}
}

// needsRestart reports whether a running worker's settings no longer match the
// config just read from the database. The running name is already sanitized by
// NewWorkerInstance, so the stored name is compared in the same form.
func needsRestart(running, latest WorkerConfig) bool {
	return running.WorkerName != helper.SanitizeLogValue(latest.WorkerName) ||
		running.AllowMedia != latest.AllowMedia ||
		running.WebhookURL != latest.WebhookURL ||
		running.WebhookSecret != latest.WebhookSecret ||
		running.IntervalSeconds != latest.IntervalSeconds ||
		running.IntervalMaxSeconds != latest.IntervalMaxSeconds ||
		running.Circle != latest.Circle ||
		running.Application != latest.Application ||
		running.MessageType != latest.MessageType
}

// applyConfig starts a worker for a new config, or restarts the running one
// when its settings changed. The new worker begins after the last send of the old
// one, in the background, so the other configs do not wait for it. The caller
// must hold m.mu.
func (m *WorkerManager) applyConfig(config WorkerConfig) {
	existingWorker, exists := m.workers[config.ID]
	name := helper.SanitizeLogValue(config.WorkerName)

	switch {
	case !exists:
		log.Printf("Starting new worker ID %d: %s (Application: %s, Circle: %s, Interval: %ds)",
			config.ID, name, helper.SanitizeLogValue(config.Application), helper.SanitizeLogValue(config.Circle), config.IntervalSeconds)
	case needsRestart(existingWorker.config, config):
		log.Printf("Config changed for worker ID %d (%s). Restarting...", config.ID, name)
		existingWorker.Stop()
	default:
		return
	}

	newWorker := NewWorkerInstance(config, m.client)
	m.workers[config.ID] = newWorker
	m.running.Go(func() {
		if exists {
			<-existingWorker.done
		}
		newWorker.Start()
	})
}

// Stop ends every worker and waits until each stored the result of its last send.
func (m *WorkerManager) Stop() {
	m.cancel()
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, worker := range m.workers {
		worker.Stop()
	}
	m.running.Wait()
	log.Println("Worker Manager stopped.")
}
