package helper

import (
	"bytes"
	"log"
	"strings"
	"testing"
)

// An operator who writes an invalid value must learn from the log that the default is
// in use. Some settings are read with each request, so one line for each is enough.
func TestInvalidSettingIsReportedOnce(t *testing.T) {
	logged, output := &bytes.Buffer{}, log.Writer()
	log.SetOutput(logged)
	defer log.SetOutput(output)

	number := func() any { return GetEnvAsInt("TEST_SETTING", 7) }
	positive := func() any { return GetEnvAsPositiveInt("TEST_SETTING", 7) }
	optional := func() any { return GetEnvAsPositiveInt("TEST_SETTING", 0) }
	ratio := func() any { return GetEnvAsFloatInRange("TEST_SETTING", 0.5, 0, 2) }
	for i, tc := range []struct {
		name, text string
		read       func() any
		want       any
		reported   bool
	}{
		{"number", "12", number, 12, false},
		{"unset", "", number, 7, false},
		{"thousands", "5.000", number, 7, true},
		{"word", "many", positive, 7, true},
		{"zero", "0", positive, 7, true},
		{"zero as the default", "0", optional, 0, false},
		{"negative", "-3", optional, 0, true},
		{"ratio", "1.5", ratio, 1.5, false},
		{"ratio above the limit", "2.5", ratio, 0.5, true},
		{"not a number", "NaN", ratio, 0.5, true},
	} {
		t.Setenv("TEST_SETTING", tc.text)
		logged.Reset()
		for range 3 {
			if got := tc.read(); got != tc.want {
				t.Errorf("%s: value = %v, want %v", tc.name, got, tc.want)
			}
		}
		lines := strings.Count(logged.String(), "TEST_SETTING")
		if (lines == 1) != tc.reported || lines > 1 {
			t.Errorf("%d %s: %d log lines, want a report = %v: %q", i, tc.name, lines, tc.reported, logged)
		}
	}
}
