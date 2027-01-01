package database

import (
	"database/sql"
	"log"
	"time"

	"charon/config"

	_ "github.com/lib/pq"
)

var AppDB *sql.DB
var OutboxDB *sql.DB

// applyPoolLimits sets conservative defaults so connections never grow
// unbounded under load and stale connections are recycled.
func applyPoolLimits(db *sql.DB) {
	db.SetMaxOpenConns(25)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(5 * time.Minute)
	db.SetConnMaxIdleTime(2 * time.Minute)
}

// Initialize connection to custom database (not whatsmeow)
func InitAppDB(appDbURL string) {
	if err := config.CheckDatabaseURL("APP_DATABASE_URL", appDbURL); err != nil {
		log.Fatal(err)
	}
	db, err := sql.Open("postgres", appDbURL)
	if err != nil {
		log.Fatal("Failed to connect app DB:", err)
	}
	applyPoolLimits(db)
	AppDB = db
	err = AppDB.Ping()
	if err != nil {
		log.Fatal("Failed to ping app DB:", err)
	}
	log.Println("App DB (custom) connected successfully")
}

// InitOutboxDB opens the outbox database, which is the app database when no URL
// is set. A configured database that does not answer stops the start. The app
// database must not replace it, because the worker never reads that one.
func InitOutboxDB(outboxURL string) {
	if outboxURL == "" {
		log.Println("OUTBOX_DATABASE_URL not set, falling back to AppDB for outbox features")
		OutboxDB = AppDB
		return
	}
	if err := config.CheckDatabaseURL("OUTBOX_DATABASE_URL", outboxURL); err != nil {
		log.Fatal(err)
	}

	db, err := sql.Open("postgres", outboxURL)
	if err != nil {
		log.Fatal("Failed to open Outbox DB:", err)
	}
	applyPoolLimits(db)
	OutboxDB = db

	if err := db.Ping(); err != nil {
		log.Fatal("Failed to ping Outbox DB:", err)
	}
	log.Println("Outbox DB connected successfully")
}
