package main

import (
	"database/sql"
	"log"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/joho/godotenv"
	_ "github.com/lib/pq"

	"charon/config"
)

var (
	ConfigDB *sql.DB
	OutboxDB *sql.DB

	// Populated via -ldflags at build time (see Makefile).
	version   = ""
	commit    = ""
	buildDate = ""
)

func initDB() {
	// 1. Initialise ConfigDB (always APP_DATABASE_URL)
	appDBURL := os.Getenv("APP_DATABASE_URL")
	if appDBURL == "" {
		log.Fatal("APP_DATABASE_URL is not set")
	}
	ConfigDB = connectDB("APP_DATABASE_URL", appDBURL, "Config")

	// 2. Initialise OutboxDB (OUTBOX_DATABASE_URL or fallback)
	outboxDBURL := os.Getenv("OUTBOX_DATABASE_URL")
	if outboxDBURL == "" {
		log.Println("OUTBOX_DATABASE_URL not set, falling back to APP_DATABASE_URL for outbox")
		OutboxDB = ConfigDB
	} else {
		OutboxDB = connectDB("OUTBOX_DATABASE_URL", outboxDBURL, "Outbox")
	}
}

// connectDB opens the database that the environment variable names.
func connectDB(variable, dbURL, label string) *sql.DB {
	if err := config.CheckDatabaseURL(variable, dbURL); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatalf("Failed to open %s database: %v", label, err)
	}

	// The limits of the API pools. Every enabled config runs a loop, and without a
	// limit they could take all connections of the server.
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)

	if err := db.Ping(); err != nil {
		log.Fatalf("Failed to ping %s database: %v", label, err)
	}

	log.Printf("Successfully connected to %s database", label)
	return db
}

func defaultVersion(v string) string {
	if v == "" {
		return "dev"
	}
	return v
}

func main() {
	log.Printf("Charon outbox worker starting (version=%s commit=%s built=%s)",
		defaultVersion(version), defaultVersion(commit), defaultVersion(buildDate))

	// 1. Load configuration
	if err := godotenv.Load(); err != nil {
		_ = godotenv.Load("../../.env")
	}

	// 2. Load the phone tunables, so the worker classifies a number exactly as
	// the API does.
	config.LoadPhoneConfig()

	// 3. Initialize database
	initDB()
	defer func() { _ = ConfigDB.Close() }()
	if OutboxDB != ConfigDB {
		defer func() { _ = OutboxDB.Close() }()
	}

	// 4. Worker Configuration
	apiBaseURL := os.Getenv("OUTBOX_API_BASEURL")
	if apiBaseURL == "" {
		port := os.Getenv("PORT")
		if port == "" {
			port = "2121"
		}
		apiBaseURL = "http://localhost:" + port
	}

	apiKey := os.Getenv("WORKER_API_KEY")
	if apiKey == "" {
		log.Fatal("WORKER_API_KEY is not set (create an admin API key via the web UI)")
	}

	// 5. Initialize API Client
	client := NewCharonClient(apiBaseURL, apiKey)

	// 6. Start Worker Manager
	manager := NewWorkerManager(client)
	manager.Start()

	// 7. Wait for termination signal
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down worker...")
	manager.Stop()
	log.Println("Worker shutdown complete.")
}
