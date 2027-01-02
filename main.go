package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"log"
	"math"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode"

	"charon/config"
	"charon/database"
	"charon/internal/handler"
	warmingHandler "charon/internal/handler/warming"
	"charon/internal/helper"
	"charon/internal/mcpserver"
	customMiddleware "charon/internal/middleware"
	"charon/internal/model"
	"charon/internal/service"
	"charon/internal/worker"

	log2 "github.com/labstack/gommon/log"

	"github.com/joho/godotenv"
	"github.com/labstack/echo/v4"
	"github.com/labstack/echo/v4/middleware"
	"golang.org/x/time/rate"

	"charon/internal/ws"
)

// Populated via -ldflags at build time (see Makefile). Fallbacks read VERSION at startup.
var (
	version   = ""
	commit    = ""
	buildDate = ""
)

func resolveVersion() string {
	if version != "" {
		return version
	}
	if data, err := os.ReadFile("VERSION"); err == nil {
		v := strings.TrimSpace(string(data))
		if v != "" {
			return v
		}
	}
	return "dev"
}

// checkSettings returns an error when a setting that the API cannot run without is
// missing or invalid. It runs before every other step, because a later one changes the
// database or connects the WhatsApp accounts.
func checkSettings() error {
	var missing []string
	for _, name := range []string{"DATABASE_URL", "APP_DATABASE_URL", "CORS_ALLOW_ORIGINS", "BASEURL"} {
		if os.Getenv(name) == "" {
			missing = append(missing, name)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("required settings are not set: %s", strings.Join(missing, ", "))
	}
	_, err := parseCORSOrigins()
	return err
}

// initDatabases opens the three PostgreSQL pools. The outbox URL falls back to the
// app pool when unset.
func initDatabases() {
	database.InitWhatsmeow(os.Getenv("DATABASE_URL"))
	database.InitAppDB(os.Getenv("APP_DATABASE_URL"))
	database.InitOutboxDB(os.Getenv("OUTBOX_DATABASE_URL"))
}

// loadFeatureFlags reads the boolean feature switches and the warming
// auto-reply cooldown into the config package globals.
func loadFeatureFlags() {
	config.EnableWebsocketIncomingMessage = strings.ToLower(os.Getenv("CHARON_ENABLE_WEBSOCKET_INCOMING_MSG")) == "true"
	config.EnableWebhook = strings.ToLower(os.Getenv("CHARON_ENABLE_WEBHOOK")) == "true"
	config.WarmingAutoReplyEnabled = os.Getenv("WARMING_AUTO_REPLY_ENABLED") == "true"
	config.WarmingWorkerEnabled = os.Getenv("WARMING_WORKER_ENABLED") == "true"

	// Cookie security flag — default true, only disable for plain http localhost dev.
	config.CookieSecure = os.Getenv("COOKIE_SECURE") != "false"
	config.PublicURL = publicURL(os.Getenv("BASEURL"), config.CookieSecure)

	config.WarmingAutoReplyCooldown = helper.GetEnvAsPositiveInt("WARMING_AUTO_REPLY_COOLDOWN", 60)
}

// loadMessagingConfig reads the typing simulation and phone number tunables.
// A zero typing delay means "derive the delay from message length".
func loadMessagingConfig() {
	config.TypingDelayMin = helper.GetEnvAsPositiveInt("CHARON_TYPING_DELAY_MIN", 0)
	config.TypingDelayMax = helper.GetEnvAsPositiveInt("CHARON_TYPING_DELAY_MAX", 0)
	config.LoadPhoneConfig()
}

// loadAIConfig reads the AI provider settings and their defaults.
func loadAIConfig() {
	config.AIEnabled = os.Getenv("AI_ENABLED") == "true"

	config.AIDefaultProvider = os.Getenv("AI_DEFAULT_PROVIDER")
	if config.AIDefaultProvider == "" {
		config.AIDefaultProvider = config.ProviderGemini
	}
	if !strings.EqualFold(config.AIDefaultProvider, config.ProviderGemini) {
		// The value comes from the environment of the operator.
		// #nosec G706
		log.Printf("Warning: AI_DEFAULT_PROVIDER=%q is not supported. AI answers come from Google Gemini", config.AIDefaultProvider)
		config.AIDefaultProvider = config.ProviderGemini
	}

	config.GeminiAPIKey = os.Getenv("GEMINI_API_KEY")
	config.GeminiDefaultModel = os.Getenv("GEMINI_DEFAULT_MODEL")
	if config.GeminiDefaultModel == "" {
		config.GeminiDefaultModel = "gemini-flash-latest"
	}

	config.AIConversationHistoryLimit = helper.GetEnvAsPositiveInt("AI_CONVERSATION_HISTORY_LIMIT", 10)
	config.AIDefaultTemperature = helper.GetEnvAsFloatInRange("AI_DEFAULT_TEMPERATURE", 0.7, 0, 2)
	config.AIDefaultMaxTokens = helper.GetEnvAsPositiveInt("AI_DEFAULT_MAX_TOKENS", 150)
}

// applyStoredPhoneRegion overrides the region loaded from the environment with
// the one an admin set from the settings page. PHONE_DEFAULT_REGION stays the
// fallback for a deployment that has never set one. A read failure is not
// fatal: the parser keeps the environment value.
func applyStoredPhoneRegion() {
	stored, found, err := model.GetPhoneConfig()
	if err != nil {
		log.Printf("Warning: Failed to read the stored phone configuration: %v", err)
		return
	}
	if !found {
		return
	}

	if !config.SetPhoneRegion(stored.DefaultRegion) {
		log.Printf("Warning: Stored phone region %q is not a supported region code; keeping %q",
			stored.DefaultRegion, config.PhoneRegion())
		return
	}
	log.Printf("Phone default region set from the database: %q", config.PhoneRegion())
}

// bootstrapRuntime applies the schema, seeds the admin user and returns the
// stored WhatsApp devices, which are not connected yet. Neither the seed nor the
// devices are fatal.
func bootstrapRuntime() []*model.Session {
	log.Println("Ensuring database schema...")
	helper.InitCustomSchema()

	// The stored region wins over the environment, so it must be applied before
	// the backfill normalises anything with it.
	applyStoredPhoneRegion()

	// Runs before the device loader, which writes instances.phone_number.
	helper.RunPhoneBackfill()

	if err := model.SeedAdminUser(); err != nil {
		log.Printf("Warning: Failed to seed admin user: %v", err)
	}

	service.PauseRoomsWithoutAccess()

	log.Println("Loading existing devices...")
	stored, err := service.RegisterStoredDevices()
	if err != nil {
		log.Printf("Warning: Failed to load devices: %v", err)
	}
	return stored
}

// startHub starts the WebSocket hub and wires the per-user broadcast filter.
func startHub() *ws.Hub {
	hub := ws.NewHub()
	go hub.Run()

	service.Realtime = hub

	ws.SetInstanceAccessChecker(mayReceiveEvents)

	return hub
}

// mayReceiveEvents reports whether the user may see the events of the instance. A
// failed query withholds the event, and the log is the only place that shows it.
func mayReceiveEvents(userID int, instanceID string) bool {
	hasAccess, err := model.HasInstanceAccess(userID, instanceID)
	if err != nil {
		log.Printf("ws: event of instance %s not delivered to user %d, the access check failed: %v", instanceID, userID, err)
		return false
	}
	return hasAccess
}

// parseCORSOrigins reads CORS_ALLOW_ORIGINS and validates every entry. The
// rules are strict because the CORS middleware runs with AllowCredentials=true:
// a wildcard or a scheme-less origin aborts startup.
func parseCORSOrigins() ([]string, error) {
	rawOrigins := strings.Split(os.Getenv("CORS_ALLOW_ORIGINS"), ",")
	allowOrigins := make([]string, 0, len(rawOrigins))
	for _, o := range rawOrigins {
		entry := strings.TrimSpace(o)
		if entry == "" {
			continue
		}
		origin, err := canonicalOrigin(entry)
		if err != nil {
			return nil, err
		}
		allowOrigins = append(allowOrigins, origin)
	}

	if len(allowOrigins) == 0 {
		return nil, errors.New("CORS_ALLOW_ORIGINS holds no origin. Write them with commas between them, such as http://localhost:5173")
	}
	return allowOrigins, nil
}

// canonicalOrigin returns the entry in the form that a browser sends, because the origins
// are compared as text: a lower-case host without a default port, a path or a slash. It
// refuses an entry that is unusable with credentialed requests. Echo also reads * and ?
// inside an entry as wildcards.
func canonicalOrigin(entry string) (string, error) {
	if strings.ContainsAny(entry, "*?") {
		return "", fmt.Errorf("CORS_ALLOW_ORIGINS entry %q holds a wildcard. List every origin, because the answers carry the login", entry)
	}
	parsed, err := url.Parse(entry)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Hostname() == "" {
		return "", fmt.Errorf("CORS_ALLOW_ORIGINS entry %q is no origin. Write the scheme and the host, such as https://app.example.com", entry)
	}
	host := strings.ToLower(parsed.Host)
	if strings.ContainsFunc(host, func(r rune) bool { return r > unicode.MaxASCII }) {
		return "", fmt.Errorf("CORS_ALLOW_ORIGINS entry %q has a host with special letters. Write it as a browser sends it, with xn--", entry)
	}
	defaultPort := map[string]string{"http": ":80", "https": ":443"}[parsed.Scheme]
	return parsed.Scheme + "://" + strings.TrimSuffix(strings.TrimSuffix(host, defaultPort), ":"), nil
}

// pingDatabase records the health of one pool and reports whether it is up.
// A nil pool is skipped and counts as healthy. The reason of a failure goes only
// to the log, because it names the host of the database and the probe is public.
func pingDatabase(ctx context.Context, checks map[string]string, name string, db *sql.DB) bool {
	if db == nil {
		return true
	}
	if err := db.PingContext(ctx); err != nil {
		log.Printf("health check: %s is not reachable: %v", name, err)
		checks[name] = "unhealthy"
		return false
	}
	checks[name] = "ok"
	return true
}

// linkPreviewAgents matches the programs that load a shared link to show its
// title and picture. The User-Agent decides, because such a program need not
// name HTML in its Accept header.
var linkPreviewAgents = regexp.MustCompile(`(?i)facebookexternalhit|whatsapp|twitterbot|telegrambot|linkedinbot|slackbot|discordbot`)

func wantsWebUI(req *http.Request) bool {
	return strings.Contains(req.Header.Get(echo.HeaderAccept), echo.MIMETextHTML) ||
		linkPreviewAgents.MatchString(req.UserAgent())
}

// siteRootHandler serves the web UI to a browser and to link previews. Every
// other client gets the health check, because monitors used this address before
// /health existed.
func siteRootHandler(c echo.Context) error {
	c.Response().Header().Add(echo.HeaderVary, echo.HeaderAccept)
	if wantsWebUI(c.Request()) {
		if _, err := os.Stat(spaShellPath); err == nil {
			return serveSPAShell(c)
		}
	}
	return healthCheckHandler(c)
}

// healthCheckHandler serves /health as the readiness and liveness probe. It pings
// every configured pool with a shared 3-second budget and reports the build info.
func healthCheckHandler(c echo.Context) error {
	ctx, cancel := context.WithTimeout(c.Request().Context(), 3*time.Second)
	defer cancel()

	checks := map[string]string{}
	allHealthy := pingDatabase(ctx, checks, "app_db", database.AppDB)

	// Only ping the outbox pool when it is a distinct connection.
	if database.OutboxDB != database.AppDB {
		allHealthy = pingDatabase(ctx, checks, "outbox_db", database.OutboxDB) && allHealthy
	}
	allHealthy = pingDatabase(ctx, checks, "whatsmeow_db", database.WhatsmeowDB) && allHealthy

	status := http.StatusOK
	if !allHealthy {
		status = http.StatusServiceUnavailable
	}
	return c.JSON(status, map[string]any{
		"success":    allHealthy,
		"message":    "WhatsApp API is running",
		"version":    resolveVersion(),
		"commit":     commit,
		"build_date": buildDate,
		"checks":     checks,
	})
}

// httpErrorHandler renders every Echo error in the project's response envelope.
// A handler or a middleware that already answered keeps its own response.
func httpErrorHandler(err error, c echo.Context) {
	if c.Response().Committed {
		return
	}

	status := http.StatusInternalServerError
	message := "Internal Server Error"

	if he, ok := errors.AsType[*echo.HTTPError](err); ok {
		status = he.Code
		message = fmt.Sprintf("%v", he.Message)
	}
	// Custom message for specific errors
	switch status {
	case http.StatusUnauthorized:
		message = "Authentication required. Please login first."
	case http.StatusMethodNotAllowed:
		message = "Method not allowed for this endpoint"
	case http.StatusNotFound:
		message = "Endpoint not found"
	}

	// Such as NOT_FOUND and METHOD_NOT_ALLOWED, the form of the other error codes.
	code := strings.ToUpper(strings.ReplaceAll(http.StatusText(status), " ", "_"))
	requestID := c.Response().Header().Get(echo.HeaderXRequestID)
	if status >= http.StatusInternalServerError {
		log.Printf("Request failed: request_id=%q: %q", requestID, err)
	}
	if err := c.JSON(status, handler.APIResponse{Message: message, Error: &handler.ErrorInfo{Code: code, RequestID: requestID}}); err != nil {
		log.Printf("failed to write error response: %v", err)
	}
}

// accessLogEntry is one line of the access log. LatencyMs is milliseconds with
// microsecond resolution, so sub-millisecond requests do not round to zero.
type accessLogEntry struct {
	Time      string  `json:"time"`
	RequestID string  `json:"request_id"`
	RemoteIP  string  `json:"remote_ip"`
	Method    string  `json:"method"`
	URI       string  `json:"uri"`
	Status    int     `json:"status"`
	LatencyMs float64 `json:"latency_ms"`
	BytesIn   int64   `json:"bytes_in"`
	BytesOut  int64   `json:"bytes_out"`
}

// requestLogValues emits one JSON line per request. The client chooses the method,
// the URI and the request ID, so the encoder must keep them inside their fields.
func requestLogValues(c echo.Context, v middleware.RequestLoggerValues) error {
	if c.Request().URL.Path == handler.SSOCallbackPath {
		v.URI = handler.SSOCallbackPath // the query holds the login code
	}
	line := &bytes.Buffer{}
	encoder := json.NewEncoder(line)
	encoder.SetEscapeHTML(false)
	err := encoder.Encode(accessLogEntry{
		Time:      v.StartTime.Format(time.RFC3339Nano),
		RequestID: v.RequestID,
		RemoteIP:  v.RemoteIP,
		Method:    v.Method,
		URI:       v.URI,
		Status:    v.Status,
		LatencyMs: float64(v.Latency.Microseconds()) / 1000,
		BytesIn:   max(c.Request().ContentLength, 0), // -1 is an unknown length
		BytesOut:  v.ResponseSize,
	})
	if err != nil {
		return err
	}
	log.Print(line.String())
	return nil
}

// logPanic records a recovered panic with the request context that caused it.
func logPanic(c echo.Context, err error, stack []byte) error {
	requestID := c.Response().Header().Get(echo.HeaderXRequestID)
	if requestID == "" {
		requestID = c.Request().Header.Get(echo.HeaderXRequestID)
	}
	userID, _ := c.Get("user_id").(int64)
	log.Printf("PANIC: request_id=%s method=%s uri=%s user_id=%d err=%v\n%s",
		requestID, c.Request().Method, c.Request().RequestURI, userID, err, stack)
	return err
}

// rateLimitDenyHandler returns 429 with Retry-After plus X-RateLimit-* headers. A
// refused client can send its next request when the limiter added one at the given
// rate per second.
func rateLimitDenyHandler(limit int, perSecond rate.Limit) func(echo.Context, string, error) error {
	wait := int(math.Ceil(1 / float64(perSecond)))
	return func(c echo.Context, _ string, _ error) error {
		reset := time.Now().Add(time.Duration(wait) * time.Second).Unix()
		c.Response().Header().Set("Retry-After", strconv.Itoa(wait))
		c.Response().Header().Set("X-RateLimit-Limit", strconv.Itoa(limit))
		c.Response().Header().Set("X-RateLimit-Remaining", "0")
		c.Response().Header().Set("X-RateLimit-Reset", strconv.FormatInt(reset, 10))
		return c.JSON(http.StatusTooManyRequests, map[string]any{
			"success": false,
			"message": "Rate limit exceeded. Please slow down.",
			"error": map[string]any{
				"code":        "RATE_LIMITED",
				"retry_after": wait,
			},
		})
	}
}

// uploadSecurityHeaders hardens the static /uploads tree against MIME sniffing
// and against SVG files executing their embedded scripts as a top-level document.
func uploadSecurityHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if strings.HasPrefix(c.Request().URL.Path, "/uploads/") {
			c.Response().Header().Set("X-Content-Type-Options", "nosniff")
			c.Response().Header().Set("Content-Security-Policy", "default-src 'none'")
			if strings.HasSuffix(strings.ToLower(c.Request().URL.Path), ".svg") {
				c.Response().Header().Set("Content-Disposition", "attachment")
			}
		}
		return next(c)
	}
}

