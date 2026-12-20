package legs

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

func (f *trip) day(t *testing.T, when string) ([]core.Data, []core.Data) {
	t.Helper()
	var rows, checks []core.Data
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		var readErr error
		rows, checks, readErr = Day(v, when, schedule.Items(v, when))
		return readErr
	})
	if err != nil || rows == nil || checks == nil {
		t.Fatalf("day %q returned %v, %v, %v", when, rows, checks, err)
	}
	return rows, checks
}

func (f *trip) travel(t *testing.T, from, to any, minutes any) core.Record {
	t.Helper()
	cmd := put(from, to)
	cmd.Input["minutes"] = minutes
	return f.add(t, cmd)
}

func TestDayKeepsTravelOrderAndExcludesOtherDatesBooksAndTombstones(t *testing.T) {
	f := example()
	if rows, checks := f.day(t, date); len(rows) != 0 || len(checks) != 0 {
		t.Fatal(rows, checks)
	}
	end := f.travel(t, f.last.ID, nil, 29)
	mid := f.travel(t, f.first.ID, f.last.ID, 30)
	start := f.travel(t, nil, f.first.ID, 121)
	other := f.Seed("item", "", core.Data{"date": lastDate, "sort": "A"})
	cmd := put(other.ID, nil)
	cmd.Input["date"], cmd.Input["minutes"] = lastDate, 181
	f.add(t, cmd)
	away := example()
	leg := away.travel(t, nil, away.first.ID, 181)
	f.Image.Records[leg.Key] = leg
	rows, checks := f.day(t, date)
	if len(rows) != 3 || rows[0]["id"] != start.ID || rows[1]["id"] != mid.ID || rows[2]["id"] != end.ID || len(checks) != 0 {
		t.Fatalf("expected travel order and no advice at exact connection, 180 minutes and 22:59, got %v %v", rows, checks)
	}
	f.remove(t, mid)
	rows, checks = f.day(t, date)
	if len(rows) != 2 || rows[0]["id"] != start.ID || rows[1]["id"] != end.ID || len(checks) != 0 {
		t.Fatal(rows, checks)
	}
}

func TestDayAdvisesOnMissedConnectionLongTransitAndLateReturnWithoutBlocking(t *testing.T) {
	f := example()
	f.travel(t, f.last.ID, nil, 30)
	f.travel(t, nil, f.first.ID, 120)
	f.travel(t, f.first.ID, f.last.ID, 31)
	want := []core.Data{
		{"kind": "tight_connection", "item_id": f.last.ID, "minutes": int64(1)},
		{"kind": "late_return", "item_id": f.last.ID, "minutes": nil},
		{"kind": "long_transit", "item_id": nil, "minutes": int64(181)},
	}
	rows, checks := f.day(t, date)
	if len(rows) != 3 || !reflect.DeepEqual(checks, want) {
		t.Fatalf("checks %+v, want %+v", checks, want)
	}
}

func TestDayUsesPointTimesRangeStartsAndOvernightArrivals(t *testing.T) {
	f := example()
	f.first.Data["time"] = core.Data{"kind": "exact", "start": "21:50"}
	f.last.Data["time"] = core.Data{"kind": "range", "start": "22:00", "end": "23:55"}
	f.travel(t, f.first.ID, f.last.ID, 20)
	f.travel(t, f.last.ID, nil, 10)
	_, checks := f.day(t, date)
	want := []core.Data{
		{"kind": "tight_connection", "item_id": f.last.ID, "minutes": int64(10)},
		{"kind": "late_return", "item_id": f.last.ID, "minutes": nil},
	}
	if !reflect.DeepEqual(checks, want) {
		t.Fatalf("checks %+v, want %+v", checks, want)
	}
}

func TestDaySkipsUnknownTimeOrDurationButCountsKnownTravel(t *testing.T) {
	for _, missing := range []string{"none", "period", "minutes"} {
		f := example()
		var duration any = 181
		switch missing {
		case "none":
			f.first.Data["time"] = core.Data{"kind": "none"}
		case "period":
			f.last.Data["time"] = core.Data{"kind": "period", "label": "晚上"}
		case "minutes":
			f.first.Data["time"] = core.Data{"kind": "exact", "start": "22:32"}
			duration = nil
		}
		f.travel(t, f.first.ID, f.last.ID, duration)
		f.travel(t, f.last.ID, nil, nil)
		want := []core.Data{}
		if duration != nil {
			want = append(want, core.Data{"kind": "long_transit", "item_id": nil, "minutes": int64(181)})
		}
		if _, checks := f.day(t, date); !reflect.DeepEqual(checks, want) {
			t.Fatalf("%s: %+v, want %+v", missing, checks, want)
		}
	}
}

func assertDirections(t *testing.T, raw any, origin, destination, travel string) {
	t.Helper()
	s, _ := raw.(string)
	u, err := url.Parse(s)
	params := url.Values{"api": {"1"}, "origin": {origin}, "destination": {destination}, "travelmode": {travel}}
	if err != nil || u.Scheme != "https" || u.Host != "www.google.com" || u.Path != "/maps/dir/" ||
		u.User != nil || u.Fragment != "" || len(s) > 2048 || !reflect.DeepEqual(u.Query(), params) {
		t.Fatalf("invalid directions %v, expected %v", raw, params)
	}
}

