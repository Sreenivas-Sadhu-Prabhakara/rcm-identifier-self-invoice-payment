package rcm

import (
	"fmt"
	"strings"
	"time"
)

// Dates are plain calendar days, held as "YYYY-MM-DD" strings. That form sorts
// and compares correctly as text, travels through JSON unchanged and cannot
// pick up a time zone on the way.

const dayLayout = "2006-01-02"

// ParseDay checks a typed date. An empty string is an error: every date this
// tool asks for matters to the answer.
func ParseDay(typed, what string) (string, error) {
	s := strings.TrimSpace(typed)
	if s == "" {
		return "", fmt.Errorf("give the %s", what)
	}
	t, err := time.Parse(dayLayout, s)
	if err != nil {
		return "", fmt.Errorf("the %s %q is not a date in the form YYYY-MM-DD", what, typed)
	}
	if t.Year() < 2017 || t.Year() > 2100 {
		return "", fmt.Errorf("the %s %q is outside the GST years this tool works in", what, typed)
	}
	return t.Format(dayLayout), nil
}

// IST is India Standard Time: a GST date is the date in India, whatever
// time zone the computer is set to.
var IST = time.FixedZone("IST", 5*3600+1800)

// Day is the calendar day of t in India.
func Day(t time.Time) string { return t.In(IST).Format(dayLayout) }

// AddDays moves a valid day string by n days.
func AddDays(day string, n int) string {
	t, _ := time.Parse(dayLayout, day)
	return t.AddDate(0, 0, n).Format(dayLayout)
}

// DaysBetween is to minus from, in whole days.
func DaysBetween(from, to string) int {
	a, _ := time.Parse(dayLayout, from)
	b, _ := time.Parse(dayLayout, to)
	return int(b.Sub(a).Hours() / 24)
}

// FinancialYear gives the Indian financial year (April to March) a day falls
// in, as the four digits used in document numbers: 2026-12-29 is "2627".
func FinancialYear(day string) string {
	t, _ := time.Parse(dayLayout, day)
	start := t.Year()
	if t.Month() < time.April {
		start--
	}
	return fmt.Sprintf("%02d%02d", start%100, (start+1)%100)
}

// FormatDay prints a day the way an Indian invoice does: 29-12-2026.
func FormatDay(day string) string {
	t, err := time.Parse(dayLayout, day)
	if err != nil {
		return day
	}
	return t.Format("02-01-2006")
}
