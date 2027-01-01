package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"slices"
	"sync"
	"time"

	"charon/internal/helper"

	"golang.org/x/time/rate"
)

// sharedHTTPClient reads from the API. Both clients use the default transport,
// so they share one pool of connections.
var sharedHTTPClient = &http.Client{
	Timeout: 30 * time.Second,
}

// sendHTTPClient sends messages through the API. The API can need more than a
// minute for one message: it downloads the file, simulates the typing and only
// then sends. A worker that stops waiting earlier reports a delivered message as
// failed. The limit stays below the age at which the reaper returns a message to
// the queue (10 minutes), or the message would be sent twice.
var sendHTTPClient = &http.Client{
	Timeout: 5 * time.Minute,
}

// instancesCacheTTL is how long GetInstances serves the cached instance list
// before it calls the API again.
const instancesCacheTTL = 1 * time.Minute

// instancePageSize is the largest page that GET /api/instances returns.
const instancePageSize = 500

type InstanceInfo struct {
	InstanceID  string `json:"instanceId"`
	PhoneNumber string `json:"phoneNumber"`
}

// instanceEntry is one row of the API's instance list.
type instanceEntry struct {
	InstanceID  string `json:"instanceId"`
	PhoneNumber string `json:"phoneNumber"`
	Used        bool   `json:"used"`
	Circle      string `json:"circle"`
	IsConnected bool   `json:"isConnected"`
}

type CharonClient struct {
	BaseURL string
	APIKey  string

	turns sync.Map // user ID -> *rate.Limiter

	// Caching instances to reduce API load
	mu                sync.RWMutex
	allInstancesCache []instanceEntry
	cacheExpiry       time.Time
}

type APIResponse struct {
	Success bool   `json:"success"`
	Message string `json:"message"`
	Data    struct {
		Instances []instanceEntry `json:"instances"`
	} `json:"data"`
	Error json.RawMessage `json:"error"`
}

func NewCharonClient(baseURL, apiKey string) *CharonClient {
	return &CharonClient{
		BaseURL: baseURL,
		APIKey:  apiKey,
	}
}

func (c *CharonClient) setAuthHeader(req *http.Request) {
	req.Header.Set("X-API-Key", c.APIKey)
	req.Header.Set(helper.OutboxWorkerHeader, "1")
}

// sendsPerSecond limits the sends of one user. All workers of the user share it, so many
// worker configs do not take the API away from the other users.
const sendsPerSecond = 10

// waitTurn waits until the user may send the next message.
func (c *CharonClient) waitTurn(userID int) error {
	limiter, _ := c.turns.LoadOrStore(userID, rate.NewLimiter(sendsPerSecond, 1))
	return limiter.(*rate.Limiter).Wait(context.Background()) // a claimed message is sent also after Stop
}

// do sends req with the given client and returns the response. Every outbound
// call in this file goes through it, so the SSRF justification lives in one place.
//
// The host and scheme come from c.BaseURL, which main reads once from
// OUTBOX_API_BASEURL at startup. Callers only append a path this file builds,
// and every path segment they interpolate is escaped, so no request data can
// redirect the call to another host.
func (c *CharonClient) do(client *http.Client, req *http.Request) (*http.Response, error) {
	c.setAuthHeader(req)
	// #nosec G704
	return client.Do(req)
}

// errNotSent marks a failure after which the message certainly did not leave, so
// sending it again cannot deliver it twice. A timeout is not such a failure.
var errNotSent = errors.New("message not sent")

// errNumberNotChecked marks a message whose number WhatsApp did not check. It was
// not sent, but the check of one number can fail every time, so the attempts have
// a limit.
var errNumberNotChecked = fmt.Errorf("%w: WhatsApp did not check the number", errNotSent)

// disconnectedCodes are the API error codes of an instance without a live
// WhatsApp connection (handler.requireConnectedSession).
var disconnectedCodes = []string{"SESSION_NOT_FOUND", "NOT_CONNECTED", "CONNECTION_LOST", "NOT_LOGGED_IN"}

// transportError marks an error as errNotSent when no connection was made.
func transportError(err error) error {
	if opErr, ok := errors.AsType[*net.OpError](err); ok && opErr.Op == "dial" {
		return fmt.Errorf("%w: %w", errNotSent, err)
	}
	return err
}

// refusedStatus reports a status with which the API or its proxy refuses a
// request before it does any work.
func refusedStatus(status int) bool {
	return status == http.StatusUnauthorized || status == http.StatusTooManyRequests || status == http.StatusServiceUnavailable
}

// errorCode returns error.code of an API answer, or an empty string.
func (r APIResponse) errorCode() string {
	var detail struct {
		Code string `json:"code"`
	}
	// Some answers carry a plain text as error, which has no code.
	if err := json.Unmarshal(r.Error, &detail); err != nil {
		return ""
	}
	return detail.Code
}