// Cache-Control values, one per response class.
const (
	cacheImmutableAsset = "public, max-age=31536000, immutable"
	cacheStaticFile     = "public, max-age=3600"
	cacheSPAShell       = "public, max-age=300"
	cachePrivateUpload  = "private, no-cache"
	cacheNoStore        = "no-store"
)

// spaShellPath is the entry page of the built web UI.
const spaShellPath = "./web/dist/index.html"

// assetsPath is the address of the scripts, styles and fonts of the web UI.
const assetsPath = "/assets"

// rootFiles are the files that browsers, chat apps and crawlers load from the
// site address. Each one is a file of web/public.
var rootFiles = []string{"/favicon.svg", "/favicon.ico", "/apple-touch-icon.png", "/og-image.png", "/robots.txt"}

// Paths that must never be stored: the health probe, the site address, whose
// answer depends on the client, the WebSocket upgrade and the two
// authentication endpoints.
var noStorePaths = map[string]bool{
	"/":       true,
	"/health": true,
	"/ws":     true,
	"/login":  true,
	"/logout": true,
}

// cacheControlForPath classifies a request path into a Cache-Control value.
// Vite emits content-hashed names under /assets, so those are immutable. Every
// unmatched path falls through to the SPA catch-all, which serves index.html.
func cacheControlForPath(path string) string {
	switch {
	case strings.HasPrefix(path, assetsPath+"/"):
		return cacheImmutableAsset
	case slices.Contains(rootFiles, path):
		return cacheStaticFile
	case strings.HasPrefix(path, "/uploads/"):
		return cachePrivateUpload
	case noStorePaths[path] || slices.ContainsFunc([]string{"/api/", "/auth/", "/mcp/"}, func(prefix string) bool { return strings.HasPrefix(path, prefix) }):
		return cacheNoStore
	}
	return cacheSPAShell
}

