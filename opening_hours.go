package openinghours

import (
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
)

const DefaultDayLimit = 8

// DateFilter returns a date override and true, or false when it does not apply.
// A zero Day with true means closed. The first matching filter wins.
type DateFilter func(time.Time) (Day, bool)

// Config describes a regular week and date-specific exceptions.
// Keys accept English weekdays or weekday ranges, and ISO dates or date ranges.
type Config struct {
	Week                     map[string]Day
	Exceptions               map[string]Day
	Filters                  []DateFilter
	Timezone, OutputTimezone *time.Location
	Overflow                 bool
	DayLimit                 int
	Data                     any
	// Now replaces the clock for IsOpen, IsClosed and month/day queries.
	Now func() time.Time
}

// OpeningHours holds an immutable schedule. It is safe for concurrent queries
// when its metadata, clock and filters are safe for concurrent use.
type OpeningHours struct {
	week                     [7]Day
	exceptions               map[string]Day
	filters                  []DateFilter
	timezone, outputTimezone *time.Location
	overflow                 bool
	dayLimit                 int
	data                     any
	now                      func() time.Time
}

func New(c Config) (*OpeningHours, error) {
	h := &OpeningHours{exceptions: make(map[string]Day), filters: slices.Clone(c.Filters), timezone: c.Timezone, outputTimezone: c.OutputTimezone, overflow: c.Overflow, data: c.Data, now: c.Now, dayLimit: c.DayLimit}
	if h.now == nil {
		h.now = time.Now
	}
	for _, filter := range h.filters {
		if filter == nil {
			return nil, fmt.Errorf("%w: nil filter", ErrInvalidDefinition)
		}
	}
	var seen [7]bool
	for key, day := range c.Week {
		days, err := expandWeekdays(key)
		if err != nil {
			return nil, err
		}
		for _, weekday := range days {
			if seen[weekday] {
				return nil, fmt.Errorf("%w: duplicate %s", ErrInvalidDefinition, weekday)
			}
			seen[weekday] = true
			h.week[weekday] = day
		}
	}
	for key, day := range c.Exceptions {
		dates, err := expandDates(key)
		if err != nil {
			return nil, err
		}
		for _, date := range dates {
			if _, exists := h.exceptions[date]; exists {
				return nil, fmt.Errorf("%w: duplicate %s", ErrInvalidDate, date)
			}
			h.exceptions[date] = day
		}
	}
	if h.dayLimit < 0 {
		return nil, fmt.Errorf("%w: negative day limit", ErrInvalidDefinition)
	}
	if h.dayLimit == 0 {
		h.dayLimit = DefaultDayLimit
		if len(h.exceptions) > 0 {
			h.dayLimit = 366
		}
	}
	return h, nil
}

func (h *OpeningHours) Data() any             { return h.data }
func (h *OpeningHours) DayLimit() int         { return h.dayLimit }
func (h *OpeningHours) Filters() []DateFilter { return slices.Clone(h.filters) }
func (h *OpeningHours) ForWeek() map[time.Weekday]Day {
	out := make(map[time.Weekday]Day, 7)
	for _, day := range weekdays {
		out[day] = h.week[day]
	}
	return out
}
func (h *OpeningHours) ForDay(day time.Weekday) (Day, error) {
	if day < time.Sunday || day > time.Saturday {
		return Day{}, fmt.Errorf("%w: %d", ErrInvalidDay, day)
	}
	return h.week[day], nil
}
func (h *OpeningHours) Exceptions() map[string]Day { return maps.Clone(h.exceptions) }

func (h *OpeningHours) local(t time.Time) time.Time {
	if h.timezone != nil {
		return t.In(h.timezone)
	}
	return t
}
func (h *OpeningHours) output(t, input time.Time) time.Time {
	if h.outputTimezone != nil {
		return t.In(h.outputTimezone)
	}
	return t.In(input.Location())
}

func (h *OpeningHours) ForDate(date time.Time) Day {
	date = h.local(date)
	for _, filter := range h.filters {
		if day, ok := filter(date); ok {
			return day
		}
	}
	if day, ok := h.exceptions[date.Format("2006-01-02")]; ok {
		return day
	}
	if day, ok := h.exceptions[date.Format("01-02")]; ok {
		return day
	}
	return h.week[date.Weekday()]
}

// ForDateTime returns matching ranges, including the previous night's ranges.
// Like PHP's range lookup, it considers the previous night regardless of Overflow.
func (h *OpeningHours) ForDateTime(date time.Time) []TimeRange {
	date = h.local(date)
	clock := TimeFromDateTime(date)
	out := h.ForDate(date).ForTime(clock)
	return append(out, h.ForDate(date.AddDate(0, 0, -1)).ForNightTime(clock)...)
}