// postJSON posts payload to path and returns the decoded success flag and
// message. The error wraps errNotSent when the message can be sent again.
func (c *CharonClient) postJSON(ctx context.Context, path string, payload map[string]string) (bool, string, error) {
	body, err := json.Marshal(payload)
	if err != nil {
		return false, "", err
	}

	// See CharonClient.do for why the target host cannot be influenced here.
	// #nosec G704
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+path, bytes.NewReader(body))
	if err != nil {
		return false, "", err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.do(sendHTTPClient, req)
	if err != nil {
		return false, "", transportError(err)
	}
	defer func() { _ = resp.Body.Close() }()

	if refusedStatus(resp.StatusCode) {
		return false, "", fmt.Errorf("%w: API answered %s", errNotSent, resp.Status)
	}

	raw, err := io.ReadAll(resp.Body)
	if err != nil {
		return false, "", err
	}

	var res APIResponse
	if err := json.Unmarshal(raw, &res); err != nil {
		return false, string(raw), err
	}
	if !res.Success {
		return false, res.Message, c.refusalError(res)
	}
	return true, res.Message, nil
}

// refusalError returns the error for a refusal before the send, or nil when the
// message may not be sent again.
func (c *CharonClient) refusalError(res APIResponse) error {
	code := res.errorCode()
	if code == "VERIFICATION_FAILED" {
		return errNumberNotChecked
	}
	if slices.Contains(disconnectedCodes, code) {
		c.forgetInstances()
		return fmt.Errorf("%w: %s", errNotSent, res.Message)
	}
	return nil
}

// forgetInstances drops the cached list after an instance in it turned out to
// be disconnected.
func (c *CharonClient) forgetInstances() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.allInstancesCache = nil
}

// cachedInstances returns the instances of one circle from the cache. The second
// result is false when the cache is empty or expired.
func (c *CharonClient) cachedInstances(circle string) ([]InstanceInfo, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()

	if c.allInstancesCache == nil || !time.Now().Before(c.cacheExpiry) {
		return nil, false
	}
	return filterInstancesByCircle(c.allInstancesCache, circle), true
}

// filterInstancesByCircle keeps the connected, in-use instances of one circle.
func filterInstancesByCircle(all []instanceEntry, circle string) []InstanceInfo {
	var instances []InstanceInfo
	for _, inst := range all {
		if inst.Used && inst.IsConnected && inst.Circle == circle {
			instances = append(instances, InstanceInfo{
				InstanceID:  inst.InstanceID,
				PhoneNumber: inst.PhoneNumber,
			})
		}
	}
	return instances
}

func (c *CharonClient) GetInstances(ctx context.Context, circle string) ([]InstanceInfo, error) {
	if instances, ok := c.cachedInstances(circle); ok {
		return instances, nil
	}

	var all []instanceEntry
	for page := 1; ; page++ {
		entries, err := c.fetchInstancePage(ctx, page)
		if err != nil {
			return nil, err
		}
		all = append(all, entries...)
		if len(entries) < instancePageSize {
			break
		}
	}

	c.mu.Lock()
	c.allInstancesCache = all
	c.cacheExpiry = time.Now().Add(instancesCacheTTL)
	c.mu.Unlock()

	return filterInstancesByCircle(all, circle), nil
}

// fetchInstancePage reads one page of the API's instance list. Any answer other
// than 200 is an error, because its empty list does not mean "no instances".
func (c *CharonClient) fetchInstancePage(ctx context.Context, page int) ([]instanceEntry, error) {
	target := fmt.Sprintf("%s/api/instances?all=true&limit=%d&page=%d", c.BaseURL, instancePageSize, page)
	// See CharonClient.do for why the target host cannot be influenced here.
	// #nosec G704
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, target, nil)
	if err != nil {
		return nil, err
	}

	resp, err := c.do(sharedHTTPClient, req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("instance list: API answered %s", resp.Status)
	}
	var res APIResponse
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return nil, err
	}
	return res.Data.Instances, nil
}

func (c *CharonClient) SendMessage(ctx context.Context, instanceID, to, message string) (bool, string, error) {
	path := fmt.Sprintf("/api/send/%s", url.PathEscape(instanceID))
	return c.postJSON(ctx, path, map[string]string{
		"to":      to,
		"message": message,
	})
}

func (c *CharonClient) SendGroupMessage(ctx context.Context, instanceID, groupID, message string) (bool, string, error) {
	path := fmt.Sprintf("/api/send-group/%s", url.PathEscape(instanceID))
	return c.postJSON(ctx, path, map[string]string{
		"message":  message,
		"groupJid": groupID,
	})
}

func (c *CharonClient) SendMediaURL(ctx context.Context, instanceID, to, mediaURL, caption string) (bool, string, error) {
	path := fmt.Sprintf("/api/send/%s/media-url", url.PathEscape(instanceID))
	return c.postJSON(ctx, path, map[string]string{
		"to":       to,
		"mediaUrl": mediaURL,
		"caption":  caption,
	})
}

func (c *CharonClient) SendGroupMediaURL(ctx context.Context, instanceID, groupID, mediaURL, caption string) (bool, string, error) {
	path := fmt.Sprintf("/api/send-group/%s/media-url", url.PathEscape(instanceID))
	return c.postJSON(ctx, path, map[string]string{
		"groupJid": groupID,
		"mediaUrl": mediaURL,
		"caption":  caption,
	})
}