// cacheHeaders sets Cache-Control on every response. Only GET and HEAD are
// cacheable; anything else is no-store. So is every error answer, because a
// stored 404 or 429 would outlive its cause. middleware.Gzip() already adds
// Vary: Accept-Encoding, so this does not repeat it.
func cacheHeaders(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		// The status is known only when the answer is written.
		c.Response().Before(func() {
			if c.Response().Status >= http.StatusBadRequest {
				c.Response().Header().Set("Cache-Control", cacheNoStore)
			}
		})
		req := c.Request()
		if req.Method != http.MethodGet && req.Method != http.MethodHead {
			c.Response().Header().Set("Cache-Control", cacheNoStore)
			return next(c)
		}
		c.Response().Header().Set("Cache-Control", cacheControlForPath(req.URL.Path))
		return next(c)
	}
}

// noIndex keeps the web UI, a private admin panel, out of search results. Do not
// block a path in robots.txt instead: a crawler that may not load a page never
// sees this rule and can still list the address.
func noIndex(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		c.Response().Header().Set("X-Robots-Tag", "noindex")
		return next(c)
	}
}

// weakFileETag builds a validator from the file mtime and size. It is weak on
// two counts: mtime plus size is not a bytewise identity proof, and
// middleware.Gzip() re-encodes the body after the handler has run.
func weakFileETag(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return fmt.Sprintf(`W/"%x-%x"`, info.ModTime().UnixNano(), info.Size())
}

