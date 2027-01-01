package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	// The random numbers only vary the send delay and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"net"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"charon/internal/helper"
	"charon/internal/webhooks"
)

// workerWebhookClient is shared across all webhook deliveries from the worker
// so that keep-alive and the SSRF-safe transport aren't rebuilt per request.
var workerWebhookClient = &http.Client{
	Timeout:       10 * time.Second,
	CheckRedirect: helper.KeepWebhookBody,
	Transport: &http.Transport{
		DialContext: helper.SSRFSafeDialContext,
	},
}

type WorkerInstance struct {
	config  WorkerConfig
	client  *CharonClient
	ctx     context.Context
	cancel  context.CancelFunc
	counter int           // Round-robin counter
	done    chan struct{} // closed when Start returns

	waitReason string    // why the last message went back to the queue
	pauseUntil time.Time // no message is claimed before this time
}

func NewWorkerInstance(config WorkerConfig, client *CharonClient) *WorkerInstance {
	// WorkerName is operator-supplied and prefixes every log line this worker
	// writes. Sanitize it once here so no later call site can forge a log entry.
	config.WorkerName = helper.SanitizeLogValue(config.WorkerName)

	ctx, cancel := context.WithCancel(context.Background())
	return &WorkerInstance{
		config: config,
		client: client,
		ctx:    ctx,
		cancel: cancel,
		done:   make(chan struct{}),
	}
}

// logf writes one log line prefixed with this worker's name.
//
// Every value that reaches it is already safe: NewWorkerInstance sanitizes
// WorkerName once, and each caller passes any other operator-supplied or
// remote value through helper.SanitizeLogValue. gosec cannot follow a custom
// sanitizer, so the G706 justification lives here instead of at every call site.
func (w *WorkerInstance) logf(format string, args ...any) {
	// #nosec G706
	log.Printf("[%s] "+format, append([]any{w.config.WorkerName}, args...)...)
}

// Start runs the worker until Stop. Call it once.
func (w *WorkerInstance) Start() {
	defer close(w.done)

	w.logf("Worker started")
	LogWorkerEvent(w.config.ID, w.config.WorkerName, "INFO", "Worker started")

	for {
		select {
		case <-w.ctx.Done():
			w.logf("Worker shutting down...")
			return
		default:
			w.runCycle()

			// Calculate sleep duration
			sleepSeconds := w.config.IntervalSeconds
			if w.config.IntervalMaxSeconds > w.config.IntervalSeconds {
				rangeSec := w.config.IntervalMaxSeconds - w.config.IntervalSeconds + 1
				// Poll interval jitter, not a secret.
				// #nosec G404
				sleepSeconds = w.config.IntervalSeconds + rand.Intn(rangeSec)
			}

			// Interruptible sleep
			select {
			case <-w.ctx.Done():
				w.logf("Worker shutting down during sleep...")
				return
			case <-time.After(time.Duration(sleepSeconds) * time.Second):
				// Just continue to next cycle
			}
		}
	}
}

// Stop tells the worker to claim no more messages and returns at once. A send
// that already runs goes on, and the worker closes done after it stored the
// result.
func (w *WorkerInstance) Stop() {
	LogWorkerEvent(w.config.ID, w.config.WorkerName, "INFO", "Worker stopping")
	w.cancel()
}

// applicationNames turns the Application setting of a worker config into the list
// of application names to claim for. Supports "App1" (single), "App1, App2"
// (multi), and "*" or "" (wildcard, which claims everything).
func applicationNames(setting string) []string {
	if setting == "*" || setting == "" {
		return nil
	}

	var applications []string
	for a := range strings.SplitSeq(setting, ",") {
		if trimmed := strings.TrimSpace(a); trimmed != "" {
			applications = append(applications, trimmed)
		}
	}
	return applications
}

// outcomeTimeout limits the write that stores what happened to a message. The
// write never uses the worker's own context, so a stopped worker still stores it.
const outcomeTimeout = 5 * time.Second

