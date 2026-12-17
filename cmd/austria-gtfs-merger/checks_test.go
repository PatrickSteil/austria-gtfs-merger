package main

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/patrickbr/gtfsparser"
	gtfs "github.com/patrickbr/gtfsparser/gtfs"
)

func TestCheckStats(t *testing.T) {
	lim := Limits{MinAgencies: 50, MinTrips: 500000, MinRailRoutes: 200, MaxDropPct: 20}
	good := Stats{Agencies: 132, Stops: 106000, Routes: 3457, Trips: 920000, RailRoutes: 600}

	if p := checkStats(good, nil, lim); len(p) != 0 {
		t.Errorf("good feed flagged: %v", p)
	}
	// The broken VOR-only release: few agencies, almost no rail.
	vorOnly := Stats{Agencies: 27, Stops: 40000, Routes: 929, Trips: 300000, RailRoutes: 14}
	p := checkStats(vorOnly, nil, lim)
	if len(p) != 3 {
		t.Errorf("want agencies, trips and rail violations, got %v", p)
	}
	// Drop relative to previous run.
	shrunk := good
	shrunk.Trips = 700000 // -24%
	if p := checkStats(shrunk, &good, lim); len(p) != 1 || !strings.Contains(p[0], "trips") {
		t.Errorf("want a single trips drop, got %v", p)
	}
	ok := good
	ok.Trips = 800000 // -13%
	if p := checkStats(ok, &good, lim); len(p) != 0 {
		t.Errorf("small drop flagged: %v", p)
	}
	// Zero limits disable the checks.
	if p := checkStats(Stats{}, &good, Limits{}); len(p) != 0 {
		t.Errorf("disabled checks flagged: %v", p)
	}
}

func TestCheckStatsNewTimetableYear(t *testing.T) {
	lim := Limits{MinAgencies: 50, MinTrips: 500000, MinRailRoutes: 200, MaxDropPct: 20}
	prev := Stats{TimetableYear: 2026, Agencies: 147, Stops: 107584, Routes: 3655, Trips: 1349057, RailRoutes: 336}
	next := Stats{TimetableYear: 2027, Agencies: 139, Stops: 105877, Routes: 3509, Trips: 549855, RailRoutes: 576}

	if p := checkStats(next, &prev, lim); len(p) != 0 {
		t.Errorf("new timetable year compared with the old one: %v", p)
	}
	// Stats saved before the year was recorded count as another year.
	unknown := prev
	unknown.TimetableYear = 0
	if p := checkStats(next, &unknown, lim); len(p) != 0 {
		t.Errorf("stats without a year compared: %v", p)
	}
	// The fixed minimums still apply.
	broken := next
	broken.Trips = 300000
	if p := checkStats(broken, &prev, lim); len(p) != 1 || !strings.Contains(p[0], "minimum") {
		t.Errorf("want only the trips minimum, got %v", p)
	}
	// Within one timetable year a drop is still caught.
	sameYear := prev
	sameYear.TimetableYear = 2027
	if p := checkStats(next, &sameYear, lim); len(p) != 1 || !strings.Contains(p[0], "trips") {
		t.Errorf("want a single trips drop, got %v", p)
	}
}

func TestStatsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "stats.json")
	if s, err := loadStats(path); s != nil || err != nil {
		t.Fatalf("missing file: got %v, %v", s, err)
	}
	want := Stats{TimetableYear: 2027, Agencies: 1, Stops: 2, Routes: 3, Trips: 4, RailRoutes: 5}
	if err := saveStats(path, want); err != nil {
		t.Fatal(err)
	}
	got, err := loadStats(path)
	if err != nil || got == nil || *got != want {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestWarnings(t *testing.T) {
	prev := &Stats{WheelchairKnown: 1000}
	for name, c := range map[string]struct {
		cur     Stats
		prev    *Stats
		skipped bool
		want    int
	}{
		"big drop":          {Stats{WheelchairKnown: 700}, prev, false, 1},
		"small drop":        {Stats{WheelchairKnown: 900}, prev, false, 0},
		"skipped":           {Stats{WheelchairKnown: 0}, prev, true, 1},
		"no previous":       {Stats{WheelchairKnown: 0}, nil, true, 0},
		"previous had none": {Stats{WheelchairKnown: 0}, &Stats{}, true, 0},
	} {
		if got := warnings(c.cur, c.prev, c.skipped); len(got) != c.want {
			t.Errorf("%s: got %v, want %d warning(s)", name, got, c.want)
		}
	}
}

func TestComputeStatsEnrichment(t *testing.T) {
	feed := gtfsparser.NewFeed()
	feed.Routes["a"] = &gtfs.Route{Id: "a", Type: 101}
	feed.Routes["b"] = &gtfs.Route{Id: "b", Type: 2}
	feed.Stops["s1"] = &gtfs.Stop{Id: "s1", Wheelchair_boarding: 1}
	feed.Stops["s2"] = &gtfs.Stop{Id: "s2"}
	s := computeStats(feed)
	if s.ExtendedRouteTypes != 1 || s.WheelchairKnown != 1 {
		t.Errorf("stats = %+v", s)
	}
}