// serveCachedFile serves a file with a weak ETag. c.File delegates to
// http.ServeContent, which answers If-None-Match (comma lists, "*" and weak
// validators) and If-Modified-Since with 304 on its own.
func serveCachedFile(c echo.Context, path string) error {
	if etag := weakFileETag(path); etag != "" {
		c.Response().Header().Set("ETag", etag)
	}
	return c.File(path)
}

// serveSPAShell serves the entry page of the web UI. Link previews need the
// complete address of the picture, which only the running server knows. The
// ETag comes from the content, so a new address also makes a new page. No page
// address has a file extension, so a path with one names a missing file. An MCP client
// looks below /.well-known for a login with OAuth, which Charon does not offer.
func serveSPAShell(c echo.Context) error {
	if address := c.Request().URL.Path; path.Ext(address) != "" || strings.HasPrefix(address, "/.well-known/") {
		return echo.ErrNotFound
	}
	page, err := os.ReadFile(spaShellPath)
	if err != nil {
		return echo.ErrNotFound
	}
	page = bytes.Replace(page, []byte(`content="/og-image.png"`),
		[]byte(`content="`+html.EscapeString(config.PublicURL)+`/og-image.png"`), 1)
	c.Response().Header().Set("ETag", fmt.Sprintf(`W/"%x"`, sha256.Sum256(page)))
	http.ServeContent(c.Response(), c.Request(), "index.html", time.Time{}, bytes.NewReader(page))
	return nil
}

// publicURL builds the address of the web UI from BASEURL, which has no scheme.
func publicURL(host string, secure bool) string {
	switch {
	case host == "":
		return ""
	case secure:
		return "https://" + host
	}
	return "http://" + host
}

// staticGetHead serves a directory tree on both GET and HEAD. e.Static
// registers GET only, so a HEAD on a static path would answer 405 and defeat
// cache revalidation by HEAD. The slash before the wildcard is required: without
// it "/uploadsx.svg" serves x.svg but misses every rule for "/uploads/".
//
// Echo decodes the file name, but the router passes the encoded name only when the
// request has a RawPath. A second decoding would fail for "100%.png" and answer 500.
func staticGetHead(e *echo.Echo, pathPrefix, fsRoot string) {
	files := echo.MustSubFS(e.Filesystem, fsRoot)
	encoded, decoded := echo.StaticDirectoryHandler(files, false), echo.StaticDirectoryHandler(files, true)
	h := func(c echo.Context) error {
		if c.Request().URL.RawPath == "" {
			return decoded(c)
		}
		return encoded(c)
	}
	e.GET(pathPrefix+"/*", h)
	e.HEAD(pathPrefix+"/*", h)
}

// registerUploads serves the uploaded files with security headers against MIME sniffing.
func registerUploads(e *echo.Echo) {
	e.Use(uploadSecurityHeaders)
	staticGetHead(e, "/uploads", helper.UploadDir)
}

// setupCORS validates the allowed origins and installs the CORS middleware.
// AllowCredentials is on, so the origin list must be explicit.
func setupCORS(e *echo.Echo) {
	allowOrigins, err := parseCORSOrigins()
	if err != nil {
		// The value comes from the environment of the operator.
		// #nosec G706
		log.Fatal(err)
	}
	// The values come from the environment of the operator.
	// #nosec G706
	log.Printf("Allowed browser origins: %s", strings.Join(allowOrigins, ", "))
	config.CorsAllowOrigins = allowOrigins
	e.Use(middleware.CORSWithConfig(middleware.CORSConfig{
		AllowOrigins: allowOrigins,
		AllowMethods: []string{
			echo.GET,
			echo.POST,
			echo.PUT,
			echo.PATCH,
			echo.DELETE,
			echo.OPTIONS,
		},
		AllowHeaders: []string{
			echo.HeaderOrigin,
			echo.HeaderContentType,
			echo.HeaderAccept,
			echo.HeaderXRequestedWith,
			echo.HeaderAuthorization,
			"X-API-Key",
		},
		AllowCredentials: true,
	}))
	e.OPTIONS("/*", func(c echo.Context) error {
		return c.NoContent(http.StatusOK)
	})
}

// rateLimitClient names the client that a rate limit counts.
func rateLimitClient(c echo.Context) (string, error) {
	return helper.ClientNetwork(c.RealIP()), nil
}

