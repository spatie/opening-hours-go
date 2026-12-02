package openinghours_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"sync"
	"testing"
	"time"
	_ "time/tzdata"

	oh "github.com/spatie/opening-hours-go"
)

func instant(s string) time.Time {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		panic(err)
	}
	return t
}
func schedule(t *testing.T, s string) *oh.OpeningHours {
	t.Helper()
	h, err := oh.ParseJSON([]byte(s))
	if err != nil {
		t.Fatal(err)
	}
	return h
}
func day(t *testing.T, ranges ...string) oh.Day {
	t.Helper()
	d, err := oh.ParseDay(ranges...)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// These fixtures were generated from PHP afc0eec and retained by the Rust port.
func TestPHPParity(t *testing.T) {
	data, err := os.ReadFile("testdata/php-parity.json")
	if err != nil {
		t.Fatal(err)
	}
	var fixture struct {
		Groups []struct {
			Definition json.RawMessage
			Cases      [][]json.RawMessage
		}
	}
	if err := json.Unmarshal(data, &fixture); err != nil {
		t.Fatal(err)
	}
	count := 0
	for gi, group := range fixture.Groups {
		h, err := oh.ParseJSON(group.Definition)
		if err != nil {
			t.Fatalf("group %d: %v", gi, err)
		}
		for ci, c := range group.Cases {
			var date, hours string
			var open bool
			if err := json.Unmarshal(c[0], &date); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(c[1], &open); err != nil {
				t.Fatal(err)
			}
			if err := json.Unmarshal(c[2], &hours); err != nil {
				t.Fatal(err)
			}
			at := instant(date)
			if got := h.IsOpenAt(at); got != open {
				t.Errorf("group %d case %d open=%t want %t", gi, ci, got, open)
			}
			if got := h.ForDate(at).String(); got != hours {
				t.Errorf("group %d case %d hours=%s want %s", gi, ci, got, hours)
			}
			for bi, search := range []func(time.Time, ...oh.SearchOptions) (time.Time, error){h.NextOpen, h.NextClose, h.PreviousOpen, h.PreviousClose} {
				var expected *string
				if err := json.Unmarshal(c[bi+3], &expected); err != nil {
					t.Fatal(err)
				}
				got, err := search(at)
				if expected == nil {
					if !errors.Is(err, oh.ErrMaximumLimit) {
						t.Errorf("group %d case %d boundary %d = %v %v, want maximum limit", gi, ci, bi, got, err)
					}
				} else if err != nil || !got.Equal(instant(*expected)) {
					t.Errorf("group %d case %d boundary %d = %v %v want %s", gi, ci, bi, got, err, *expected)
				}
			}
			count++
		}
	}
	t.Logf("matched %d PHP cases across %d schedules", count, len(fixture.Groups))
}

func TestFiltersMetadataAndOwnership(t *testing.T) {
	regular := day(t, "09:00-12:00").WithData("regular")
	r, err := oh.ParseRange("15:00-17:00")
	if err != nil {
		t.Fatal(err)
	}
	r = r.WithData(struct{ Room string }{"upstairs"})
	custom, err := oh.NewDay(r)
	if err != nil {
		t.Fatal(err)
	}
	custom = custom.WithData("custom")
	week := map[string]oh.Day{"monday to friday": regular}
	c := oh.Config{Week: week, Exceptions: map[string]oh.Day{"12-25": {}, "2024-12-25": regular}, Filters: []oh.DateFilter{
		func(date time.Time) (oh.Day, bool) { return custom, date.Day() == 25 },
		func(time.Time) (oh.Day, bool) { return oh.Day{}, true },
	}, Now: func() time.Time { return instant("2024-12-25T16:00:00Z") }, Data: "business"}
	h, err := oh.New(c)
	if err != nil {
		t.Fatal(err)
	}
	week["monday to friday"] = oh.Day{}
	c.Filters[0] = nil
	if !h.IsOpen() || h.IsClosed() || h.Data() != "business" || h.ForDate(c.Now()).Data() != "custom" {
		t.Fatal("custom filters, clock or metadata not applied")
	}
	if got := h.ForDate(c.Now()).Ranges()[0].Data(); !reflect.DeepEqual(got, struct{ Room string }{"upstairs"}) {
		t.Fatal(got)
	}
	copy := h.ForDate(c.Now()).Ranges()
	copy[0] = oh.TimeRange{}
	if h.ForDate(c.Now()).String() != "15:00-17:00" {
		t.Fatal("ranges alias internal storage")
	}
	exceptions := h.Exceptions()
	delete(exceptions, "12-25")
	if len(h.Exceptions()) != 2 {
		t.Fatal("exceptions alias internal storage")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 50 {
				h.IsOpenAt(c.Now())
				h.ForWeekCombined()
			}
		})
	}
	wg.Wait()
	h, err = oh.New(oh.Config{Week: map[string]oh.Day{"monday to sunday": regular}, Exceptions: c.Exceptions})
	if err != nil {
		t.Fatal(err)
	}
	if got := h.ForDate(c.Now()).String(); got != "09:00-12:00" {
		t.Fatal("full-date exception must precede recurring", got)
	}
}

