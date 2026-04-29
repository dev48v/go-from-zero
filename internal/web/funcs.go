package web

import (
	"fmt"
	"strings"
	"time"
)

// templateFuncs are helpers we register on the template tree. They keep
// per-page templates readable: instead of {{printf "%d" .X}} in fifteen
// places we say {{.X | num}}. Doing this in Go (compile-time-safe code)
// is much cleaner than building a 50-line {{if/else}} ladder in HTML.
func templateFuncs() map[string]any {
	return map[string]any{
		"num":       formatNum,
		"kb":        formatKB,
		"age":       formatAge,
		"relTime":   formatRelative,
		"firstLine": firstLine,
		"shortSHA":  shortSHA,
	}
}

// formatNum turns 12345 into "12,345". Pure aesthetic — but the
// difference between "12345 stars" and "12,345 stars" is the
// difference between feeling like a real product and feeling like a
// hackathon submission.
func formatNum(n int) string {
	s := fmt.Sprintf("%d", n)
	// Walk from the right inserting commas every three digits.
	var b strings.Builder
	for i, r := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(r)
	}
	return b.String()
}

// formatKB converts the GitHub repo size (in KB) into a friendly unit.
func formatKB(kb int) string {
	switch {
	case kb < 1024:
		return fmt.Sprintf("%d KB", kb)
	case kb < 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(kb)/1024)
	default:
		return fmt.Sprintf("%.1f GB", float64(kb)/(1024*1024))
	}
}

// formatAge returns "5 years", "11 months" etc — relative to now.
// Stops at the first unit that's >= 1 so the UI is single-line.
func formatAge(t time.Time) string {
	d := time.Since(t)
	years := int(d.Hours() / 24 / 365)
	if years >= 1 {
		return pluralise(years, "year")
	}
	months := int(d.Hours() / 24 / 30)
	if months >= 1 {
		return pluralise(months, "month")
	}
	days := int(d.Hours() / 24)
	return pluralise(days, "day")
}

// formatRelative returns "2 days ago", "just now", etc. Pure UX
// affordance — humans read "3 hours ago" faster than ISO-8601.
func formatRelative(t time.Time) string {
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return pluralise(int(d.Minutes()), "min") + " ago"
	case d < 24*time.Hour:
		return pluralise(int(d.Hours()), "hour") + " ago"
	case d < 30*24*time.Hour:
		return pluralise(int(d.Hours()/24), "day") + " ago"
	case d < 365*24*time.Hour:
		return pluralise(int(d.Hours()/24/30), "month") + " ago"
	default:
		return pluralise(int(d.Hours()/24/365), "year") + " ago"
	}
}

func pluralise(n int, unit string) string {
	if n == 1 {
		return fmt.Sprintf("%d %s", n, unit)
	}
	return fmt.Sprintf("%d %ss", n, unit)
}

// firstLine returns the first line of a commit message — Git
// conventional-commits split subject and body by a blank line, but
// even non-conventional repos almost always have a 50-72 char subject
// on line 1. This keeps the list visually tidy.
func firstLine(s string) string {
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

// shortSHA returns the first 7 chars of a SHA — Git's standard
// abbreviation. Anything longer wastes horizontal space.
func shortSHA(s string) string {
	if len(s) > 7 {
		return s[:7]
	}
	return s
}