// skipsRateLimit names the requests that the global limit does not count. The outbox
// worker sends the messages of all users from one address and limits each user itself. A
// page of the web UI loads up to 24 files at once and stops working when one is refused.
func skipsRateLimit(c echo.Context) bool {
	return c.Path() == assetsPath+"/*" || customMiddleware.IsOutboxWorker(c)
}

// setupRateLimiter installs the global rate limiter.
func setupRateLimiter(e *echo.Echo) {
	rateLimit := rate.Limit(helper.GetEnvAsPositiveInt("RATE_LIMIT_PER_SECOND", 10))
	// One page of the web UI needs up to 11 requests at once, its files not counted.
	rateBurst := helper.GetEnvAsPositiveInt("RATE_LIMIT_BURST", 20)
	rateWindow := helper.GetEnvAsInt("RATE_LIMIT_WINDOW_MINUTES", 3)

	e.Use(middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Skipper: skipsRateLimit,
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(
			middleware.RateLimiterMemoryStoreConfig{
				Rate:      rateLimit,
				Burst:     rateBurst,
				ExpiresIn: time.Duration(rateWindow) * time.Minute,
			},
		),
		IdentifierExtractor: rateLimitClient,
		DenyHandler:         rateLimitDenyHandler(rateBurst, rateLimit),
	}))
}

// newAuthLimiter returns a stricter limiter for one authentication endpoint: 5
// requests per minute per IP.
func newAuthLimiter() echo.MiddlewareFunc {
	const perSecond = rate.Limit(5.0 / 60.0)
	return middleware.RateLimiterWithConfig(middleware.RateLimiterConfig{
		Store: middleware.NewRateLimiterMemoryStoreWithConfig(
			middleware.RateLimiterMemoryStoreConfig{
				Rate:      perSecond,
				Burst:     5,
				ExpiresIn: 5 * time.Minute,
			},
		),
		IdentifierExtractor: rateLimitClient,
		DenyHandler:         rateLimitDenyHandler(5, perSecond),
	})
}

// registerAuthRoutes adds the public routes. Each has a limiter of its own, so
// failed logins from an address do not stop a logout there.
func registerAuthRoutes(e *echo.Echo) {
	e.POST("/login", handler.LoginUser, newAuthLimiter())
	e.POST("/logout", handler.LogoutUser, newAuthLimiter())

	// The login page loads the first one, so only the global limit counts it.
	e.GET("/auth/sso", handler.GetSSOStatus)
	e.GET("/auth/sso/login", handler.StartSSOLogin, newAuthLimiter())
	e.GET(handler.SSOCallbackPath, handler.FinishSSOLogin, newAuthLimiter())
	// All notices come from the one address of the provider, so only the global limit counts them.
	e.POST(handler.SSOBackchannelPath, handler.SSOBackchannelLogout)
}

// largeBodies lists the routes whose request body can be larger than 1 MB: the
// uploads of a file, and a batch of up to 1000 messages.
var largeBodies = map[string]string{
	"/api/me/avatar":                               uploadBody,
	"/api/system/identity":                         uploadBody,
	"/api/send/:instanceId/media":                  uploadBody,
	"/api/by-number/:phoneNumber/media-file":       uploadBody,
	"/api/send-group/:instanceId/media":            uploadBody,
	"/api/send-group/by-number/:phoneNumber/media": uploadBody,
	"/api/outbox/enqueue-batch":                    "10M",
}

// uploadBody stands for the limit that follows from the MAX_FILE_SIZE_*_MB settings.
const uploadBody = "upload"

// limitBody refuses a request body above the limit of the route. A JSON body is
// kept in memory as a whole before a handler can check it, and POST /login needs
// no session.
func limitBody(next echo.HandlerFunc) echo.HandlerFunc {
	small := middleware.BodyLimit("1M")(next)
	large := map[string]echo.HandlerFunc{}
	for path, limit := range largeBodies {
		if limit == uploadBody {
			limit = strconv.FormatInt(handler.LargestUploadBody(), 10)
		}
		large[path] = middleware.BodyLimit(limit)(next)
	}
	return func(c echo.Context) error {
		if handle, ok := large[c.Path()]; ok {
			return handle(c)
		}
		return small(c)
	}
}

// decodePathParams decodes the path parameters. Echo does not when a client encodes
// a character that Go leaves as it is, such as the @ of a WhatsApp address as %40.
// The static file handlers decode their * themselves.
func decodePathParams(next echo.HandlerFunc) echo.HandlerFunc {
	return func(c echo.Context) error {
		if c.Request().URL.RawPath == "" {
			return next(c) // Go decoded the whole path
		}
		values := slices.Clone(c.ParamValues())
		for i, name := range c.ParamNames() {
			if name == "*" || i >= len(values) {
				continue
			}
			value, err := url.PathUnescape(values[i])
			if err != nil {
				return echo.NewHTTPError(http.StatusBadRequest, "Invalid path")
			}
			values[i] = value
		}
		c.SetParamValues(values...)
		return next(c)
	}
}

// setupMiddleware installs the global middleware chain in order.
func setupMiddleware(e *echo.Echo) {
	e.Use(middleware.RequestID())
	e.Use(middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:     true, // answers an error first, so the entry has its real status
		LogRequestID:    true,
		LogRemoteIP:     true,
		LogMethod:       true,
		LogURI:          true,
		LogStatus:       true,
		LogLatency:      true,
		LogResponseSize: true,
		LogValuesFunc:   requestLogValues,
	}))
	e.Use(middleware.RecoverWithConfig(middleware.RecoverConfig{
		StackSize:         4 << 10,
		DisableStackAll:   false,
		DisablePrintStack: false,
		LogLevel:          log2.ERROR,
		LogErrorFunc:      logPanic,
	}))
	e.Use(limitBody)
	e.Use(decodePathParams)
	e.Use(middleware.Gzip())
	e.Use(cacheHeaders)
	e.Use(noIndex)
	e.Use(middleware.SecureWithConfig(middleware.SecureConfig{
		XFrameOptions:         "DENY",
		ContentSecurityPolicy: "frame-ancestors 'none'",
		ContentTypeNosniff:    "nosniff",
		HSTSMaxAge:            31536000,
		ReferrerPolicy:        "same-origin",
	}))

	setupCORS(e)
	setupRateLimiter(e)
}

