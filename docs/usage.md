---
title: Usage
weight: 3
---

The package is used through `OpeningHours`. There are also three value types used throughout, `Time`, which represents a single time, `TimeRange`, which represents a period with a start and an end, and `Day`, which represents a set of ranges that cannot overlap.

Examples use these imports. Query functions take an already configured schedule:

```go
import (
	"encoding/json"
	"fmt"
	"time"

	openinghours "github.com/spatie/opening-hours-go"
)
```

## OpeningHours

### ParseJSON and New

`ParseJSON` fills a set of opening hours from a JSON definition. Not all days are mandatory. A missing day is closed.

```go
func regularHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSON([]byte(`{
    "monday": ["09:00-12:00", "13:00-18:00"],
    "exceptions": {
        "2016-12-25": [],
        "01-01": [],
        "12-25": ["09:00-12:00"]
    }
}`))
}
```

`New` takes a typed `Config`. `ParseDay` parses daily hours, and the zero `Day` is closed all day:

```go
func typedHours() (*openinghours.OpeningHours, error) {
	monday, err := openinghours.ParseDay("09:00-12:00", "13:00-18:00")
	if err != nil {
		return nil, err
	}
	return openinghours.New(openinghours.Config{
		Week:       map[string]openinghours.Day{"monday": monday},
		Exceptions: map[string]openinghours.Day{"12-25": {}},
	})
}
```

### Timezones

If no timezone is specified, opening hours assumes you pass dates in the timezone matching your schedule. A `time.Time` carrying an IANA `Location` retains its DST rules across searches.

If you specify a business timezone, passed dates are converted to it before querying. Returned dates are converted back to the input's location. Alternatively, specify both input and output timezone:

```go
func zonedHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSON([]byte(`{
    "monday": ["09:00-12:00", "13:00-18:00"],
    "timezone": {"input": "America/New_York", "output": "Europe/Oslo"}
}`))
}
```

The `timezone` property also accepts a single IANA name or a fixed offset such as `-05:00`. With typed configuration, use `Config.Timezone` and `Config.OutputTimezone`, both `*time.Location`. Nil means no conversion.

Go's `time.Date` decides how skipped or repeated local times are resolved. Pass an explicit instant when a particular occurrence matters.

### ParseJSONAndMerge

For safety's sake, creating a day with overlapping ranges returns `ErrOverlap`. Explicitly merge them when needed:

```go
func mergedHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSONAndMerge([]byte(`{
    "monday": ["08:00-11:00", "10:00-12:00"]
}`), true)
}

// Monday becomes 08:00-12:00.
```

Use `MergeRanges(ranges, ignoreData)` to merge a typed slice. Set `ignoreData` to `false` to merge only ranges with matching metadata.

### Overnight hours

On construction, set a flag for overflowing times across days. For example, a nightclub opens until 3am on Friday and Saturday:

```go
func overnightHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSON([]byte(`{
    "overflow": true,
    "friday": ["20:00-03:00"],
    "saturday": ["20:00-03:00"]
}`))
}
```

This allows `IsOpenAt` to look at the previous day's data. In typed configuration, use `Config.Overflow`.

You can also split a night into `22:00-24:00` followed by `00:00-07:00` on the next day. A range ending at `24:00` closes at midnight on the following date.

### Data

You can add data in definitions then retrieve them. JSON metadata can be strings, numbers, objects or arrays:

```go
func showMetadata() error {
	hours, err := openinghours.ParseJSON([]byte(`{
    "monday": {
        "hours": ["09:00-12:00", "13:00-18:00"],
        "data": "Typical Monday"
    },
    "tuesday": [
        "09:00-12:00",
        {"hours": "19:00-21:00", "data": "Extra on Tuesday evening"}
    ],
    "exceptions": {"2016-12-25": {"hours": [], "data": "Closed for Christmas"}}
}`))
	if err != nil {
		return err
	}
	monday, err := hours.ForDay(time.Monday)
	if err != nil {
		return err
	}
	fmt.Println(monday.Data()) // Typical Monday
	return nil
}
```

Use `Config.Data`, `Day.WithData`, `TimeRange.WithData` or `Time.WithData` to attach any Go value, including application structs. `Data()` returns it. `NewDay` accepts typed ranges with their metadata. JSON range definitions also accept `["09:00-12:00", "metadata"]` pairs.

