package openinghours

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"time"
)

// ParseJSON creates a schedule from PHP-style JSON definitions.
// Optional callbacks customize the parsed config, including filters and clocks.
func ParseJSON(data []byte, configure ...func(*Config)) (*OpeningHours, error) {
	c, err := parseConfig(data, false, true)
	if err != nil {
		return nil, err
	}
	for _, apply := range configure {
		apply(&c)
	}
	return New(c)
}

// ParseJSONAndMerge merges overlapping and touching ranges before validation.
// When ignoreData is false, only ranges with deeply equal metadata are merged.
func ParseJSONAndMerge(data []byte, ignoreData bool, configure ...func(*Config)) (*OpeningHours, error) {
	c, err := parseConfig(data, true, ignoreData)
	if err != nil {
		return nil, err
	}
	for _, apply := range configure {
		apply(&c)
	}
	return New(c)
}

func parseConfig(data []byte, merge, ignoreData bool) (Config, error) {
	var empty []json.RawMessage
	if err := json.Unmarshal(data, &empty); err == nil && empty != nil && len(empty) == 0 {
		return Config{}, nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(data, &object); err != nil || object == nil {
		return Config{}, fmt.Errorf("%w: expected JSON object", ErrInvalidDefinition)
	}
	c := Config{Week: make(map[string]Day), Exceptions: make(map[string]Day)}
	for key, value := range object {
		switch key {
		case "data":
			if err := json.Unmarshal(value, &c.Data); err != nil {
				return c, err
			}
		case "overflow":
			if err := json.Unmarshal(value, &c.Overflow); err != nil || string(value) == "null" {
				return c, fmt.Errorf("%w: overflow must be a boolean", ErrInvalidDefinition)
			}
		case "timezone":
			if string(value) == "null" {
				continue
			}
			var name string
			if err := json.Unmarshal(value, &name); err == nil {
				loc, err := loadLocation(name)
				if err != nil {
					return c, err
				}
				c.Timezone = loc
				continue
			}
			var zones map[string]*string
			if err := json.Unmarshal(value, &zones); err != nil {
				return c, fmt.Errorf("%w: timezone", ErrInvalidDefinition)
			}
			for key, name := range zones {
				if key != "input" && key != "output" {
					return c, fmt.Errorf("%w: timezone key %q", ErrInvalidDefinition, key)
				}
				if name == nil {
					continue
				}
				loc, err := loadLocation(*name)
				if err != nil {
					return c, err
				}
				if key == "input" {
					c.Timezone = loc
				} else {
					c.OutputTimezone = loc
				}
			}
		case "exceptions":
			var exceptions map[string]json.RawMessage
			if err := json.Unmarshal(value, &exceptions); err != nil || exceptions == nil {
				return c, fmt.Errorf("%w: exceptions must be an object", ErrInvalidDefinition)
			}
			for date, value := range exceptions {
				d, err := parseDayJSON(value, merge, ignoreData)
				if err != nil {
					return c, fmt.Errorf("exception %q: %w", date, err)
				}
				c.Exceptions[date] = d
			}
		case "filters", "dateTimeClass":
			return c, fmt.Errorf("%w: use Config.Filters and Config.Now instead of %s", ErrInvalidDefinition, key)
		default:
			d, err := parseDayJSON(value, merge, ignoreData)
			if err != nil {
				return c, fmt.Errorf("%s: %w", key, err)
			}
			c.Week[key] = d
		}
	}
	return c, nil
}

func loadLocation(name string) (*time.Location, error) {
	if len(name) == 6 && (name[0] == '+' || name[0] == '-') {
		clock, err := ParseTime(name[1:])
		if err != nil || clock.Hours() == 24 {
			return nil, fmt.Errorf("%w: timezone %q", ErrInvalidDefinition, name)
		}
		offset := int(clock.clock / time.Second)
		if name[0] == '-' {
			offset = -offset
		}
		return time.FixedZone(name, offset), nil
	}
	loc, err := time.LoadLocation(name)
	if err != nil {
		return nil, fmt.Errorf("%w: timezone %q: %v", ErrInvalidDefinition, name, err)
	}
	return loc, nil
}

func parseDayJSON(raw json.RawMessage, merge, ignoreData bool) (Day, error) {
	var list []json.RawMessage
	var data any
	if len(raw) > 0 && raw[0] == '{' {
		var object struct {
			Hours json.RawMessage `json:"hours"`
			Data  any             `json:"data"`
		}
		if err := json.Unmarshal(raw, &object); err != nil {
			return Day{}, fmt.Errorf("%w: day", ErrInvalidDefinition)
		}
		raw = object.Hours
		data = object.Data
		if len(raw) == 0 {
			raw = json.RawMessage("[]")
		}
	}
	if err := json.Unmarshal(raw, &list); err != nil || string(raw) == "null" {
		return Day{}, fmt.Errorf("%w: hours must be an array", ErrInvalidDefinition)
	}
	ranges := make([]TimeRange, 0, len(list))
	for _, item := range list {
		var hours string
		var metadata any
		if err := json.Unmarshal(item, &hours); err != nil || string(item) == "null" {
			var object struct {
				Hours string `json:"hours"`
				Data  any    `json:"data"`
			}
			if len(item) > 0 && item[0] == '[' {
				var pair []json.RawMessage
				if err := json.Unmarshal(item, &pair); err != nil || len(pair) == 0 || len(pair) > 2 {
					return Day{}, ErrInvalidRange
				}
				if err := json.Unmarshal(pair[0], &hours); err != nil {
					return Day{}, ErrInvalidRange
				}
				if len(pair) == 2 {
					if err := json.Unmarshal(pair[1], &metadata); err != nil {
						return Day{}, err
					}
				}
			} else {
				if err := json.Unmarshal(item, &object); err != nil {
					return Day{}, ErrInvalidRange
				}
				hours, metadata = object.Hours, object.Data
			}
		}
		r, err := ParseRange(hours)
		if err != nil {
			return Day{}, err
		}
		ranges = append(ranges, r.WithData(metadata))
	}
	if merge {
		ranges = MergeRanges(ranges, ignoreData)
	}
	d, err := NewDay(ranges...)
	return d.WithData(data), err
}

// MergeRanges merges touching or overlapping ranges, without modifying the input.
// Metadata from the last merged range wins when ignoreData is true.
func MergeRanges(ranges []TimeRange, ignoreData bool) []TimeRange {
	ranges = slices.Clone(ranges)
	slices.SortStableFunc(ranges, func(a, b TimeRange) int { return a.start.Compare(b.start) })
	var merged []TimeRange
	for _, r := range ranges {
		for i := 0; i < len(merged); {
			p := merged[i]
			pEnd, rEnd := p.end.clock, r.end.clock
			if p.OverflowsNextDay() {
				pEnd += 24 * time.Hour
			}
			if r.OverflowsNextDay() {
				rEnd += 24 * time.Hour
			}
			if (ignoreData || reflect.DeepEqual(p.data, r.data)) && p.start.clock <= rEnd && r.start.clock <= pEnd {
				if p.start.clock < r.start.clock {
					r.start = p.start
				}
				if pEnd > rEnd {
					r.end = p.end
				}
				merged = slices.Delete(merged, i, i+1)
				i = 0
			} else {
				i++
			}
		}
		merged = append(merged, r)
	}
	slices.SortStableFunc(merged, func(a, b TimeRange) int { return a.start.Compare(b.start) })
	return merged
}

// Specification is the JSON representation of schema.org opening hours.
// DayOfWeek accepts a string or []string when constructing specifications in Go.
type Specification struct {
	Type         string  `json:"@type,omitempty"`
	DayOfWeek    any     `json:"dayOfWeek,omitempty"`
	Opens        *string `json:"opens"`
	Closes       *string `json:"closes"`
	ValidFrom    string  `json:"validFrom,omitempty"`
	ValidThrough string  `json:"validThrough,omitempty"`
}

// ParseStructuredData reads an array of schema.org specifications.
func ParseStructuredData(data []byte, configure ...func(*Config)) (*OpeningHours, error) {
	var items []Specification
	if err := json.Unmarshal(data, &items); err != nil || items == nil {
		return nil, fmt.Errorf("%w: expected array", ErrInvalidSpecification)
	}
	week := map[string][]string{}
	exceptions := map[string][]string{}
	for i, item := range items {
		if err := appendSpecification(item, week, exceptions); err != nil {
			return nil, fmt.Errorf("%w: item %d: %w", ErrInvalidSpecification, i, err)
		}
	}
	c := Config{Week: map[string]Day{}, Exceptions: map[string]Day{}, Overflow: true}
	for key, values := range week {
		d, err := ParseDay(values...)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidSpecification, err)
		}
		c.Week[key] = d
	}
	for key, values := range exceptions {
		d, err := ParseDay(values...)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrInvalidSpecification, err)
		}
		c.Exceptions[key] = d
	}
	for _, apply := range configure {
		apply(&c)
	}
	h, err := New(c)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrInvalidSpecification, err)
	}
	return h, nil
}