func main() {

	// Load .env (ignore error if file doesn't exist, e.g. in production)
	_ = godotenv.Load()

	if err := checkSettings(); err != nil {
		// The values come from the environment of the operator.
		// #nosec G706
		log.Fatal(err)
	}

	initDatabases()
	loadFeatureFlags()
	loadMessagingConfig()
	loadAIConfig()

	log.Printf("feature flags -> websocket_incoming_msg: %v, webhook: %v, warming_auto_reply: %v, ai_enabled: %v",
		config.EnableWebsocketIncomingMessage, config.EnableWebhook, config.WarmingAutoReplyEnabled, config.AIEnabled)

	// Initialize upload configuration from env vars
	helper.InitUploadConfig()

	// Initialize session-based authentication
	service.InitSessionConfig()

	handler.CheckLimits()

	// Start periodic sweep of expired webhook cache entries
	service.StartWebhookCacheSweeper()

	stored := bootstrapRuntime()

	// Both run after the bootstrap, which creates their tables.
	service.StartSessionCleanup()
	service.StartWebhookResume()

	hub := startHub()

	// Setup Echo
	e := echo.New()

	// Configure IP extraction for rate limiting
	if os.Getenv("BEHIND_PROXY") == "true" {
		e.IPExtractor = echo.ExtractIPFromRealIPHeader()
	} else {
		e.IPExtractor = echo.ExtractIPDirect()
	}

	setupMiddleware(e)

	// =====================================================
	// PUBLIC ROUTES (No authentication required)
	// =====================================================

	// New user authentication endpoints
	registerAuthRoutes(e)

	registerUploads(e)

	// WebSocket and health check
	e.GET("/ws", handler.WebSocketHandler(hub)) // WebSocket listener (Gorilla)
	registerHealthRoutes(e)

	// Route group accepting session cookie (UI) or X-API-Key (outbox worker, external integrations)
	api := e.Group("/api", customMiddleware.SessionOrAPIKeyMiddleware())

	e.HTTPErrorHandler = httpErrorHandler

	registerAPIRoutes(e, api, hub)
	if err := registerMCPRoutes(e); err != nil {
		log.Fatal(err)
	}
	runServer(e, hub, stored)
}

