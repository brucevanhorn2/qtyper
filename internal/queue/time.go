package queue

import (
	"fmt"
	"time"
)

const (
	layoutTimeOnly = "15:04"
	layoutDateTime = "2006-01-02 15:04"
)

// ParseFireTime resolves user input into an absolute FireTime relative to
// now. Input may be a relative duration ("5h", "90m") or an absolute time:
// "15:04" (today, or tomorrow if that time has already passed) or
// "2006-01-02 15:04" (a specific date and time).
func ParseFireTime(input string, now time.Time) (time.Time, error) {
	if d, err := time.ParseDuration(input); err == nil {
		return now.Add(d), nil
	}

	if t, err := time.ParseInLocation(layoutTimeOnly, input, now.Location()); err == nil {
		result := time.Date(now.Year(), now.Month(), now.Day(), t.Hour(), t.Minute(), 0, 0, now.Location())
		if result.Before(now) {
			result = result.AddDate(0, 0, 1)
		}
		return result, nil
	}

	if t, err := time.ParseInLocation(layoutDateTime, input, now.Location()); err == nil {
		return t, nil
	}

	return time.Time{}, fmt.Errorf("qtyper: could not parse time %q (expected a duration like \"5h\", a time like \"15:04\", or \"2006-01-02 15:04\")", input)
}
