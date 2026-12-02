package openinghours

import (
	"fmt"
	"time"
)

// SearchOptions limits a boundary search. Zero times mean no limit.
// Cap returns a fallback instant. SearchUntil returns ErrSearchLimit instead.
type SearchOptions struct{ SearchUntil, Cap time.Time }

func (h *OpeningHours) NextOpen(t time.Time, options ...SearchOptions) (time.Time, error) {
	return h.search(t, true, true, firstOptions(options))
}
func (h *OpeningHours) NextClose(t time.Time, options ...SearchOptions) (time.Time, error) {
	return h.search(t, false, true, firstOptions(options))
}
func (h *OpeningHours) PreviousOpen(t time.Time, options ...SearchOptions) (time.Time, error) {
	return h.search(t, true, false, firstOptions(options))
}
func (h *OpeningHours) PreviousClose(t time.Time, options ...SearchOptions) (time.Time, error) {
	return h.search(t, false, false, firstOptions(options))
}

func firstOptions(options []SearchOptions) SearchOptions {
	if len(options) > 0 {
		return options[0]
	}
	return SearchOptions{}
}
func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func (h *OpeningHours) search(input time.Time, opening, forward bool, options SearchOptions) (time.Time, error) {
	local := h.local(input)
	if forward && !opening {
		if r, ok := h.CurrentOpenRange(input); ok && TimeFromDateTime(h.local(r.End)).clock != 0 {
			return h.searchResult(r.End, input, forward, options)
		}
	}
	hours := h.ForDate(local)
	var boundary Time
	var found bool
	if !opening && h.overflow {
		previous := h.ForDate(local.AddDate(0, 0, -1))
		if previous.IsOpenAtNight(TimeFromDateTime(local)) {
			boundary, found = previous.boundary(TimeFromDateTime(local), false, forward)
		}
	}
	if !found {
		boundary, found = hours.boundary(TimeFromDateTime(local), opening, forward)
	}
	if forward && !opening && found && boundary.Hours() < 24 {
		move := boundary.clock < TimeFromDateTime(local).clock
		if !move && h.IsClosedAt(local) {
			next, err := h.NextOpen(local)
			if err != nil {
				return time.Time{}, err
			}
			move = TimeFromDateTime(h.local(next)).clock > boundary.clock
		}
		if move {
			local = local.AddDate(0, 0, 1)
		}
	}
	for tries := 0; !found || forward && boundary.Hours() >= 24 || !forward && boundary.clock == 0; tries++ {
		if tries >= h.dayLimit {
			return time.Time{}, fmt.Errorf("%w: %d days", ErrMaximumLimit, h.dayLimit)
		}
		if forward {
			local = midnight(local).AddDate(0, 0, 1)
			if h.IsOpenAt(local) == opening && hours.openAtEnd() != opening {
				return h.searchResult(local, input, forward, options)
			}
		} else {
			mid := midnight(local)
			local = mid.Add(-time.Second)
			hours = h.ForDate(local)
			if h.IsOpenAt(mid) == opening && hours.openAtEnd() != opening {
				return h.searchResult(mid, input, forward, options)
			}
		}
		if !options.Cap.IsZero() && crossed(local, options.Cap, forward) {
			return h.output(options.Cap, input), nil
		}
		if !options.SearchUntil.IsZero() && crossed(local, options.SearchUntil, forward) {
			return time.Time{}, ErrSearchLimit
		}
		hours = h.ForDate(local)
		boundary, found = hours.boundary(TimeFromDateTime(local), opening, forward)
	}
	if forward && opening && TimeFromDateTime(local).clock == 0 && h.IsOpenAt(local.Add(-time.Second)) {
		return h.search(local.Add(time.Second).In(input.Location()), opening, forward, options)
	}
	return h.searchResult(boundary.OnDate(local), input, forward, options)
}

func crossed(t, limit time.Time, forward bool) bool {
	if forward {
		return t.After(limit)
	}
	return t.Before(limit)
}
func (h *OpeningHours) searchResult(result, input time.Time, forward bool, options SearchOptions) (time.Time, error) {
	if !options.Cap.IsZero() && crossed(result, options.Cap, forward) {
		return h.output(options.Cap, input), nil
	}
	if !options.SearchUntil.IsZero() && crossed(result, options.SearchUntil, forward) {
		return time.Time{}, ErrSearchLimit
	}
	return h.output(result, input), nil
}

// OpenDuration returns signed elapsed open time, retaining nanosecond precision.
// Reversing the endpoints reverses the sign. Searches use the configured day limit.
func (h *OpeningHours) OpenDuration(start, end time.Time) (time.Duration, error) {
	if end.Before(start) {
		d, err := h.OpenDuration(end.In(start.Location()), start)
		return -d, err
	}
	var elapsed time.Duration
	for current := start; current.Before(end); {
		var next time.Time
		var err error
		open := h.IsOpenAt(current)
		if open {
			next, err = h.NextClose(current, SearchOptions{Cap: end})
		} else {
			next, err = h.NextOpen(current, SearchOptions{Cap: end})
		}
		if err != nil {
			return 0, err
		}
		if !next.After(current) {
			return 0, fmt.Errorf("%w: non-advancing boundary", ErrInvalidRange)
		}
		if open {
			elapsed += next.Sub(current)
		}
		current = next.In(start.Location())
	}
	return elapsed, nil
}
func (h *OpeningHours) ClosedDuration(start, end time.Time) (time.Duration, error) {
	open, err := h.OpenDuration(start, end)
	return end.Sub(start) - open, err
}
