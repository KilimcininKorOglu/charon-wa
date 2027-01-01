package helper

import (
	"maps"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestRenderSpintaxNoSpintax(t *testing.T) {
	input := "Hello World"
	result := RenderSpintax(input)
	if result != input {
		t.Errorf("RenderSpintax(%q) = %q, want %q", input, result, input)
	}
}

func TestRenderSpintaxSimple(t *testing.T) {
	input := "{Hello|Hi|Hey}"
	result := RenderSpintax(input)
	valid := []string{"Hello", "Hi", "Hey"}
	found := slices.Contains(valid, result)
	if !found {
		t.Errorf("RenderSpintax(%q) = %q, expected one of %v", input, result, valid)
	}
}

func TestRenderSpintaxNested(t *testing.T) {
	input := "{Good {morning|evening}|Hi}"
	result := RenderSpintax(input)
	// Should produce one of: "Good morning", "Good evening", "Hi"
	if !strings.HasPrefix(result, "Good ") && result != "Hi" {
		t.Errorf("RenderSpintax(%q) = %q, unexpected result", input, result)
	}
}

// A group with one option has one result, so these texts show the structure.
func TestRenderSpintaxKeepsTheTextAroundTheGroups(t *testing.T) {
	for input, want := range map[string]string{
		"{a}{b} c":    "ab c",
		"x { {a} } y": "x  a  y",
		"{}":          "",
		"{a {b} c":    "{a b c",
		":} {a}":      ":} a",
		"a|b {c}":     "a|b c",
		"{ş{ğ}}ü":     "şğü",
	} {
		if got := RenderSpintax(input); got != want {
			t.Errorf("RenderSpintax(%q) = %q, want %q", input, got, want)
		}
	}
}

// Every option, also an inner one, must be able to appear.
func TestRenderSpintaxReachesEveryOption(t *testing.T) {
	want := []string{"a", "b c", "b d", "e"}
	seen := map[string]bool{}
	for range 500 {
		seen[RenderSpintax("{a|b {c|d}|e}")] = true
	}
	if got := slices.Sorted(maps.Keys(seen)); !slices.Equal(got, want) {
		t.Errorf("results = %q, want %q", got, want)
	}
}

// One worker renders the lines of all users, so a long line of one user must not
// stop the others.
func TestRenderSpintaxIsFastForALongText(t *testing.T) {
	for name, tc := range map[string]struct{ input, want string }{
		"many groups": {strings.Repeat("{a}", 200_000), strings.Repeat("a", 200_000)},
		"deep groups": {strings.Repeat("{", 200_000) + "a" + strings.Repeat("}", 200_000), "a"},
	} {
		start := time.Now()
		if got := RenderSpintax(tc.input); got != tc.want {
			t.Errorf("%s: wrong result with %d bytes", name, len(got))
		}
		if took := time.Since(start); took > time.Second {
			t.Errorf("%s: rendering took %v, want less than a second", name, took)
		}
	}
}

func TestRenderSpintaxEmpty(t *testing.T) {
	result := RenderSpintax("")
	if result != "" {
		t.Errorf("RenderSpintax(\"\") = %q, want empty", result)
	}
}
