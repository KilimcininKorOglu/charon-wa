package helper

import (
	"fmt"
	// The random numbers only pick a text variant and protect nothing.
	"math/rand" // nosemgrep: go.lang.security.audit.crypto.math_random.math-random-used
	"strings"
	"time"
)

// RenderSpintax fills in the variables and replaces each group {a|b} by one of its
// options. An option can hold other groups. A brace without a partner is text. The
// time grows with the length of the text, because every user shares the worker that
// renders the lines.
func RenderSpintax(text string) string {
	text = RenderDynamicVariables(text)
	var out strings.Builder
	renderGroups(&out, text, spintaxGroups(text), 0, len(text))
	return out.String()
}

// spintaxGroups finds the groups of the text. The key is the position of the
// opening brace. The value holds the positions of the separators of the group and,
// as the last one, of its closing brace.
func spintaxGroups(text string) map[int][]int {
	groups := map[int][]int{}
	var open []int
	for i := range len(text) {
		switch text[i] {
		case '{':
			open = append(open, i)
		case '|', '}':
			if len(open) == 0 {
				continue
			}
			start := open[len(open)-1]
			groups[start] = append(groups[start], i)
			if text[i] == '}' {
				open = open[:len(open)-1]
			}
		}
	}
	for _, start := range open { // never closed
		delete(groups, start)
	}
	return groups
}

// renderGroups writes text[from:to] and only the chosen option of each group.
func renderGroups(out *strings.Builder, text string, groups map[int][]int, from, to int) {
	for from < to {
		next := strings.IndexByte(text[from:to], '{')
		if next < 0 {
			break
		}
		start := from + next
		ends, isGroup := groups[start]
		if !isGroup {
			out.WriteString(text[from : start+1])
			from = start + 1
			continue
		}
		out.WriteString(text[from:start])
		// Spintax picks message wording, never a secret.
		// #nosec G404
		choice := rand.Intn(len(ends))
		optionStart := start + 1
		if choice > 0 {
			optionStart = ends[choice-1] + 1
		}
		renderGroups(out, text, groups, optionStart, ends[choice])
		from = ends[len(ends)-1] + 1
	}
	out.WriteString(text[from:to])
}

func RenderDynamicVariables(text string) string {
	now := time.Now()

	hour := now.Hour()
	var timeGreeting string
	switch {
	case hour >= 5 && hour < 10:
		timeGreeting = "Good morning"
	case hour >= 10 && hour < 15:
		timeGreeting = "Good afternoon"
	case hour >= 15 && hour < 18:
		timeGreeting = "Good evening"
	default:
		timeGreeting = "Good night"
	}

	dayNames := []string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}
	dayName := dayNames[now.Weekday()]

	monthNames := []string{"", "Januari", "Februari", "Maret", "April", "Mei", "Juni",
		"Juli", "Agustus", "September", "Oktober", "November", "Desember"}
	date := fmt.Sprintf("%d %s %d", now.Day(), monthNames[now.Month()], now.Year())

	result := text
	result = strings.ReplaceAll(result, "{TIME_GREETING}", timeGreeting)
	result = strings.ReplaceAll(result, "{DAY_NAME}", dayName)
	result = strings.ReplaceAll(result, "{DATE}", date)

	return result
}
