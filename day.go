package openinghours

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Day is a sorted, read-only collection of non-overlapping ranges.
// The zero value is closed all day.
type Day struct {
	ranges []TimeRange
	data   any
}

func ParseDay(ranges ...string) (Day, error) {
	values := make([]TimeRange, 0, len(ranges))
	for _, s := range ranges {
		r, err := ParseRange(s)
		if err != nil {
			return Day{}, err
		}
		values = append(values, r)
	}
	return NewDay(values...)
}

// NewDay copies, sorts and validates ranges. Touching ranges are allowed.
func NewDay(ranges ...TimeRange) (Day, error) {
	ranges = slices.Clone(ranges)
	slices.SortStableFunc(ranges, func(a, b TimeRange) int { return a.start.Compare(b.start) })
	for i, a := range ranges {
		for _, b := range ranges[i+1:] {
			if a.Overlaps(b) {
				return Day{}, fmt.Errorf("%w: %s and %s", ErrOverlap, a, b)
			}
		}
	}
	return Day{ranges: ranges}, nil
}

func (d Day) WithData(data any) Day {
	d.data = data
	return d
}
func (d Day) Data() any           { return d.data }
func (d Day) Ranges() []TimeRange { return slices.Clone(d.ranges) }
func (d Day) Len() int            { return len(d.ranges) }
func (d Day) IsEmpty() bool       { return len(d.ranges) == 0 }
func (d Day) String() string {
	s := make([]string, len(d.ranges))
	for i, r := range d.ranges {
		s[i] = r.String()
	}
	return strings.Join(s, ",")
}
func (d Day) IsOpenAt(t Time) bool {
	for _, r := range d.ranges {
		if r.Contains(t) {
			return true
		}
	}
	return false
}
func (d Day) IsOpenAtNight(t Time) bool {
	for _, r := range d.ranges {
		if r.ContainsNight(t) {
			return true
		}
	}
	return false
}
func (d Day) ForTime(t Time) []TimeRange {
	var out []TimeRange
	for _, r := range d.ranges {
		if r.Contains(t) {
			out = append(out, r)
		}
	}
	return out
}
func (d Day) ForNightTime(t Time) []TimeRange {
	var out []TimeRange
	for _, r := range d.ranges {
		if r.ContainsNight(t) {
			out = append(out, r)
		}
	}
	return out
}

func (d Day) NextOpen(t Time) (Time, bool)      { return d.boundary(t, true, true) }
func (d Day) NextClose(t Time) (Time, bool)     { return d.boundary(t, false, true) }
func (d Day) PreviousOpen(t Time) (Time, bool)  { return d.boundary(t, true, false) }
func (d Day) PreviousClose(t Time) (Time, bool) { return d.boundary(t, false, false) }

func (d Day) boundary(t Time, opening, forward bool) (Time, bool) {
	for n := range d.ranges {
		i := n
		if !forward {
			i = len(d.ranges) - 1 - n
		}
		r := d.ranges[i]
		if opening {
			if forward && r.start.clock > t.clock || !forward && r.start.clock < t.clock {
				return r.start, true
			}
		} else if forward && (r.Contains(t) || r.start.clock > t.clock) || !forward && r.end.clock < t.clock {
			return r.end, true
		}
	}
	return Time{}, false
}

func (d Day) openAtEnd() bool { return d.IsOpenAt(Time{clock: 23*time.Hour + 59*time.Minute}) }

var weekdays = [...]time.Weekday{time.Monday, time.Tuesday, time.Wednesday, time.Thursday, time.Friday, time.Saturday, time.Sunday}

func parseWeekday(name string) (time.Weekday, error) {
	for _, day := range weekdays {
		if strings.EqualFold(name, day.String()) {
			return day, nil
		}
	}
	return 0, fmt.Errorf("%w: %q", ErrInvalidDay, name)
}

func expandWeekdays(key string) ([]time.Weekday, error) {
	a, b, ok := strings.Cut(key, " to ")
	if !ok {
		a, b, ok = strings.Cut(key, "-")
	}
	start, err := parseWeekday(strings.TrimSpace(a))
	if err != nil {
		return nil, err
	}
	if !ok {
		return []time.Weekday{start}, nil
	}
	end, err := parseWeekday(strings.TrimSpace(b))
	if err != nil {
		return nil, err
	}
	days := []time.Weekday{start}
	for start != end {
		start = (start + 1) % 7
		days = append(days, start)
	}
	return days, nil
}