### Day and date ranges

You can use the separator `to` to specify multiple days at once, for the week or for exceptions:

```go
func holidayHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSON([]byte(`{
    "monday to friday": ["09:00-19:00"],
    "saturday to sunday": [],
    "exceptions": {
        "12-24 to 12-26": {"hours": [], "data": "Holidays"},
        "2024-06-25 to 2024-07-01": {"hours": [], "data": "Closed for works"}
    }
}`))
}
```

Date ranges are inclusive and cannot be reversed. Split recurring year-end holidays into two ranges.

### Filters

A filter takes a date and returns settings for that date. The first filter returning true has precedence over later filters and all exceptions. Returning false means it does not apply. Returning `Day{}, true` closes the entire day.

```go
func filteredHours() (*openinghours.OpeningHours, error) {
	return openinghours.ParseJSON([]byte(`{"monday": ["09:00-12:00"]}`),
		func(config *openinghours.Config) {
			config.Filters = []openinghours.DateFilter{
				func(date time.Time) (openinghours.Day, bool) {
					if date.Month() == time.December && date.Day() == 25 {
						return openinghours.Day{}.WithData("Christmas"), true
					}
					return openinghours.Day{}, false
				},
			}
		},
	)
}
```

Filters run for every date lookup and are not cached. Too many filters or slow work inside them can have a significant performance cost.

`ParseJSON`, `ParseJSONAndMerge` and `ParseStructuredData` accept optional `func(*Config)` callbacks, as above. Use them to configure filters that cannot be expressed in JSON.

### ForWeek

Returns a map of `Day` values for a regular week, keyed by `time.Weekday`.

### ForWeekCombined

Returns an ordered slice of `WeekGroup` values, grouping days with the same working hours.

### ForWeekConsecutiveDays

Groups adjacent days with the same hours. Consecutive days are considered from Monday to Sunday without looping.

### ForDay

Returns the regular opening hours for a weekday, for example `ForDay(time.Monday)`.

### ForDate

Returns the opening hours for a specific date. It checks filters and exceptions before using the regular schedule.

### Exceptions

Returns a map of all exceptions, keyed by date.

### IsOpenOn

Checks if the business is open on a day in the regular schedule, for example `IsOpenOn("saturday")`. A date such as `"2020-09-03"` includes exceptions. If the year is omitted, the current year is used.

### IsClosedOn

Checks if the business is closed on a day in the regular schedule or on a specific date.

### IsOpenAt

Checks if the business is open on a specific date and time. Opening times are included, closing times are excluded.

### IsClosedAt

Checks if the business is closed on a specific date and time.

### IsOpen

Checks if the business is open right now. Use `Config.Now` to supply your own clock.

### IsClosed

Checks if the business is closed right now.

### IsAlwaysOpen

Checks if the business is always open. Returns false when filters are present.

### IsAlwaysClosed

Checks if the business is always closed. Returns false when filters are present. If an empty schedule is not valid in your domain, use this method to show an error.

### NextOpen

Returns the next opening date and time from a given date and time:

```go
func showNextOpening(hours *openinghours.OpeningHours) error {
	date := time.Date(2016, 12, 24, 11, 0, 0, 0, time.UTC)
	next, err := hours.NextOpen(date)
	if err != nil {
		return err
	}
	fmt.Println(next.Format("2006-01-02 15:04"))
	return nil
}
```

The default search limit is 8 days, or 366 when exceptions are present. Set `Config.DayLimit` to change it. If no opening or closing is found, the methods return `ErrMaximumLimit`.

`NextOpen`, `NextClose`, `PreviousOpen` and `PreviousClose` accept `SearchOptions`. `SearchUntil` returns an error if the search passes the limit. `Cap` returns the cap instead:

```go
func cappedOpening(hours *openinghours.OpeningHours, date time.Time) (time.Time, error) {
	cap := date.Add(30 * time.Minute)
	return hours.NextOpen(date, openinghours.SearchOptions{Cap: cap})
}
```

### NextClose

Returns the next closing date and time from a given date and time.

### PreviousOpen

Returns the previous opening date and time from a given date and time.

### PreviousClose

Returns the previous closing date and time from a given date and time.

### OpenDuration