func TestDirectionsEncodeCurrentPlacesAndSelectTravelMode(t *testing.T) {
	f := example()
	row := f.add(t, f.route())
	origin := "雾川 &travelmode=walking?/#"
	f.Image.Records[f.first.Key].Data["place"] = core.Data{"name": " " + origin, "address": " 星原 "}
	f.Image.Records[f.last.Key].Data["place"] = core.Data{"name": "星原", "maps_url": override}
	for mode, travel := range map[string]string{
		"walk": "walking", "taxi": "driving", "car": "driving", "bike": "bicycling",
		"metro": "transit", "train": "transit", "high_speed_rail": "transit", "tram": "transit",
		"bus": "transit", "ferry": "transit", "flight": "transit", "other": "transit",
	} {
		cmd := change(f.Image.Records[row.Key], core.Data{"mode": mode})
		body := core.Object(f.write(t, cmd, 200).Body)
		if body["mode"] != mode || f.Image.Records[row.Key].Data.String("mode") != mode {
			t.Fatalf("mode %s was changed during write or projection", mode)
		}
		assertDirections(t, body["maps_url"], origin+" 星原", "星原", travel)
		rows, _ := f.day(t, date)
		if !reflect.DeepEqual(rows, []core.Data{body}) {
			t.Fatalf("different day projection %+v, want %+v", rows, body)
		}
	}
}

func TestDirectionsResolveBothStayBoundariesAcrossNightsAndRespectMissingPlaces(t *testing.T) {
	f := example()
	f.add(t, put(nil, f.first.ID))
	f.add(t, put(f.last.ID, nil))
	if rows, _ := f.day(t, date); rows[0]["maps_url"] != nil || rows[1]["maps_url"] != nil {
		t.Fatalf("unexpected directions without lodging: %+v", rows)
	}
	f.Seed("item", "", core.Data{
		"date": firstDate, "sort": "A", "type": "stay",
		"stay":  core.Data{"check_in_date": firstDate, "check_out_date": lastDate},
		"place": core.Data{"name": "星原", "address": "雾川"},
	})
	rows, _ := f.day(t, date)
	assertDirections(t, rows[0]["maps_url"], "星原 雾川", "雾川", "transit")
	assertDirections(t, rows[1]["maps_url"], "星原", "星原 雾川", "transit")
	f.Image.Records[f.first.Key].Data["place"] = nil
	f.Image.Records[f.last.Key].Data["place"] = nil
	if rows, _ = f.day(t, date); rows[0]["maps_url"] != nil || rows[1]["maps_url"] != nil {
		t.Fatalf("unexpected directions without item locations: %+v", rows)
	}
}

func TestDirectionsFallBackToNamesThenNullForOverlongEncodedLinks(t *testing.T) {
	f := example()
	f.first.Data["place"] = core.Data{"name": "雾川", "address": strings.Repeat("雾", 500)}
	row := f.add(t, f.route())
	rows, _ := f.day(t, date)
	assertDirections(t, rows[0]["maps_url"], "雾川", "星原", "transit")
	for _, k := range []core.Key{f.first.Key, f.last.Key} {
		f.Image.Records[k].Data["place"] = core.Data{"name": strings.Repeat("星", 120)}
	}
	if rows, _ = f.day(t, date); rows[0]["maps_url"] != nil {
		t.Fatal("directions exceeded contract limit")
	}
	f.write(t, change(row, core.Data{"maps_url": override}), 200)
	if rows, _ = f.day(t, date); rows[0]["maps_url"] != override {
		t.Fatal("lost override")
	}
}

func TestMalformedStoredLegFailsClosedWithSafeDiagnostics(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	leg.Data["note"] = "示例之旅"
	leg.Data["minutes"] = "雾川"
	err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
		rows, _, readErr := Day(v, date, schedule.Items(v, date))
		if len(rows) != 0 {
			t.Fatal("invalid leg escaped projection")
		}
		return readErr
	})
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected invalid stored fields, got %v", err)
	}
	var logs bytes.Buffer
	diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
	var event struct {
		Modules, Steps []string
		Reason         string
	}
	if err = json.Unmarshal(logs.Bytes(), &event); err != nil {
		t.Fatal(err)
	}
	n := len(event.Modules)
	if n == 0 || n != len(event.Steps) || event.Modules[n-1] != "legs" || event.Steps[n-1] != "read stored leg" || event.Reason != "invalid argument" {
		t.Fatalf("missing failure context: %+v", event)
	}
	for _, private := range []string{"示例之旅", "雾川", leg.ID, f.Actor.UserID, f.BookID} {
		if strings.Contains(logs.String(), private) {
			t.Fatal("leaked private value")
		}
	}
	t.Log(logs.String())
}

func TestDayRejectsDuplicateOrDisplacedStoredEndpoints(t *testing.T) {
	for _, duplicate := range []bool{true, false} {
		f := example()
		row := f.add(t, f.route())
		if duplicate {
			f.Seed("leg", "", row.Data)
		} else {
			f.Seed("item", "", core.Data{"date": date, "sort": "B"})
		}
		err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			rows, checks, readErr := Day(v, date, schedule.Items(v, date))
			if len(rows) != 0 || len(checks) != 0 {
				t.Fatalf("returned ambiguous route %v %v", rows, checks)
			}
			return readErr
		})
		if !errors.Is(err, fs.ErrInvalid) {
			t.Fatalf("expected invalid stored endpoints, got %v", err)
		}
	}
}
