package main

import (
	"os"
	"testing"
)

// PostgreSQL accepts 100 connections by default, and the API and the worker share
// them. Every worker config runs a loop, so the pool needs a limit.
func TestWorkerPoolIsLimited(t *testing.T) {
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL is not set")
	}
	db := connectDB("TEST_DATABASE_URL", url, "test")
	if limit := db.Stats().MaxOpenConnections; limit < 1 || limit > 25 {
		t.Errorf("the pool opens up to %d connections (0 is no limit), want at most 25", limit)
	}
	if err := db.Close(); err != nil {
		t.Error(err)
	}
}
