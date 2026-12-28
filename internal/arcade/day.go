package arcade

import "time"

// IntervalOfDay is the interval that holds the last second of a day, for the picture of --at: the show has reached
// it when the work of the whole day is in the picture, and when the intervals are shorter than a day the date at the
// top is that day. It is the first interval for a day before the first commit, and the last for a day after
// the last interval. The day is a time in UTC.
func (d *Data) IntervalOfDay(day time.Time) int {
	last := len(d.Counts) - 1
	t := day.Unix() + 86400 - 1
	if t <= d.First || last <= 0 || d.Size == 0 {
		return 0
	}
	return int(min(uint64(last), uint64(t-d.First)/d.Size))
}