func TestTimeAndRanges(t *testing.T) {
	for _, s := range []string{"9:00", "24:01", "09:60", "aa:00", "09:00:00", " 09:00"} {
		if _, err := oh.ParseTime(s); !errors.Is(err, oh.ErrInvalidTime) {
			t.Errorf("%q: %v", s, err)
		}
	}
	end, err := oh.ParseTime("24:00")
	if err != nil {
		t.Fatal(err)
	}
	if got := end.OnDate(instant("2024-05-01T11:00:00Z")); !got.Equal(instant("2024-05-02T00:00:00Z")) {
		t.Fatal(got)
	}
	if got := end.Format("15:04:05Z07:00", time.UTC); got != "24:00:00Z" {
		t.Fatal(got)
	}
	r, err := oh.ParseRange("09:00-12:00")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		at   string
		want bool
	}{{"08:59:59.999999999", false}, {"09:00:00", true}, {"11:59:59.999999999", true}, {"12:00:00", false}} {
		at, err := oh.ParsePreciseTime(tc.at)
		if err != nil {
			t.Fatal(err)
		}
		if r.Contains(at) != tc.want {
			t.Fatal(tc)
		}
	}
	if _, err := oh.ParseDay("10:00-11:00", "09:00-12:00"); !errors.Is(err, oh.ErrOverlap) {
		t.Fatal(err)
	}
	if _, err := oh.ParseDay("09:00-12:00", "12:00-17:00"); err != nil {
		t.Fatal(err)
	}
	merged, err := oh.ParseJSONAndMerge([]byte(`{"monday":{"hours":["10:00-11:00","09:00-12:00","12:00-17:00"],"data":"day"}}`), true)
	if err != nil {
		t.Fatal(err)
	}
	d, err := merged.ForDay(time.Monday)
	if err != nil || d.String() != "09:00-17:00" || d.Data() != "day" {
		t.Fatal(d, err)
	}
	data := []byte(`{"monday":[{"hours":"09:00-12:00","data":"a"},{"hours":"11:00-13:00","data":"b"}]}`)
	if _, err := oh.ParseJSONAndMerge(data, false); !errors.Is(err, oh.ErrOverlap) {
		t.Fatal(err)
	}
	if _, err := oh.ParseJSONAndMerge(data, true); err != nil {
		t.Fatal(err)
	}
}

