package middleware

import (
	"crypto/sha256"
	"strings"
	"sync"

	"charon/internal/helper"

	"github.com/labstack/echo/v4"
)

// workerKeys holds the hash of each admin key that the outbox worker used. The rate
// limiter runs before the login check and must not ask the database, or a client could
// send it any number of invalid keys.
var workerKeys sync.Map

// IsOutboxWorker reports a request of the outbox worker. The header alone proves nothing,
// so its key must have passed the login check as the key of an admin before. The first
// request after a start is therefore counted like any other. Only the login check of /api
// notices that a key lost its rights, so a request for another path is always counted.
func IsOutboxWorker(c echo.Context) bool {
	header := c.Request().Header
	if header.Get(helper.OutboxWorkerHeader) == "" || !strings.HasPrefix(c.Request().URL.Path, "/api/") {
		return false
	}
	_, known := workerKeys.Load(sha256.Sum256([]byte(header.Get("X-API-Key"))))
	return known
}

// rememberWorkerKey stores the result of the login check for IsOutboxWorker.
func rememberWorkerKey(c echo.Context, apiKey string, isAdmin bool) {
	hash := sha256.Sum256([]byte(apiKey))
	switch {
	case !isAdmin:
		workerKeys.Delete(hash)
	case c.Request().Header.Get(helper.OutboxWorkerHeader) != "":
		workerKeys.Store(hash, true)
	}
}