Returns the difference in open time between two dates as a `time.Duration`. Use `.Hours()`, `.Minutes()` or `.Seconds()` for the values returned by PHP's `diffInOpen*` methods.

```go
func showOpenDuration(hours *openinghours.OpeningHours) error {
	start := time.Date(2016, 12, 24, 11, 0, 0, 0, time.UTC)
	end := time.Date(2016, 12, 24, 16, 34, 25, 0, time.UTC)
	open, err := hours.OpenDuration(start, end)
	if err != nil {
		return err
	}
	fmt.Println(open.Hours())
	return nil
}
```

### ClosedDuration

Returns the difference in closed time between two dates as a `time.Duration`. Use `.Hours()`, `.Minutes()` or `.Seconds()` for the values returned by PHP's `diffInClosed*` methods.

### CurrentOpenRange

Returns `(DateTimeRange, true)` if there is a matching range, or false when there is none. `Start` and `End` are `time.Time` values with calendar dates and the configured output location.

The opening date can be yesterday for an overnight range, and the closing date can be tomorrow.

### CurrentOpenRangeStart

Returns the start of the current open range as `(time.Time, bool)`.

### CurrentOpenRangeEnd

Returns the end of the current open range as `(time.Time, bool)`.

### ParseStructuredData

`ParseStructuredData` fills the set from a schema.org `OpeningHoursSpecification` JSON array. `dayOfWeek` supports a single name, an array of names, or schema.org URLs:

```go
func structuredHours() ([]byte, error) {
	hours, err := openinghours.ParseStructuredData([]byte(`[
    {
        "@type": "OpeningHoursSpecification",
        "opens": "08:00", "closes": "12:00",
        "dayOfWeek": ["https://schema.org/Monday", "Tuesday"]
    },
    {
        "@type": "OpeningHoursSpecification",
        "opens": "00:00", "closes": "00:00",
        "validFrom": "2023-12-25", "validThrough": "2023-12-25"
    }
]`))
	if err != nil {
		return nil, err
	}
	return json.Marshal(hours.AsStructuredData())
}
```

`00:00-00:00` means closed all day. `PublicHolidays` is not supported.

### AsStructuredData

Returns a slice of schema.org `Specification` values, ready for `json.Marshal`.

Use `AsStructuredDataFormatted("15:04:05Z07:00", location)` to customize the time format and timezone.

## Day

`Day` replaces PHP's `OpeningHoursForDay`. It is read-only. `ParseDay` parses strings and `NewDay` validates typed ranges. `Ranges()` returns a copy, `Len()` counts ranges and `IsEmpty()` checks for a closed day. `String()` joins ranges with commas.

`IsOpenAt`, `IsOpenAtNight`, `ForTime` and `ForNightTime` query the opening-day and next-morning portions. Day-level `NextOpen`, `NextClose`, `PreviousOpen` and `PreviousClose` return `(Time, bool)` and do not search other dates. Iterate over `Ranges()` when you need a range rather than a boundary.

## TimeRange

`ParseRange("09:00-12:00")` describes a period with a start and end. `Start()`, `End()`, `Data()`, `WithData()`, `String()` and `Format(layout, separator, location)` expose its values. `OverflowsNextDay()` checks whether the end precedes the start. `Contains` checks the opening-day portion and `ContainsNight` checks the following morning.

Unlike PHP's directional endpoint check, `Overlaps` is symmetric and excludes touching endpoints. Surrounding ranges are detected in either direction. Validation compares overnight intervals on their opening date. Ranges on different days may overlap when overflow is enabled.

## Time

`ParseTime("09:00")` accepts exactly `HH:MM`, including `24:00` but not `24:01`. `ParsePreciseTime` accepts seconds and fractional seconds. `TimeFromDateTime` retains the local clock's nanoseconds. These share one Go type rather than PHP's separate `PreciseTime` subclass.

`Hours()`, `Minutes()`, `Compare(other)`, `Diff(other)`, `Data()` and `WithData()` support clock operations. `Diff` returns the signed duration from this time to the other. `OnDate(date)` applies the wall time to a calendar date. `Format(layout, location)` uses Go layouts, with a leading `15:04` preserving `24:00`. `String()` always returns `HH:MM`.

## Adapters

The PHP Carbon and OpenStreetMap adapters are not included. Convert those formats to `Config` or schema.org JSON in your application.