// registerAPIRoutes wires every authenticated route group onto the /api group,
// plus the API-key-only outbox write group on the root Echo instance.
func registerAPIRoutes(e *echo.Echo, api *echo.Group, hub *ws.Hub) {
	// =====================================================
	// USER PROFILE ROUTES (session required)
	// =====================================================
	api.GET("/me", handler.GetCurrentUser)
	api.PUT("/me", handler.UpdateCurrentUser)
	api.PUT("/me/password", handler.ChangePassword)

	// File upload
	api.POST("/me/avatar", handler.UploadAvatar)

	// =====================================================
	// SYSTEM IDENTITY ROUTES (Admin Only)
	// =====================================================
	api.GET("/system/identity", handler.GetSystemIdentityHandler)                                 // Publicly accessible via API token
	api.POST("/system/identity", handler.UpdateSystemIdentityFull, customMiddleware.RequireAdmin) // Unified: Text + Logos (Admin Only)
	// Only a session may change these, or a leaked key could send every login to another provider.
	api.GET("/system/sso", handler.GetSSOConfigHandler, customMiddleware.RequireAdmin)
	api.POST("/system/sso", handler.UpdateSSOConfigHandler, customMiddleware.RequireAdmin, customMiddleware.RequireSession)
	// A key that an AI application uses must not switch its own server on again.
	api.GET("/system/mcp", handler.GetMCPConfigHandler)
	api.POST("/system/mcp", handler.UpdateMCPConfigHandler, customMiddleware.RequireAdmin, customMiddleware.RequireSession)
	api.GET("/system/phone-config", handler.GetPhoneConfigHandler)                                    // The region the parser uses
	api.POST("/system/phone-config", handler.UpdatePhoneConfigHandler, customMiddleware.RequireAdmin) // Deployment-wide, admin only

	// =====================================================
	// ADMIN ROUTES (Admin Only)
	// =====================================================
	admin := api.Group("/admin", customMiddleware.RequireAdmin)
	admin.POST("/users", handler.AdminCreateUser)
	admin.GET("/users", handler.ListUsers)
	admin.GET("/users/:id", handler.GetUser)
	admin.PATCH("/users/:id", handler.UpdateUser)
	admin.DELETE("/users/:id", handler.DeleteUser)
	admin.GET("/users/:id/instances", handler.GetUserInstances)
	admin.POST("/users/:id/instances", handler.AssignInstance)
	admin.DELETE("/users/:id/instances/:instanceId", handler.RevokeInstance)
	admin.GET("/stats", handler.GetStats)

	// =====================================================
	// FILE MANAGER ROUTES (admin only — listing exposes all tenant directories)
	// =====================================================
	api.GET("/files", handler.ListFiles, customMiddleware.RequireAdmin)
	api.DELETE("/files", handler.DeleteFile, customMiddleware.RequireAdmin)

	// =====================================================
	// WHATSAPP INSTANCE ROUTES (session required)
	// =====================================================

	// Routes
	api.POST("/login", handler.Login)
	api.GET("/qr/:instanceId", handler.GetQR, customMiddleware.RequireInstanceAccess())
	api.GET("/status/:instanceId", handler.GetStatus, customMiddleware.RequireInstanceAccess())
	api.POST("/logout/:instanceId", handler.Logout, customMiddleware.RequireInstanceAccess())
	api.DELETE("/instances/:instanceId", handler.DeleteInstance, customMiddleware.RequireInstanceAccess())
	api.DELETE("/qr-cancel/:instanceId", handler.CancelQR, customMiddleware.RequireInstanceAccess())

	// Get all instances (requires authentication, filtered by user role)
	api.GET("/instances", handler.GetAllInstances) // session already applied to 'api' group
	// Update instance fields (used, description, circle)
	api.PATCH("/instances/:instanceId", handler.UpdateInstanceFields, customMiddleware.RequireInstanceAccess())

	// Message routes by instance id
	api.POST("/send/:instanceId", handler.SendMessage, customMiddleware.RequireInstanceAccess())
	api.POST("/check/:instanceId", handler.CheckNumber, customMiddleware.RequireInstanceAccess())

	// Contact routes
	api.GET("/contacts/:instanceId", handler.GetContactList, customMiddleware.RequireInstanceAccess())
	api.GET("/contacts/:instanceId/export", handler.ExportContacts, customMiddleware.RequireInstanceAccess())
	api.GET("/contacts/:instanceId/:jid", handler.GetContactDetail, customMiddleware.RequireInstanceAccess())
	api.GET("/contacts/:instanceId/:jid/mutual-groups", handler.GetMutualGroups, customMiddleware.RequireInstanceAccess())

	// Media routes by instance id
	api.POST("/send/:instanceId/media", handler.SendMediaFile, customMiddleware.RequireInstanceAccess())
	api.POST("/send/:instanceId/media-url", handler.SendMediaURL, customMiddleware.RequireInstanceAccess())

	// Message by phone number (requires phone number access)
	api.POST("/by-number/:phoneNumber", handler.SendMessageByNumber, customMiddleware.RequirePhoneNumberAccess())
	api.POST("/by-number/:phoneNumber/media-url", handler.SendMediaURLByNumber, customMiddleware.RequirePhoneNumberAccess())
	api.POST("/by-number/:phoneNumber/media-file", handler.SendMediaFileByNumber, customMiddleware.RequirePhoneNumberAccess())

	// Group routes
	api.GET("/groups/:instanceId", handler.GetGroups, customMiddleware.RequireInstanceAccess())
	api.POST("/send-group/:instanceId", handler.SendGroupMessage, customMiddleware.RequireInstanceAccess())
	api.POST("/send-group/:instanceId/media", handler.SendGroupMedia, customMiddleware.RequireInstanceAccess())
	api.POST("/send-group/:instanceId/media-url", handler.SendGroupMediaURL, customMiddleware.RequireInstanceAccess())

	// Group by phone number (requires phone number access)
	api.GET("/groups/by-number/:phoneNumber", handler.GetGroupsByNumber, customMiddleware.RequirePhoneNumberAccess())
	api.POST("/send-group/by-number/:phoneNumber", handler.SendGroupMessageByNumber, customMiddleware.RequirePhoneNumberAccess())
	api.POST("/send-group/by-number/:phoneNumber/media", handler.SendGroupMediaByNumber, customMiddleware.RequirePhoneNumberAccess())
	api.POST("/send-group/by-number/:phoneNumber/media-url", handler.SendGroupMediaURLByNumber, customMiddleware.RequirePhoneNumberAccess())

	// Get account info
	api.GET("/info-device/:instanceId", handler.GetDeviceInfo, customMiddleware.RequireInstanceAccess())

	//----------------------------
	// WEBSOCKET AND WEBHOOK
	//----------------------------
	// Listen for incoming messages via WebSocket
	api.GET("/listen/:instanceId", handler.ListenMessages(hub), customMiddleware.RequireInstanceAccess())
	// Webhook
	api.POST("/instances/:instanceId/webhook-setconfig", handler.SetWebhookConfig, customMiddleware.RequireInstanceAccess())

	//----------------------------
	// WORKER BLAST OUTBOX
	//----------------------------
	blastOutbox := api.Group("/blast-outbox")
	blastOutbox.GET("/configs", handler.GetWorkerConfigs)
	blastOutbox.POST("/configs", handler.CreateWorkerConfig, customMiddleware.RequireRole("admin", "user"))
	blastOutbox.GET("/configs/:id", handler.GetWorkerConfig)
	blastOutbox.PUT("/configs/:id", handler.UpdateWorkerConfig, customMiddleware.RequireRole("admin", "user"))
	blastOutbox.DELETE("/configs/:id", handler.DeleteWorkerConfig, customMiddleware.RequireRole("admin", "user"))
	blastOutbox.POST("/configs/:id/toggle", handler.ToggleWorkerConfig, customMiddleware.RequireRole("admin", "user"))

	// Helper endpoints for frontend
	blastOutbox.GET("/available-circles", handler.GetAvailableCircles)
	blastOutbox.GET("/available-applications", handler.GetAvailableApplications)

	//----------------------------
	// API KEY MANAGEMENT (writes need a session)
	//----------------------------
	apiKeys := api.Group("/api-keys")
	apiKeys.POST("", handler.CreateAPIKey, customMiddleware.RequireSession, customMiddleware.RequireRole("admin", "user"))
	apiKeys.GET("", handler.ListAPIKeys)
	// A viewer can own keys from an earlier role, so the deletion needs no role.
	apiKeys.DELETE("/:id", handler.DeleteAPIKey, customMiddleware.RequireSession)

	//----------------------------
	// OUTBOX API
	// Writes are API-key only (worker clients). Reads accept either a session
	// cookie (admin UI) or an API key via the shared SessionOrAPIKey middleware
	// on the `api` group.
	//----------------------------
	outboxWrite := e.Group("/api/outbox", customMiddleware.APIKeyAuthMiddleware(), customMiddleware.RequireRole("admin", "user"))
	outboxWrite.POST("/enqueue", handler.EnqueueOutbox)
	outboxWrite.POST("/enqueue-batch", handler.EnqueueOutboxBatch)

	api.GET("/outbox/messages", handler.ListOutboxMessages)
	api.GET("/outbox/status/:id", handler.GetOutboxStatus)

	//----------------------------
	// WARMING SYSTEM
	//----------------------------
	warming := api.Group("/warming")
	warmingWrite := customMiddleware.RequireRole("admin", "user")
	warming.POST("/scripts", warmingHandler.CreateWarmingScript, warmingWrite)
	warming.GET("/scripts", warmingHandler.GetAllWarmingScripts)
	warming.GET("/scripts/:id", warmingHandler.GetWarmingScriptByID)
	warming.PUT("/scripts/:id", warmingHandler.UpdateWarmingScript, warmingWrite)
	warming.DELETE("/scripts/:id", warmingHandler.DeleteWarmingScript, warmingWrite)

	// Script Lines (Dialog/Script)
	// IMPORTANT: Specific routes must come BEFORE parameterized routes to avoid conflicts
	warming.POST("/scripts/:scriptId/lines/generate", warmingHandler.GenerateWarmingScriptLines, warmingWrite)
	warming.PUT("/scripts/:scriptId/lines/reorder", warmingHandler.ReorderWarmingScriptLines, warmingWrite)
	warming.POST("/scripts/:scriptId/lines", warmingHandler.CreateWarmingScriptLine, warmingWrite)
	warming.GET("/scripts/:scriptId/lines", warmingHandler.GetAllWarmingScriptLines)
	warming.GET("/scripts/:scriptId/lines/:id", warmingHandler.GetWarmingScriptLineByID)
	warming.PUT("/scripts/:scriptId/lines/:id", warmingHandler.UpdateWarmingScriptLine, warmingWrite)
	warming.DELETE("/scripts/:scriptId/lines/:id", warmingHandler.DeleteWarmingScriptLine, warmingWrite)

	// Templates (Manage Conversation Templates)
	warming.POST("/templates", warmingHandler.CreateWarmingTemplate, warmingWrite)
	warming.GET("/templates", warmingHandler.GetAllWarmingTemplates)
	warming.GET("/templates/:id", warmingHandler.GetWarmingTemplateByID)
	warming.PUT("/templates/:id", warmingHandler.UpdateWarmingTemplate, warmingWrite)
	warming.DELETE("/templates/:id", warmingHandler.DeleteWarmingTemplate, warmingWrite)

	// Rooms (Execution Management)
	warming.POST("/rooms", warmingHandler.CreateWarmingRoom, warmingWrite)
	warming.GET("/rooms", warmingHandler.GetAllWarmingRooms)
	warming.GET("/rooms/:id", warmingHandler.GetWarmingRoomByID)
	warming.PUT("/rooms/:id", warmingHandler.UpdateWarmingRoom, warmingWrite)
	warming.DELETE("/rooms/:id", warmingHandler.DeleteWarmingRoom, warmingWrite)
	warming.PATCH("/rooms/:id/status", warmingHandler.UpdateRoomStatus, warmingWrite)
	warming.POST("/rooms/:id/restart", warmingHandler.RestartWarmingRoom, warmingWrite)

	// Logs (Execution History - Read Only)
	warming.GET("/logs", warmingHandler.GetAllWarmingLogs)
	warming.GET("/logs/:id", warmingHandler.GetWarmingLogByID)
}

