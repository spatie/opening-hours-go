// Package openinghours queries and formats weekly opening hours, exceptions,
// overnight ranges and schema.org OpeningHoursSpecification data.
package openinghours

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrInvalidTime          = errors.New("invalid time")
	ErrInvalidRange         = errors.New("invalid time range")
	ErrInvalidDay           = errors.New("invalid weekday")
	ErrInvalidDate          = errors.New("invalid date or date range")
	ErrInvalidDefinition    = errors.New("invalid opening hours definition")
	ErrOverlap              = errors.New("overlapping time ranges")
	ErrMaximumLimit         = errors.New("maximum day limit exceeded")
	ErrSearchLimit          = errors.New("search limit reached")
	ErrInvalidSpecification = errors.New("invalid OpeningHoursSpecification")
)

// Time is a wall-clock time, including 24:00. Its zero value is midnight.
// Parsed schedule times have minute precision. TimeFromDateTime retains nanoseconds.
type Time struct {
	clock time.Duration
	data  any
}

// ParseTime parses exactly HH:MM, including 24:00 but not 24:01.
func ParseTime(s string) (Time, error) {
	if len(s) != 5 || s[2] != ':' {
		return Time{}, fmt.Errorf("%w: %q", ErrInvalidTime, s)
	}
	for _, i := range []int{0, 1, 3, 4} {
		if s[i] < '0' || s[i] > '9' {
			return Time{}, fmt.Errorf("%w: %q", ErrInvalidTime, s)
		}
	}
	h, m := int(s[0]-'0')*10+int(s[1]-'0'), int(s[3]-'0')*10+int(s[4]-'0')
	if h > 24 || m > 59 || h == 24 && m != 0 {
		return Time{}, fmt.Errorf("%w: %q", ErrInvalidTime, s)
	}
	return Time{clock: time.Duration(h)*time.Hour + time.Duration(m)*time.Minute}, nil
}

// ParsePreciseTime accepts HH:MM or HH:MM:SS with optional fractional seconds.
func ParsePreciseTime(s string) (Time, error) {
	if len(s) == 5 {
		return ParseTime(s)
	}
	t, err := time.Parse("15:04:05.999999999", s)
	if err != nil {
		return Time{}, fmt.Errorf("%w: %q", ErrInvalidTime, s)
	}
	return TimeFromDateTime(t), nil
}

// TimeFromDateTime extracts local wall time without discarding fractional seconds.
func TimeFromDateTime(t time.Time) Time {
	return Time{clock: time.Duration(t.Hour())*time.Hour + time.Duration(t.Minute())*time.Minute + time.Duration(t.Second())*time.Second + time.Duration(t.Nanosecond())}
}

func (t Time) Hours() int     { return int(t.clock / time.Hour) }
func (t Time) Minutes() int   { return int(t.clock / time.Minute % 60) }
func (t Time) String() string { return fmt.Sprintf("%02d:%02d", t.Hours(), t.Minutes()) }
func (t Time) Data() any      { return t.data }
func (t Time) WithData(data any) Time {
	t.data = data
	return t
}
func (t Time) Compare(other Time) int {
	if t.clock < other.clock {
		return -1
	}
	if t.clock > other.clock {
		return 1
	}
	return 0
}
func (t Time) Diff(other Time) time.Duration { return other.clock - t.clock }

// OnDate applies a wall time in the date's location, not elapsed hours since midnight.
// Go's time.Date chooses the offset for ambiguous or nonexistent DST wall times.
func (t Time) OnDate(date time.Time) time.Time {
	return time.Date(date.Year(), date.Month(), date.Day(), t.Hours(), t.Minutes(), int(t.clock/time.Second%60), int(t.clock%time.Second), date.Location())
}

// Format uses Go time layouts. A leading 15:04 preserves the special 24:00 value.
func (t Time) Format(layout string, location *time.Location) string {
	if location == nil {
		location = time.UTC
	}
	d := t.OnDate(time.Date(1970, 1, 1, 0, 0, 0, 0, location))
	if t.Hours() == 24 && strings.HasPrefix(layout, "15:04") {
		return "24:00" + d.Format(layout[len("15:04"):])
	}
	return d.Format(layout)
}

// TimeRange has an inclusive start and exclusive end. Reversed ranges run overnight.
type TimeRange struct {
	start, end Time
	data       any
}

func ParseRange(s string) (TimeRange, error) {
	a, b, ok := strings.Cut(s, "-")
	if !ok {
		return TimeRange{}, fmt.Errorf("%w: %q", ErrInvalidRange, s)
	}
	start, err := ParseTime(a)
	if err != nil {
		return TimeRange{}, err
	}
	end, err := ParseTime(b)
	if err != nil {
		return TimeRange{}, err
	}
	return TimeRange{start: start, end: end}, nil
}

func (r TimeRange) Start() Time { return r.start }
func (r TimeRange) End() Time   { return r.end }
func (r TimeRange) Data() any   { return r.data }
func (r TimeRange) WithData(data any) TimeRange {
	r.data = data
	return r
}
func (r TimeRange) String() string { return r.start.String() + "-" + r.end.String() }
func (r TimeRange) Format(layout, separator string, location *time.Location) string {
	return r.start.Format(layout, location) + separator + r.end.Format(layout, location)
}
func (r TimeRange) OverflowsNextDay() bool { return r.start.clock > r.end.clock }
func (r TimeRange) Contains(t Time) bool {
	return t.clock >= r.start.clock && (r.OverflowsNextDay() || t.clock < r.end.clock)
}
func (r TimeRange) ContainsNight(t Time) bool { return r.OverflowsNextDay() && t.clock < r.end.clock }

// Overlaps tests both ranges symmetrically. Touching endpoints do not overlap.
// Overnight ranges are compared on their opening date.
func (r TimeRange) Overlaps(other TimeRange) bool {
	a, b := r.end.clock, other.end.clock
	if r.OverflowsNextDay() {
		a += 24 * time.Hour
	}
	if other.OverflowsNextDay() {
		b += 24 * time.Hour
	}
	return r.start.clock < b && other.start.clock < a && a > r.start.clock && b > other.start.clock
}

// DateTimeRange attaches calendar dates and locations to a range.
type DateTimeRange struct {
	Start, End time.Time
	Data       any
}
