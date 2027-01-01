package service

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strconv"
	"sync"
	"time"

	"charon/config"
	"charon/database"
	"charon/internal/helper"
	"charon/internal/model"
	"charon/internal/webhooks"
)

// Webhook config struct with TTL
type WebhookConfig struct {
	URL       string
	Secret    string
	ExpiresAt time.Time // Expiry time for cache entry
}

// Cache for webhook config (avoid N+1 query)
var (
	webhookCache      = make(map[string]*WebhookConfig)
	webhookCacheMutex sync.RWMutex
	webhookCacheTTL   = 5 * time.Minute // Cache valid for 5 minutes
	// webhookChanges counts the invalidations. A config that was read before one of
	// them is old and must not enter the cache after it.
	webhookChanges uint64
)

type WebhookPayload struct {
	Event     string    `json:"event"`
	Timestamp time.Time `json:"timestamp"`
	Data      any       `json:"data"`
}

// Get webhook config with caching + TTL
func GetWebhookConfig(instanceID string) (*WebhookConfig, error) {
	return cachedWebhookConfig(instanceID, model.GetInstanceByInstanceID)
}

func cachedWebhookConfig(instanceID string, read func(string) (*model.Instance, error)) (*WebhookConfig, error) {
	// Check cache first
	webhookCacheMutex.RLock()
	config, exists := webhookCache[instanceID]
	changes := webhookChanges
	webhookCacheMutex.RUnlock()

	// Check if cache is still valid (not expired)
	if exists && config != nil && time.Now().Before(config.ExpiresAt) {
		return config, nil
	}

	// Cache miss or expired - load from DB
	inst, err := read(instanceID)
	if err != nil {
		return nil, err
	}

	// Create config object with expiry time
	config = &WebhookConfig{
		URL:       inst.WebhookURL.String,
		Secret:    inst.WebhookSecret.String,
		ExpiresAt: time.Now().Add(webhookCacheTTL), // Set expiry
	}

	// Save to cache
	webhookCacheMutex.Lock()
	defer webhookCacheMutex.Unlock()
	if webhookChanges == changes {
		webhookCache[instanceID] = config
		log.Printf("✅ Webhook config cached for instance: %s (expires in %v)", instanceID, webhookCacheTTL)
	}
	return config, nil
}

// Invalidate cache (called when webhook config is updated)
func InvalidateWebhookCache(instanceID string) {
	webhookCacheMutex.Lock()
	delete(webhookCache, instanceID)
	webhookChanges++
	webhookCacheMutex.Unlock()
	log.Printf("🗑️ Webhook cache invalidated for instance: %s", instanceID)
}

// webhookCacheSweepInterval controls how often the expired-entry sweeper runs.
var webhookCacheSweepInterval = 10 * time.Minute

// sweepExpiredWebhookCache walks the cache once and evicts expired entries.
func sweepExpiredWebhookCache() {
	now := time.Now()
	webhookCacheMutex.Lock()
	defer webhookCacheMutex.Unlock()
	for id, cfg := range webhookCache {
		if cfg == nil || now.After(cfg.ExpiresAt) {
			delete(webhookCache, id)
		}
	}
}

// StartWebhookCacheSweeper launches a background goroutine that periodically
// removes expired webhook cache entries. Safe to call once at startup.
func StartWebhookCacheSweeper() {
	go func() {
		ticker := time.NewTicker(webhookCacheSweepInterval)
		defer ticker.Stop()
		for range ticker.C {
			sweepExpiredWebhookCache()
		}
	}()
	log.Printf("🧹 Webhook cache sweeper started (interval: %v)", webhookCacheSweepInterval)
}

// webhookRetryBackoffs is the delay sequence between retry attempts
// (initial attempt + 3 retries = 4 total tries).
var webhookRetryBackoffs = []time.Duration{1 * time.Second, 5 * time.Second, 30 * time.Second}

// webhookHTTPClient is reused across webhook deliveries so that keep-alive
// connections and the SSRF-safe transport are not re-created per call.
var webhookHTTPClient = &http.Client{
	Timeout:       5 * time.Second,
	CheckRedirect: helper.KeepWebhookBody,
	Transport:     helper.NewExternalTransport(),
}

// Refactored function - now uses cache
func SendIncomingMessageWebhook(instanceID string, data map[string]any) {
	// Get webhook config from cache (not DB!)
	config, err := GetWebhookConfig(instanceID)
	if err != nil {
		log.Printf("webhook: message of instance %s not delivered, its webhook config could not be read: %v", instanceID, err)
		return
	}
	if config.URL == "" {
		return
	}

	payload := WebhookPayload{
		Event:     "incoming_message",
		Timestamp: time.Now().UTC(),
		Data:      data,
	}

	body, err := json.Marshal(payload)
	if err != nil {
		log.Printf("webhook: marshal error: %v", err)
		return
	}

	// Without its row the delivery still runs, but the end of the process loses it.
	id, err := incomingDeliveries().Add(instanceID, body)
	if err != nil {
		log.Printf("webhook: message of instance %s could not be stored, a restart would lose it: %v", instanceID, err)
	}

	log.Printf("webhook: delivery started for instance %s", instanceID)
	go deliverWebhook(config, webhooks.Delivery{ID: id, Source: instanceID, Body: body})
}

