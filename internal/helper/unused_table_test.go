package helper_test

import (
	"testing"

	"charon/internal/dbtest"
	"charon/internal/helper"
)

// An installation of an older version has this table with its rows. Nothing reads it.
func TestUpdateRemovesTheWorkerEvents(t *testing.T) {
	db := dbtest.UseSchema(t)
	dbtest.MustExec(t, `CREATE TABLE IF NOT EXISTS worker_system_logs (worker_name TEXT, level TEXT, message TEXT);
		INSERT INTO worker_system_logs (worker_name, level, message) VALUES ('w', 'INFO', 'm')`)

	helper.InitCustomSchema()

	var gone bool
	if err := db.QueryRow(`SELECT to_regclass('worker_system_logs') IS NULL`).Scan(&gone); err != nil {
		t.Fatal(err)
	}
	if !gone {
		t.Error("the table is still there")
	}
}
