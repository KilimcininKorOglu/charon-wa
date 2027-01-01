package handler

import (
	"fmt"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

// Each page is a separate request, so the pages together must show every
// contact exactly once.
func TestContactPagesShowEveryContactOnce(t *testing.T) {
	const total, limit = 120, 50
	stored := make(map[types.JID]types.ContactInfo, total)
	for i := range total {
		jid := types.NewJID(fmt.Sprintf("919000000%03d", i), types.DefaultUserServer)
		stored[jid] = types.ContactInfo{FullName: fmt.Sprintf("Name %d", i%40)} // names repeat
	}

	seen := make(map[string]int)
	for page := 1; page <= 3; page++ {
		for _, contact := range paginateContacts(sortedContacts(stored), page, limit) {
			seen[contact.PhoneNumber]++
		}
	}
	if len(seen) != total {
		t.Errorf("the pages show %d contacts, want %d", len(seen), total)
	}
	for phone, count := range seen {
		if count != 1 {
			t.Errorf("contact %s is shown %d times", phone, count)
		}
	}
}

// The page number comes from the client.
func TestContactPageOutOfRangeIsEmpty(t *testing.T) {
	contacts := make([]ContactInfo, 100)
	for page, want := range map[int]int{1: 50, 2: 50, 3: 0, 4: 0, 300000000000000000: 0} {
		if got := len(paginateContacts(contacts, page, 50)); got != want {
			t.Errorf("page %d: %d contacts, want %d", page, got, want)
		}
	}
}