func TestDatesGroupingAndValidation(t *testing.T) {
	h := schedule(t, `{"monday to tuesday":["09:00-12:00"],"thursday":["09:00-12:00"],"exceptions":{"02-28-03-01":[],"2024-12-24 to 2024-12-26":[]}}`)
	if len(h.Exceptions()) != 6 || h.DayLimit() != 366 || len(h.ForWeekCombined()) != 2 || len(h.ForWeekConsecutiveDays()) != 4 {
		t.Fatal("date expansion or week grouping")
	}
	for _, s := range []string{
		`{"exceptions":{"12-25x12-26":[]}}`, `{"exceptions":{"02-30":[]}}`, `{"exceptions":{"2024-02-29 to 2024-02-28":[]}}`,
		`{"monday to friday":[],"Tuesday":[]}`, `{"exceptions":{"12-24 to 12-26":[],"12-25":[]}}`,
		`{"monday":null}`, `{"overflow":"yes"}`, `{"timezone":"Not/AZone"}`, `{"bogus":[]}`, `null`, `["09:00-12:00"]`,
	} {
		if _, err := oh.ParseJSON([]byte(s)); err == nil {
			t.Errorf("accepted %s", s)
		}
	}
	closed := schedule(t, `{}`)
	if !closed.IsAlwaysClosed() || len(closed.RegularClosingDaysISO()) != 7 {
		t.Fatal("empty schedule")
	}
	always := schedule(t, `{"monday to sunday":["00:00-24:00"]}`)
	if !always.IsAlwaysOpen() {
		t.Fatal("always open")
	}
	for _, h := range []*oh.OpeningHours{closed, always} {
		if _, err := h.NextOpen(instant("2024-12-01T10:00:00Z")); !errors.Is(err, oh.ErrMaximumLimit) {
			t.Fatal(err)
		}
	}
}

func TestSearchLimitsAndDurations(t *testing.T) {
	h := schedule(t, `{"monday to saturday":["09:00-12:00","13:00-16:00"]}`)
	at := instant("2016-12-24T11:00:00Z")
	end := instant("2016-12-24T16:34:25Z")
	open, err := h.OpenDuration(at, end)
	if err != nil || open != 4*time.Hour {
		t.Fatal(open, err)
	}
	closed, err := h.ClosedDuration(at, end)
	if err != nil || closed != time.Hour+34*time.Minute+25*time.Second {
		t.Fatal(closed, err)
	}
	reverse, err := h.OpenDuration(end, at)
	if err != nil || reverse != -4*time.Hour {
		t.Fatal(reverse, err)
	}
	limit := at.Add(30 * time.Minute)
	if _, err := h.NextClose(at, oh.SearchOptions{SearchUntil: limit}); !errors.Is(err, oh.ErrSearchLimit) {
		t.Fatal(err)
	}
	got, err := h.NextClose(at, oh.SearchOptions{Cap: limit})
	if err != nil || !got.Equal(limit) {
		t.Fatal(got, err)
	}
	if _, err := h.PreviousOpen(at, oh.SearchOptions{SearchUntil: at.Add(-2 * time.Hour)}); err != nil {
		t.Fatal("boundary at limit is valid", err)
	}
	for _, tc := range []struct {
		json, start, end string
		want             time.Duration
	}{
		{`{"monday to sunday":["00:00-24:00"]}`, "2024-03-25T00:00:00Z", "2024-03-25T00:00:00.000000017Z", 17},
		{`{}`, "2024-03-25T00:00:00Z", "2024-03-26T00:00:00Z", 0},
	} {
		got, err := schedule(t, tc.json).OpenDuration(instant(tc.start), instant(tc.end))
		if err != nil || got != tc.want {
			t.Fatal(got, err)
		}
	}
}

func TestTimezoneAndOvernight(t *testing.T) {
	h := schedule(t, `{"overflow":true,"friday":["20:00-03:00"],"timezone":{"input":"Europe/Brussels","output":"America/New_York"}}`)
	at := instant("2024-11-23T01:30:00Z")
	r, ok := h.CurrentOpenRange(at)
	if !ok || r.Start.Format(time.RFC3339) != "2024-11-22T14:00:00-05:00" || r.End.Format(time.RFC3339) != "2024-11-22T21:00:00-05:00" {
		t.Fatal(r, ok)
	}
	close, err := h.NextClose(at)
	if err != nil || !close.Equal(r.End) || close.Location() != r.End.Location() {
		t.Fatal(close, err)
	}
	for _, tc := range []struct {
		date string
		want time.Duration
	}{{"2024-03-31", 3 * time.Hour}, {"2024-10-27", 5 * time.Hour}} {
		h := schedule(t, `{"sunday":["00:00-04:00"],"timezone":"Europe/Brussels"}`)
		loc, err := time.LoadLocation("Europe/Brussels")
		if err != nil {
			t.Fatal(err)
		}
		start, err := time.ParseInLocation("2006-01-02 15:04", tc.date+" 00:00", loc)
		if err != nil {
			t.Fatal(err)
		}
		end, err := time.ParseInLocation("2006-01-02 15:04", tc.date+" 04:00", loc)
		if err != nil {
			t.Fatal(err)
		}
		got, err := h.OpenDuration(start, end)
		if err != nil || got != tc.want {
			t.Fatal(tc.date, got, err)
		}
	}
}

