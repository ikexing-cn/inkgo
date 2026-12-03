package extras

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Counter keeps the daily baseline, goal, and 60-day history in local per-book storage.
type Counter struct {
	Day      string         `json:"day,omitempty"`
	DayStart int            `json:"day_start,omitempty"`
	Goal     int            `json:"day_goal,omitempty"`
	Days     map[string]int `json:"days,omitempty"`
}

const keepDays = 60

// LastDays returns what was written on each of the last n days ending today.
func (c Counter) LastDays(total int, now time.Time, n int) []int {
	out := make([]int, n)
	k := c.Today(total, now)
	for i := range n {
		day := now.AddDate(0, 0, i-n+1).Format(time.DateOnly)
		out[i] = c.Days[day]
	}
	out[n-1] = k
	return out
}

// Today returns how much the book grew today, or 0 before Roll begins a new day.
func (c Counter) Today(total int, now time.Time) int {
	if now.Format(time.DateOnly) != c.Day {
		return 0
	}
	return total - c.DayStart
}

// Roll starts a new local day from the current total and prunes history past 60 days.
func (c *Counter) Roll(total int, now time.Time) bool {
	day := now.Format(time.DateOnly)
	if day == c.Day {
		return false
	}
	if c.Day != "" {
		if c.Days == nil {
			c.Days = map[string]int{}
		}
		c.Days[c.Day] = total - c.DayStart
		for len(c.Days) > keepDays {
			delete(c.Days, slices.Min(slices.Collect(maps.Keys(c.Days))))
		}
	}
	c.Day, c.DayStart = day, total
	return true
}

// SetGoal applies a valid daily goal string, leaving invalid values unchanged.
func (c *Counter) SetGoal(text string) bool {
	if n, ok := CountOrNone(text); ok {
		c.Goal = n
		return true
	}
	return false
}

// CountOrNone parses an optional positive integer count; empty string clears the goal.
func CountOrNone(text string) (n int, ok bool) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, true
	}
	n, err := strconv.Atoi(text)
	return n, err == nil && n > 0
}