// outcomeRetryPause is the wait between two attempts to store an outcome.
var outcomeRetryPause = 5 * time.Second

// outcomeStopLimit is how long a stopped worker still tries. Together with a send of 5
// minutes it has to fit into the stop_grace_period of the container.
const outcomeStopLimit = 15 * time.Second

// storeOutcome repeats the write of an outcome until the database takes it. Only the
// memory of the worker holds the outcome, and without it the reaper returns the message
// to the queue, so it would be sent a second time. The worker claims nothing meanwhile.
func (w *WorkerInstance) storeOutcome(id int64, write func(context.Context) error) {
	var giveUp time.Time
	for {
		ctx, cancel := context.WithTimeout(context.Background(), outcomeTimeout)
		err := write(ctx)
		cancel()
		if err == nil {
			return
		}
		w.logf("CRITICAL: Failed to store the result of ID %d: %v", id, err)
		if errors.Is(err, errOutboxRowGone) {
			return
		}
		if w.ctx.Err() != nil && giveUp.IsZero() {
			giveUp = time.Now().Add(outcomeStopLimit)
		}
		if !giveUp.IsZero() && time.Now().After(giveUp) {
			w.logf("CRITICAL: The worker stops without the result of ID %d, so the message can be sent again", id)
			return
		}
		time.Sleep(outcomeRetryPause)
	}
}

// markFailed marks a message failed for good and fires the webhook.
func (w *WorkerInstance) markFailed(msg *OutboxMessage, errMsg string) {
	w.storeOutcome(msg.ID, func(ctx context.Context) error { return UpdateOutboxFailed(ctx, msg.ID, errMsg) })
	w.sendWebhook(msg, 2, "failed", "", errMsg)
}

// failOutbox marks a message failed, logs the reason, and records a worker event.
func (w *WorkerInstance) failOutbox(msg *OutboxMessage, level, errMsg string) {
	w.logFailure(level, errMsg)
	w.markFailed(msg, errMsg)
}

// logFailure logs why a message failed and records a worker event.
func (w *WorkerInstance) logFailure(level, details string) {
	w.logf("%s", helper.SanitizeLogValue(details))
	LogWorkerEvent(w.config.ID, w.config.WorkerName, level, details)
}

// unknownOutcome describes a call to the API that ended without a valid answer. The
// owner of the message and the receiver of the webhook read this text, so it names no
// internal address.
func unknownOutcome(err error) string {
	if timeout, ok := errors.AsType[net.Error](err); ok && timeout.Timeout() {
		return "The API did not answer in time. The message may have been sent"
	}
	return "The API gave no valid answer. The message may have been sent"
}

// postpone returns a message to the queue after a temporary problem. The reason
// is reported when it changes, not at every attempt.
func (w *WorkerInstance) postpone(msg *OutboxMessage, reason string) {
	if reason != w.waitReason {
		w.waitReason = reason
		w.logf("Waiting: %s", helper.SanitizeLogValue(reason))
		LogWorkerEvent(w.config.ID, w.config.WorkerName, "WARN", "Messages wait in the queue: "+reason)
	}

	ctx, cancel := context.WithTimeout(context.Background(), outcomeTimeout)
	defer cancel()
	if err := RequeueOutbox(ctx, msg.ID); err != nil {
		w.logf("Failed to requeue ID %d, the reaper will: %v", msg.ID, err)
	}
}

const (
	// maxNumberChecks is how often a message is tried when WhatsApp does not check
	// its number. Without a limit one message could hold back the queue for good.
	maxNumberChecks = 10
	// numberCheckPause is the wait after such an attempt. WhatsApp limits the
	// checks of an account for a while, and more requests would prolong that.
	numberCheckPause = time.Minute
)