func incomingDeliveries() webhooks.Store {
	return webhooks.Store{DB: database.AppDB, Kind: webhooks.KindIncoming}
}

// webhookResumeInterval is how often the API looks for deliveries of an ended process.
const webhookResumeInterval = 30 * time.Second

// StartWebhookResume continues the deliveries that an ended process left behind, now
// and for as long as the API runs.
func StartWebhookResume() {
	go func() {
		for {
			resumeWebhooks()
			time.Sleep(webhookResumeInterval)
		}
	}()
}

func resumeWebhooks() {
	deliveries, err := incomingDeliveries().Abandoned()
	if err != nil {
		log.Printf("webhook: interrupted deliveries could not be read: %v", err)
		return
	}
	for _, d := range deliveries {
		resumeWebhook(d)
	}
}

// resumeWebhook continues a delivery with the current settings of its instance. It
// drops a delivery that has no receiver any more.
func resumeWebhook(d webhooks.Delivery) {
	receiver, err := GetWebhookConfig(d.Source)
	switch {
	case err != nil && !errors.Is(err, sql.ErrNoRows):
		log.Printf("webhook: interrupted delivery of instance %s waits, its webhook config could not be read: %v", d.Source, err)
	case err != nil, receiver.URL == "", !config.EnableWebhook:
		forgetDelivery(d.ID)
	default:
		log.Printf("webhook: interrupted delivery continued for instance %s", d.Source)
		go deliverWebhook(receiver, d)
	}
}

// forgetDelivery removes a delivery that has its result.
func forgetDelivery(id int64) {
	if id == 0 {
		return
	}
	if err := incomingDeliveries().Remove(id); err != nil {
		log.Printf("webhook: delivery %d could not be removed, so it is sent again: %v", id, err)
	}
}

// countFailedAttempt stores a failed attempt, so that a new process does not start over.
func countFailedAttempt(id int64) {
	if id == 0 {
		return
	}
	if err := incomingDeliveries().Failed(id); err != nil {
		log.Printf("webhook: attempt of delivery %d could not be stored: %v", id, err)
	}
}

// signWebhookBody returns the HMAC-SHA256 of "timestamp.body" with its
// timestamp. An empty secret disables signing and returns two empty strings.
func signWebhookBody(secret string, body []byte) (string, string) {
	if secret == "" {
		return "", ""
	}

	ts := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts))
	mac.Write([]byte("."))
	mac.Write(body)
	return ts, hex.EncodeToString(mac.Sum(nil))
}

// postWebhookOnce performs one delivery attempt. It reports whether the caller
// should stop retrying.
func postWebhookOnce(url string, body []byte, timestampHeader, signatureHeader, instanceID string, attempt int) bool {
	req, err := http.NewRequest("POST", url, bytes.NewReader(body))
	if err != nil {
		log.Printf("webhook: new request error: %v", helper.HideURL(err))
		return true
	}
	req.Header.Set("Content-Type", "application/json")
	if signatureHeader != "" {
		req.Header.Set("X-Charon-Timestamp", timestampHeader)
		req.Header.Set("X-Charon-Signature", signatureHeader)
	}

	resp, err := webhookHTTPClient.Do(req)
	if err != nil {
		log.Printf("webhook: attempt %d send error: %v", attempt, helper.HideURL(err))
		return false
	}

	status := resp.StatusCode
	_ = resp.Body.Close()
	if status < 300 {
		return true
	}
	// The receiver refuses the message, so a retry would get the same answer.
	if status < 500 {
		log.Printf("webhook: the receiver of instance %s refused the message with status %d, it is not sent again", instanceID, status)
		return true
	}
	log.Printf("webhook: attempt %d returned status %d, will retry", attempt, status)
	return false
}

// deliverWebhook posts the payload, retrying a server-side failure on the
// configured backoff schedule. A continued delivery has only its remaining attempts.
func deliverWebhook(receiver *WebhookConfig, d webhooks.Delivery) {
	defer forgetDelivery(d.ID)
	timestampHeader, signatureHeader := signWebhookBody(receiver.Secret, d.Body)
	attempts := len(webhookRetryBackoffs) + 1
	for i := d.Attempts; i < attempts; i++ {
		if postWebhookOnce(receiver.URL, d.Body, timestampHeader, signatureHeader, d.Source, i+1) {
			return
		}
		if i < len(webhookRetryBackoffs) {
			countFailedAttempt(d.ID)
			time.Sleep(webhookRetryBackoffs[i])
		}
	}
	log.Printf("webhook: giving up after %d attempts for instance %s", attempts, d.Source)
}