func TestStructuredData(t *testing.T) {
	h, err := oh.ParseStructuredData([]byte(`[{"dayOfWeek":["https://schema.org/Monday","Tuesday"],"opens":"08:00:30","closes":"23:59"},{"validFrom":"12-24","validThrough":"12-26","opens":"00:00","closes":"00:00"}]`))
	if err != nil {
		t.Fatal(err)
	}
	d, _ := h.ForDay(time.Monday)
	if d.String() != "08:00-24:00" || len(h.ExceptionalClosingDates()) != 3 {
		t.Fatal(d)
	}
	data, err := json.Marshal(h.AsStructuredData())
	if err != nil {
		t.Fatal(err)
	}
	roundtrip, err := oh.ParseStructuredData(data)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(h.ForWeek(), roundtrip.ForWeek()) || !reflect.DeepEqual(h.Exceptions(), roundtrip.Exceptions()) {
		t.Fatal(string(data))
	}
	for _, s := range []string{`null`, `[null]`, `[{}]`, `[{"dayOfWeek":"PublicHolidays"}]`, `[{"dayOfWeek":3}]`, `[{"dayOfWeek":"Monday","opens":"08:00"}]`, `[{"validFrom":"02-30","validThrough":"03-01"}]`} {
		if _, err := oh.ParseStructuredData([]byte(s)); !errors.Is(err, oh.ErrInvalidSpecification) {
			t.Errorf("%s: %v", s, err)
		}
	}
}

func TestParserCustomization(t *testing.T) {
	custom := day(t, "15:00-17:30").WithData("replacement")
	at := instant("2024-12-23T16:00:00Z")
	configure := func(c *oh.Config) {
		c.Now = func() time.Time { return at }
		c.Filters = []oh.DateFilter{func(date time.Time) (oh.Day, bool) {
			return custom, date.Weekday() == time.Monday
		}}
		c.DayLimit = 14
	}
	parsers := []func() (*oh.OpeningHours, error){
		func() (*oh.OpeningHours, error) {
			return oh.ParseJSON([]byte(`{"monday":["09:00-12:00"]}`), configure)
		},
		func() (*oh.OpeningHours, error) {
			return oh.ParseJSONAndMerge([]byte(`{"monday":["09:00-12:00","11:00-13:00"]}`), true, configure)
		},
		func() (*oh.OpeningHours, error) {
			return oh.ParseStructuredData([]byte(`[{"dayOfWeek":"Monday","opens":"09:00","closes":"12:00"}]`), configure)
		},
	}
	for i, parse := range parsers {
		h, err := parse()
		if err != nil {
			t.Fatal(err)
		}
		if !h.IsOpen() || h.DayLimit() != 14 {
			t.Fatalf("parser %d ignored configuration", i)
		}
		close, err := h.NextClose(at)
		if err != nil || !close.Equal(instant("2024-12-23T17:30:00Z")) {
			t.Fatal(close, err)
		}
		elapsed, err := h.OpenDuration(at, at.Add(3*time.Hour))
		if err != nil || elapsed != 90*time.Minute {
			t.Fatal(elapsed, err)
		}
	}
}

func Example() {
	monday, err := oh.ParseDay("09:00-12:00", "13:00-18:00")
	if err != nil {
		panic(err)
	}
	hours, err := oh.New(oh.Config{Week: map[string]oh.Day{"monday": monday}, Exceptions: map[string]oh.Day{"12-25": {}}})
	if err != nil {
		panic(err)
	}
	open, err := hours.IsOpenOn("monday")
	if err != nil {
		panic(err)
	}
	fmt.Println(open)
	fmt.Println(hours.IsOpenAt(time.Date(2024, 12, 23, 14, 0, 0, 0, time.UTC)))
	// Output:
	// true
	// true
}