// retryNumberCheck returns the message to the queue and pauses the worker, or
// fails the message after its last attempt.
func (w *WorkerInstance) retryNumberCheck(msg *OutboxMessage) {
	ctx, cancel := context.WithTimeout(context.Background(), outcomeTimeout)
	defer cancel()
	again, err := RetryOutbox(ctx, msg.ID, maxNumberChecks)
	if err != nil {
		w.logf("Failed to requeue ID %d, the reaper will: %v", msg.ID, err)
		return
	}
	if !again {
		w.failOutbox(msg, "ERROR", fmt.Sprintf("WhatsApp did not check the number in %d attempts", maxNumberChecks))
		return
	}
	w.logf("WhatsApp did not check the number of ID %d, next attempt in %s", msg.ID, numberCheckPause)
	w.pauseUntil = time.Now().Add(numberCheckPause)
}

// normalizeGroupDestination appends the group suffix when it is missing.
func (w *WorkerInstance) normalizeGroupDestination(destination string) string {
	if strings.Contains(destination, "@") {
		return destination
	}
	normalized := destination + "@g.us"
	w.logf("Normalized Group ID: %s", helper.SanitizeLogValue(normalized))
	return normalized
}

// resolveDestination normalizes the message destination for the worker's
// message type. It marks the message failed and returns false when the
// destination is unusable. A phone number gets a leading "+", because the API
// reads bare digits as a national number of its region first.
func (w *WorkerInstance) resolveDestination(msg *OutboxMessage) (string, bool) {
	if w.config.MessageType == "group" {
		return w.normalizeGroupDestination(msg.Destination), true
	}

	digits, err := helper.NormalizePhone(msg.Destination)
	if err != nil {
		w.logf("Invalid phone number format: %s (%v)", helper.SanitizeLogValue(msg.Destination), err)
		w.markFailed(msg, "Invalid phone number format")
		return "", false
	}
	return "+" + digits, true
}

// ownerInstances returns the instances of the circle that the config owner may
// use. The API lists the instances of every user to the worker's admin key, and
// two users can give their circles the same name.
func (w *WorkerInstance) ownerInstances() ([]InstanceInfo, error) {
	instances, err := w.client.GetInstances(w.ctx, w.config.Circle)
	if err != nil {
		return nil, err
	}
	owned, err := FetchOwnerInstanceIDs(w.ctx, w.config.UserID)
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(instances, func(inst InstanceInfo) bool {
		return !owned[inst.InstanceID]
	}), nil
}

// pickInstance returns the next usable instance by round-robin. Its error is
// always temporary: the API comes back, or an instance connects.
func (w *WorkerInstance) pickInstance() (InstanceInfo, error) {
	instances, err := w.ownerInstances()
	if err != nil {
		return InstanceInfo{}, fmt.Errorf("error fetching instances: %w", err)
	}
	if len(instances) == 0 {
		return InstanceInfo{}, fmt.Errorf("no connected and used instance in circle: %s", w.config.Circle)
	}

	selected := instances[w.counter%len(instances)]
	w.counter++
	return selected, nil
}

// hasFile reports whether the message carries a media URL.
func (m *OutboxMessage) hasFile() bool {
	return m.File.String != ""
}

// dispatch sends one message through the API. The message chooses the media or
// text endpoint, and the worker configuration the group or direct variant. A stop
// of the worker does not end the request: the API would deliver the message, and
// the worker would store it as failed. sendHTTPClient limits the wait.
func (w *WorkerInstance) dispatch(instanceID, destination string, msg *OutboxMessage) (bool, string, error) {
	ctx := context.WithoutCancel(w.ctx)
	isGroup := w.config.MessageType == "group"

	if msg.hasFile() {
		// Media Message (File with Caption from Messages)
		if isGroup {
			return w.client.SendGroupMediaURL(ctx, instanceID, destination, msg.File.String, msg.Messages)
		}
		return w.client.SendMediaURL(ctx, instanceID, destination, msg.File.String, msg.Messages)
	}

	if isGroup {
		return w.client.SendGroupMessage(ctx, instanceID, destination, msg.Messages)
	}
	return w.client.SendMessage(ctx, instanceID, destination, msg.Messages)
}