func (h *OpeningHours) IsOpenOn(day string) (bool, error) {
	if weekday, err := parseWeekday(day); err == nil {
		return !h.week[weekday].IsEmpty(), nil
	}
	if len(day) == 5 {
		day = fmt.Sprintf("%04d-%s", h.local(h.now()).Year(), day)
	}
	date, err := time.Parse("2006-01-02", day)
	if err != nil {
		return false, fmt.Errorf("%w: %q", ErrInvalidDate, day)
	}
	loc := h.local(h.now()).Location()
	date = time.Date(date.Year(), date.Month(), date.Day(), 0, 0, 0, 0, loc)
	return !h.ForDate(date).IsEmpty(), nil
}
func (h *OpeningHours) IsClosedOn(day string) (bool, error) {
	open, err := h.IsOpenOn(day)
	return !open, err
}
func (h *OpeningHours) IsOpenAt(t time.Time) bool {
	t = h.local(t)
	clock := TimeFromDateTime(t)
	return h.ForDate(t).IsOpenAt(clock) || h.overflow && h.ForDate(t.AddDate(0, 0, -1)).IsOpenAtNight(clock)
}
func (h *OpeningHours) IsClosedAt(t time.Time) bool { return !h.IsOpenAt(t) }
func (h *OpeningHours) IsOpen() bool                { return h.IsOpenAt(h.now()) }
func (h *OpeningHours) IsClosed() bool              { return !h.IsOpen() }
func (h *OpeningHours) IsAlwaysClosed() bool {
	if len(h.filters) > 0 {
		return false
	}
	for _, d := range h.week {
		if !d.IsEmpty() {
			return false
		}
	}
	for _, d := range h.exceptions {
		if !d.IsEmpty() {
			return false
		}
	}
	return true
}
func (h *OpeningHours) IsAlwaysOpen() bool {
	if len(h.filters) > 0 {
		return false
	}
	for _, d := range h.week {
		if d.String() != "00:00-24:00" {
			return false
		}
	}
	for _, d := range h.exceptions {
		if d.String() != "00:00-24:00" {
			return false
		}
	}
	return true
}

type WeekGroup struct {
	Days  []time.Weekday
	Hours Day
}

func (h *OpeningHours) ForWeekCombined() []WeekGroup        { return h.groups(false) }
func (h *OpeningHours) ForWeekConsecutiveDays() []WeekGroup { return h.groups(true) }
func (h *OpeningHours) groups(consecutive bool) []WeekGroup {
	var groups []WeekGroup
	for _, day := range weekdays {
		index := -1
		for i, g := range groups {
			if (!consecutive || i == len(groups)-1) && g.Hours.String() == h.week[day].String() {
				index = i
				break
			}
		}
		if index < 0 {
			groups = append(groups, WeekGroup{[]time.Weekday{day}, h.week[day]})
		} else {
			groups[index].Days = append(groups[index].Days, day)
		}
	}
	return groups
}
func (h *OpeningHours) RegularClosingDays() []time.Weekday {
	var out []time.Weekday
	for _, day := range weekdays {
		if h.week[day].IsEmpty() {
			out = append(out, day)
		}
	}
	return out
}
func (h *OpeningHours) RegularClosingDaysISO() []int {
	var out []int
	for _, d := range h.RegularClosingDays() {
		out = append(out, (int(d)+6)%7+1)
	}
	return out
}
func (h *OpeningHours) ExceptionalClosingDates() []string {
	var out []string
	for date, day := range h.exceptions {
		if day.IsEmpty() {
			out = append(out, date)
		}
	}
	slices.Sort(out)
	return out
}

func (h *OpeningHours) CurrentOpenRange(t time.Time) (DateTimeRange, bool) {
	local := h.local(t)
	ranges := h.ForDateTime(local)
	if len(ranges) == 0 {
		return DateTimeRange{}, false
	}
	r := ranges[len(ranges)-1]
	date := local
	if r.OverflowsNextDay() && TimeFromDateTime(local).clock < r.end.clock {
		date = date.AddDate(0, 0, -1)
	}
	endDate := date
	if r.OverflowsNextDay() {
		endDate = date.AddDate(0, 0, 1)
	}
	return DateTimeRange{Start: h.output(r.start.OnDate(date), t), End: h.output(r.end.OnDate(endDate), t), Data: r.data}, true
}
func (h *OpeningHours) CurrentOpenRangeStart(t time.Time) (time.Time, bool) {
	r, ok := h.CurrentOpenRange(t)
	return r.Start, ok
}
func (h *OpeningHours) CurrentOpenRangeEnd(t time.Time) (time.Time, bool) {
	r, ok := h.CurrentOpenRange(t)
	return r.End, ok
}

func expandDates(key string) ([]string, error) {
	key = strings.TrimSpace(key)
	a, b, ok := strings.Cut(key, " to ")
	if !ok {
		a, b, ok = strings.Cut(key, " - ")
	}
	if !ok && len(key) == 11 && key[5] == '-' {
		a, b, ok = key[:5], key[6:], true
	}
	if !ok && len(key) == 21 && key[10] == '-' {
		a, b, ok = key[:10], key[11:], true
	}
	if !ok {
		a, b = key, key
	}
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	recurring := len(a) == 5
	if recurring != (len(b) == 5) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidDate, key)
	}
	if recurring {
		a, b = "2024-"+a, "2024-"+b
	}
	start, e1 := time.Parse("2006-01-02", a)
	end, e2 := time.Parse("2006-01-02", b)
	if e1 != nil || e2 != nil || end.Before(start) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidDate, key)
	}
	layout := "2006-01-02"
	if recurring {
		layout = "01-02"
	}
	var dates []string
	for d := start; !d.After(end); d = d.AddDate(0, 0, 1) {
		dates = append(dates, d.Format(layout))
	}
	return dates, nil
}