func appendSpecification(item Specification, week, exceptions map[string][]string) error {
	var hours string
	if (item.Opens == nil) != (item.Closes == nil) {
		return fmt.Errorf("opens and closes must both be null or strings")
	}
	if item.Opens != nil {
		parse := func(s string) (string, error) {
			if len(s) == 8 && s[5] == ':' && s[6] >= '0' && s[6] <= '9' && s[7] >= '0' && s[7] <= '9' {
				s = s[:5]
			}
			_, err := ParseTime(s)
			return s, err
		}
		opens, err := parse(*item.Opens)
		if err != nil {
			return err
		}
		closes, err := parse(*item.Closes)
		if err != nil {
			return err
		}
		if opens != "00:00" || closes != "00:00" {
			if closes == "23:59" {
				closes = "24:00"
			}
			hours = opens + "-" + closes
		}
	}
	appendHours := func(target map[string][]string, key string) {
		if _, ok := target[key]; !ok {
			target[key] = []string{}
		}
		if hours != "" {
			target[key] = append(target[key], hours)
		}
	}
	if item.DayOfWeek != nil {
		var days []string
		switch v := item.DayOfWeek.(type) {
		case string:
			days = []string{v}
		case []any:
			for _, v := range v {
				s, ok := v.(string)
				if !ok {
					return ErrInvalidDay
				}
				days = append(days, s)
			}
		default:
			return ErrInvalidDay
		}
		for _, day := range days {
			d, err := parseWeekday(strings.TrimPrefix(day, "https://schema.org/"))
			if err != nil {
				return err
			}
			appendHours(week, strings.ToLower(d.String()))
		}
		return nil
	}
	if item.ValidFrom == "" || item.ValidThrough == "" {
		return fmt.Errorf("missing dayOfWeek or validity dates")
	}
	dates, err := expandDates(item.ValidFrom + " to " + item.ValidThrough)
	if err != nil {
		return err
	}
	for _, date := range dates {
		appendHours(exceptions, date)
	}
	return nil
}

// AsStructuredData exports weekly ranges and exceptions. It does not export
// metadata or executable filters. Formatting uses the epoch date, as PHP does.
func (h *OpeningHours) AsStructuredData() []Specification {
	return h.AsStructuredDataFormatted("15:04", nil)
}
func (h *OpeningHours) AsStructuredDataFormatted(layout string, location *time.Location) []Specification {
	out := []Specification{}
	makeItem := func(r TimeRange) Specification {
		a, b := r.start.Format(layout, location), r.end.Format(layout, location)
		return Specification{Type: "OpeningHoursSpecification", Opens: &a, Closes: &b}
	}
	for _, day := range weekdays {
		for _, r := range h.week[day].ranges {
			item := makeItem(r)
			item.DayOfWeek = day.String()
			out = append(out, item)
		}
	}
	for _, date := range slices.Sorted(maps.Keys(h.exceptions)) {
		d := h.exceptions[date]
		ranges := d.ranges
		if d.IsEmpty() {
			ranges = []TimeRange{{}}
		}
		for _, r := range ranges {
			item := makeItem(r)
			item.ValidFrom, item.ValidThrough = date, date
			out = append(out, item)
		}
	}
	return out
}
