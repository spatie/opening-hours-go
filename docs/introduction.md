---
title: Introduction
weight: 1
---

With `opening-hours-go` you create a schedule that describes a business' opening hours, which you can query for open or closed on days or specific dates, or use to present the times per day.

A set of opening hours is created by passing in a regular schedule and a list of exceptions.

```go
func showStatus() error {
	hours, err := openinghours.ParseJSON([]byte(`{
    "monday":    ["09:00-12:00", "13:00-18:00"],
    "tuesday":   ["09:00-12:00", "13:00-18:00"],
    "wednesday": ["09:00-12:00"],
    "thursday":  ["09:00-12:00", "13:00-18:00"],
    "friday":    ["09:00-12:00", "13:00-20:00"],
    "saturday":  ["09:00-12:00", "13:00-16:00"],
    "sunday":    [],
    "exceptions": {
        "2016-11-11": ["09:00-12:00"],
        "2016-12-25": [],
        "01-01": [],
        "12-25": ["09:00-12:00"]
    }
}`))
	if err != nil {
		return err
	}

	now := time.Now()
	if current, ok := hours.CurrentOpenRange(now); ok {
		fmt.Println("It's open since", current.Start.Format("Monday 15:04"))
		fmt.Println("It will close at", current.End.Format("Monday 15:04"))
	} else {
		next, err := hours.NextOpen(now)
		if err != nil {
			return err
		}
		fmt.Println("It will re-open at", next.Format("Monday 15:04"))
	}
	return nil
}
```

The full-date Christmas exception takes precedence over the recurring one. Filters take precedence over both.

The package uses `time.Time`, `time.Location` and `time.Duration` rather than PHP date classes. You can also build typed schedules with `New(Config)`. Date filters are Go functions and metadata can be any Go value.

Start with [installation and setup](installation-and-setup), then read [usage](usage). The PHP package keeps its documentation in its README. These pages follow its introduction, installation, usage and value-object sections, with Go examples and explicit behavior differences.