// recordSuccess persists the delivery, fires the webhook, and paces the next
// send so a burst does not look like spam.
func (w *WorkerInstance) recordSuccess(msg *OutboxMessage, instance InstanceInfo) {
	w.waitReason = ""
	w.logf("Success! Sent ID %d via instance %s (%s)", msg.ID, instance.InstanceID, instance.PhoneNumber)

	w.storeOutcome(msg.ID, func(ctx context.Context) error { return UpdateOutboxSuccess(ctx, msg.ID, instance.PhoneNumber) })

	w.sendWebhook(msg, 1, "success", instance.PhoneNumber, "")

	// Optional: delay after success to prevent mass-ban
	// Send pacing jitter, not a secret.
	// #nosec G404
	time.Sleep(time.Duration(rand.Intn(2)+1) * time.Second)
}

// recordAPIFailure persists an API-reported failure and fires the webhook.
func (w *WorkerInstance) recordAPIFailure(msg *OutboxMessage, apiMsg string) {
	w.logf("Failed sending ID %d: %s", msg.ID, helper.SanitizeLogValue(apiMsg))
	w.markFailed(msg, apiMsg)

	// Log significant failures (like 401 or specific API errors)
	lowered := strings.ToLower(apiMsg)
	if strings.Contains(lowered, "unauthorized") || strings.Contains(lowered, "forbidden") {
		LogWorkerEvent(w.config.ID, w.config.WorkerName, "ERROR", fmt.Sprintf("API Authorization Error: %s", apiMsg))
	}
}

// claimMessage claims the next message for this worker. A worker that may not send
// files leaves a message with a file to another worker of its owner that may. It
// takes the message when there is no such worker, so the owner learns the reason.
func (w *WorkerInstance) claimMessage() (*OutboxMessage, error) {
	filter := claimFilter{
		applications: applicationNames(w.config.Application),
		clientID:     w.config.UserID,
		group:        w.config.MessageType == "group",
	}
	if !w.config.AllowMedia {
		leftFiles, err := FetchFileWorkers(w.ctx, w.config.UserID, w.config.MessageType)
		if err != nil {
			return nil, err
		}
		filter.leftFiles = leftFiles
	}
	return ClaimPendingOutbox(w.ctx, filter)
}

// runCycle claims one pending outbox message and delivers it. Every exit path
// leaves the message sent, failed or pending, never claimed-and-forgotten.
func (w *WorkerInstance) runCycle() {
	if time.Now().Before(w.pauseUntil) {
		return
	}

	msg, err := w.claimMessage()
	if err != nil {
		if err != sql.ErrNoRows {
			w.logf("Error claiming outbox: %v", err)
		}
		return
	}

	w.logf("Processing message ID: %d to %s", msg.ID, helper.SanitizeLogValue(msg.Destination))

	// The text alone must not go out as if the whole message were delivered.
	if msg.hasFile() && !w.config.AllowMedia {
		w.failOutbox(msg, "WARN", "The message has a file, and media is not allowed in this worker config")
		return
	}

	destination, ok := w.resolveDestination(msg)
	if !ok {
		return
	}

	selectedInstance, err := w.pickInstance()
	if err != nil {
		w.postpone(msg, err.Error())
		return
	}

	success, apiMsg, err := w.dispatch(selectedInstance.InstanceID, destination, msg)
	switch {
	case err != nil:
		w.recordError(msg, selectedInstance, err)
	case success:
		w.recordSuccess(msg, selectedInstance)
	default:
		w.recordAPIFailure(msg, apiMsg)
	}
}

// recordError decides whether a message without an answer can be sent again.
func (w *WorkerInstance) recordError(msg *OutboxMessage, instance InstanceInfo, err error) {
	switch {
	case errors.Is(err, errNumberNotChecked):
		w.retryNumberCheck(msg)
	case errors.Is(err, errNotSent):
		w.postpone(msg, err.Error())
	default:
		w.logFailure("ERROR", fmt.Sprintf("Error calling API (Instance %s): %v", instance.InstanceID, err))
		w.markFailed(msg, unknownOutcome(err))
	}
}

