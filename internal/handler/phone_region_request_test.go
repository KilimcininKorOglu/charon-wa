package handler

import (
	"net/http"
	"testing"

	"charon/config"
	"charon/internal/dbtest"
	"charon/internal/model"
)

// GET names the field defaultRegion and POST default_region. A client that sends back
// what it read must not clear the region, because every number without a country code
// is then refused.
func TestPhoneRegionNeedsItsField(t *testing.T) {
	dbtest.UseSchema(t)
	previous := config.PhoneRegion()
	t.Cleanup(func() { config.SetPhoneRegion(previous) })

	for _, step := range []struct {
		body   string
		status int
		region string
	}{
		{`{"default_region":"tr"}`, http.StatusOK, "TR"},
		{`{"defaultRegion":"DE"}`, http.StatusBadRequest, "TR"},
		{`{}`, http.StatusBadRequest, "TR"},
		{``, http.StatusBadRequest, "TR"},
		{`{"default_region":null}`, http.StatusBadRequest, "TR"},
		{`{"default_region":"XX"}`, http.StatusBadRequest, "TR"},
		{`{"default_region":""}`, http.StatusOK, ""},
	} {
		if status := (auditCall{handle: UpdatePhoneConfigHandler, body: step.body}).send(t, true, "test").Code; status != step.status {
			t.Errorf("%s: status = %d, want %d", step.body, status, step.status)
		}
		stored, _, err := model.GetPhoneConfig()
		if err != nil {
			t.Fatal(err)
		}
		if region := config.PhoneRegion(); region != step.region || stored.DefaultRegion != step.region {
			t.Errorf("%s: region = %q, stored = %q, want %q", step.body, region, stored.DefaultRegion, step.region)
		}
	}
}
