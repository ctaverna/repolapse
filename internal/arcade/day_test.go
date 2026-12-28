package arcade

import (
	"testing"
	"time"
)

func TestIntervalOfDay(t *testing.T) {
	first := time.Date(2020, 3, 10, 15, 30, 0, 0, time.UTC)
	d := &Data{First: first.Unix(), Size: 3 * 86400, Counts: make([]int, 100)}
	day := func(y int, m time.Month, dd int) time.Time { return time.Date(y, m, dd, 0, 0, 0, 0, time.UTC) }
	for _, c := range []struct {
		name string
		day  time.Time
		want int
	}{
		{"before the first commit", day(2019, 1, 1), 0},
		{"the day before the first commit", day(2020, 3, 9), 0},
		{"the day of the first commit", day(2020, 3, 10), 0},
		{"the next day, in the first interval", day(2020, 3, 11), 0},
		{"the end of this day is in the second interval, which begins the evening of the 13th", day(2020, 3, 13), 1},
		{"the day after that", day(2020, 3, 14), 1},
		{"in the middle", day(2020, 4, 9), 10},
		{"far after the last interval", day(2030, 1, 1), 99},
	} {
		if got := d.IntervalOfDay(c.day); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
	// A day is many intervals when they are short: the first of them.
	short := &Data{First: first.Unix(), Size: 3600, Counts: make([]int, 500)}
	if got := short.IntervalOfDay(day(2020, 3, 12)); got != 56 { // 56 hours and a half after the first commit, at the end of the day
		t.Errorf("short intervals: %d", got)
	}
	if got := (&Data{First: first.Unix(), Size: 60, Counts: make([]int, 1)}).IntervalOfDay(day(2021, 1, 1)); got != 0 {
		t.Errorf("one interval: %d", got)
	}
}
