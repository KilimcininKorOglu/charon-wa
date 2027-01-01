package handler

import (
	"net/http"
	"testing"

	"charon/internal/dbtest"
)

// An admin can remove a detail of the company. A client that sends only some fields
// changes only these.
func TestEmptyIdentityFieldIsCleared(t *testing.T) {
	dbtest.UseSchema(t)
	dbtest.MustExec(t, `INSERT INTO users (id, username, email, password_hash, role) VALUES (1, 'a', 'a@example.com', 'x', 'admin')`)
	t.Chdir(t.TempDir())
	for _, form := range []map[string]string{
		{"company_name": "Example", "company_phone": "1", "company_address": "Street"},
		{"company_phone": "", "company_address": "Road"},
	} {
		if status := sendIdentity(t, form, nil); status != http.StatusOK {
			t.Fatalf("form %v: status = %d", form, status)
		}
	}
	got := storedIdentity(t)
	if got.CompanyPhone != "" || got.CompanyAddress != "Road" || got.CompanyName != "Example" {
		t.Errorf("identity = %+v, want no phone, the new address and the old name", got)
	}
}