// registerMCPRoutes serves the two MCP servers, whose tools call the routes of e. They take
// only an API key, never the session cookie, so a web page cannot use them. The library
// answers GET and DELETE with 405, which tells a client that there is no session.
func registerMCPRoutes(e *echo.Echo) error {
	user, err := mcpserver.NewUserHandler(e, resolveVersion())
	if err != nil {
		return fmt.Errorf("user MCP server: %w", err)
	}
	admin, err := mcpserver.NewAdminHandler(e, resolveVersion())
	if err != nil {
		return fmt.Errorf("admin MCP server: %w", err)
	}

	methods := []string{http.MethodGet, http.MethodPost, http.MethodDelete}
	e.Match(methods, mcpserver.UserPath, user, customMiddleware.AcceptBearerKey, customMiddleware.APIKeyAuthMiddleware(),
		handler.RequireMCPServer(func(cfg *model.MCPConfig) bool { return cfg.UserEnabled }))
	e.Match(methods, mcpserver.AdminPath, admin, customMiddleware.AcceptBearerKey, customMiddleware.APIKeyAuthMiddleware(),
		customMiddleware.RequireAdmin, handler.RequireMCPServer(func(cfg *model.MCPConfig) bool { return cfg.AdminEnabled }))
	return nil
}

// registerHealthRoutes serves the health check and the site address.
func registerHealthRoutes(e *echo.Echo) {
	e.GET("/health", healthCheckHandler)
	e.HEAD("/health", healthCheckHandler)
	e.GET("/", siteRootHandler)
	e.HEAD("/", siteRootHandler)
}

// registerSPARoutes serves the built frontend. The catch-all must be registered
// last so it never shadows an API route.
func registerSPARoutes(e *echo.Echo) {
	staticGetHead(e, assetsPath, "./web/dist/assets")

	for _, path := range rootFiles {
		file := func(c echo.Context) error {
			return serveCachedFile(c, "./web/dist"+path)
		}
		e.GET(path, file)
		e.HEAD(path, file)
	}

	e.GET("/*", serveSPAShell)
	e.HEAD("/*", serveSPAShell)
}

// runBackgroundWork connects the stored WhatsApp devices and then runs the
// warming worker until ctx ends. The worker comes last, because it pauses a room
// whose account is not connected.
func runBackgroundWork(ctx context.Context, hub *ws.Hub, stored []*model.Session) {
	service.ConnectStoredDevices(ctx, stored)
	if !config.WarmingWorkerEnabled {
		log.Println("⏸️  Warming Worker disabled (set WARMING_WORKER_ENABLED=true to enable)")
		return
	}
	log.Println("🚀 Starting Warming Worker...")
	worker.StartWarmingWorker(ctx, hub)
}

// runServer starts the HTTP server and the background work, then blocks until a
// termination signal arrives and shuts both down gracefully. The server does not
// wait for the WhatsApp devices, which need several seconds each.
func runServer(e *echo.Echo, hub *ws.Hub, stored []*model.Session) {
	port := os.Getenv("PORT")
	if port == "" {
		port = "2121" // safe default
	}

	registerSPARoutes(e)

	// Log info to verify config
	// The values come from PORT and BASEURL, read once at startup.
	// #nosec G706
	log.Printf("Server starting on port %s, baseURL=%s", port, os.Getenv("BASEURL"))

	// Bind to all interfaces, not just 127.0.0.1
	srv := &http.Server{
		Addr:              ":" + port,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	go func() {
		if err := e.StartServer(srv); err != nil && err != http.ErrServerClosed {
			log.Fatalf("API server failed: %v", err)
		}
	}()

	backgroundCtx, cancelBackground := context.WithCancel(context.Background())
	defer cancelBackground()
	go runBackgroundWork(backgroundCtx, hub, stored)

	// Wait for termination signal for graceful shutdown
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	log.Println("Shutting down API server...")
	cancelBackground()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	// e.Shutdown would stop only Echo's own servers, which do not run.
	if err := srv.Shutdown(ctx); err != nil {
		log.Printf("Graceful shutdown failed: %v", err)
	} else {
		log.Println("API server shutdown complete.")
	}
}