// maxLoggedAnswer limits how many bytes of a webhook error answer are read. The
// receiver is not trusted, and only the start of its answer goes to the log.
const maxLoggedAnswer = 4 << 10

func (w *WorkerInstance) sendWebhook(msg *OutboxMessage, status int, statusText string, fromNumber string, errorMsg string) {
	webhookURL := strings.TrimSpace(w.config.WebhookURL.String)
	if webhookURL == "" {
		return
	}

	payload := map[string]any{
		"event":     "outbox.processed",
		"timestamp": time.Now().UTC(),
		"data": map[string]any{
			"id_outbox":   msg.ID,
			"status":      status,
			"status_text": statusText,
			"destination": msg.Destination,
			"from_number": fromNumber,
			"application": msg.Application,
			"table_id":    msg.TableID.String,
			"error_msg":   errorMsg,
		},
	}

	body, err := json.Marshal(payload)
	if err != nil {
		w.logf("Webhook marshal error: %v", err)
		return
	}

	// Without its row the callback is still sent, but the end of the worker loses it.
	store := callbacks()
	id, err := store.Add(strconv.Itoa(w.config.ID), body)
	if err != nil {
		w.logf("Callback of ID %d could not be stored, a restart would lose it: %v", msg.ID, err)
	}
	go w.postCallback(store, id, body)
}

func callbacks() webhooks.Store {
	return webhooks.Store{DB: ConfigDB, Kind: webhooks.KindCallback}
}

// postCallback sends a callback once. Any answer of the receiver and any error is its
// result, so only the end of the worker leaves it for another worker.
func (w *WorkerInstance) postCallback(store webhooks.Store, id int64, body []byte) {
	if id != 0 {
		defer func() {
			if err := store.Remove(id); err != nil {
				w.logf("Callback %d could not be removed, so it is sent again: %v", id, err)
			}
		}()
	}
	webhookURL := strings.TrimSpace(w.config.WebhookURL.String)
	w.logf("Sending webhook to: %s", helper.SanitizeLogValue(webhookURL))

	// The URL is operator-supplied and guarded twice: handler.CreateWorkerConfig
	// and handler.UpdateWorkerConfig run helper.ValidateExternalURL before the row
	// is written, and workerWebhookClient dials through helper.SSRFSafeDialContext,
	// which rejects a private or reserved IP at connect time even after a rebind.
	// #nosec G704
	req, err := http.NewRequest("POST", webhookURL, bytes.NewReader(body))
	if err != nil {
		w.logf("Webhook request error: %v", err)
		return
	}
	req.Header.Set("Content-Type", "application/json")

	// Add timestamped HMAC signature if secret is provided.
	// Receivers must reject timestamps older than their replay window (recommend 5 min).
	secret := w.config.WebhookSecret.String
	if secret != "" {
		timestamp := strconv.FormatInt(time.Now().Unix(), 10)
		mac := hmac.New(sha256.New, []byte(secret))
		mac.Write([]byte(timestamp))
		mac.Write([]byte("."))
		mac.Write(body)
		signature := hex.EncodeToString(mac.Sum(nil))
		req.Header.Set("X-Charon-Timestamp", timestamp)
		req.Header.Set("X-Charon-Signature", signature)
	}

	// #nosec G704
	resp, err := workerWebhookClient.Do(req)
	if err != nil {
		w.logf("Webhook send error: %v", err)
		return
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode >= 300 {
		respBody, err := io.ReadAll(io.LimitReader(resp.Body, maxLoggedAnswer))
		if err != nil {
			w.logf("Webhook answer is not readable: %v", err)
		}
		w.logf("Webhook returned error status %d: %s", resp.StatusCode, helper.SanitizeLogValue(string(respBody)))
	} else {
		w.logf("Webhook sent successfully to %s", helper.SanitizeLogValue(webhookURL))
	}
}
