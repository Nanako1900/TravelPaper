package legs

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestPutRequiresBothEndpointKeysAndValidLocalDate(t *testing.T) {
	f := example()
	for _, k := range []string{"date", "from_item_id", "to_item_id", "mode"} {
		cmd := f.route()
		delete(cmd.Input, k)
		f.reject(t, f.Request(), cmd, invalid(k))
	}
	for _, k := range []string{"from_item_id", "to_item_id"} {
		for _, value := range []any{"", "雾川", 1, false, []any{}, core.Data{}} {
			cmd := f.route()
			cmd.Input[k] = value
			f.reject(t, f.Request(), cmd, invalid(k))
		}
	}
	cmd := f.route()
	cmd.Input["date"] = "2026-02-29"
	f.reject(t, f.Request(), cmd, invalid("date"))
	cmd.Input["date"] = "2026-12-04"
	f.reject(t, f.Request(), cmd, core.Error{Code: core.RuleViolation, Rule: "date_outside_book"})
	cmd = f.route()
	cmd.Target = core.NewID()
	f.reject(t, f.Request(), cmd, invalid("body"))
}

func TestPutOnlyAcceptsOrderedAdjacentEndpointsFromSameBookAndDay(t *testing.T) {
	f := example()
	middle := f.Seed("item", "", core.Data{"date": date, "sort": "B"})
	anotherDay := f.Seed("item", "", core.Data{"date": firstDate, "sort": "B"})
	foreign := example().first
	foreign.Data["sort"] = "B"
	f.Image.Records[foreign.Key] = foreign
	a, b, c := f.first.ID, middle.ID, f.last.ID
	for _, cmd := range []changes.Command{
		put(nil, nil), put(a, a), put(a, c), put(b, a), put(nil, b), put(b, nil),
		put(a, anotherDay.ID), put(a, foreign.ID), put(a, core.NewID()),
	} {
		f.reject(t, f.Request(), cmd, core.Error{Code: core.RuleViolation, Rule: "invalid_leg_endpoints"})
	}
	for _, cmd := range []changes.Command{put(nil, a), put(a, b), put(b, c), put(c, nil)} {
		f.add(t, cmd)
	}
}

func TestLegWritesRejectInvalidFieldsAndUnknownKeys(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	for _, tc := range []struct {
		field string
		bad   []any
	}{
		{"mode", []any{nil, "drive", "", 37, "subway", "jr", "shinkansen"}},
		{"line", []any{"", " \t\n", 1, core.Data{}, "\x00", "\xff", strings.Repeat("星", 101)}},
		{"minutes", []any{false, -1, 1441, json.Number("0.5"), "1"}},
		{"cost_per_person", []any{nil, 0, "false"}},
		{"note", []any{"", 1, "\x00", "\xff", strings.Repeat("雾", 501)}},
		{"maps_url", []any{2, "", "javascript:0", "//example.invalid", "https://@example.invalid", "https://example.invalid/" + strings.Repeat("x", 2048)}},
		{"cost", []any{
			1, core.Data{}, core.Data{"amount": 1}, core.Data{"currency": "JPY"},
			core.Data{"amount": -1, "currency": "JPY"}, core.Data{"amount": 1, "currency": "jpy"},
			core.Data{"amount": 1, "currency": "JPY", "extra": 1},
		}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			for _, val := range tc.bad {
				cmd := put(nil, f.first.ID)
				cmd.Input[tc.field] = val
				f.reject(t, f.Request(), cmd, invalid(tc.field))
				f.reject(t, f.Request(), change(leg, core.Data{tc.field: val}), invalid(tc.field))
			}
		})
	}
	for _, k := range []string{"id", "book_id", "version", "_restored_from", "updated_by_member_id", "title"} {
		cmd := put(nil, f.first.ID)
		cmd.Input[k] = core.NewID()
		f.reject(t, f.Request(), cmd, invalid("body"))
		f.reject(t, f.Request(), change(leg, core.Data{k: core.NewID()}), invalid("body"))
	}
}

func TestUpdatesRejectMissingModePartialPutCostAndEndpointEdits(t *testing.T) {
	f := example()
	cmd := f.route()
	cmd.Input["cost"] = core.Data{"currency": "JPY", "amount": 100}
	leg := f.add(t, cmd)
	cmd.Version = &leg.Version
	delete(cmd.Input, "mode")
	f.reject(t, f.Request(), cmd, invalid("mode"))
	cmd.Input["mode"] = "bus"
	cmd.Input["cost"] = core.Data{"amount": 1}
	f.reject(t, f.Request(), cmd, invalid("cost"))
	f.reject(t, f.Request(), change(leg, core.Data{"cost": core.Data{}}), invalid("cost"))
	for _, body := range []core.Data{{}, {"date": firstDate}, {"from_item_id": nil}, {"to_item_id": nil}} {
		f.reject(t, f.Request(), change(leg, body), invalid("body"))
	}
	del := erase(leg)
	del.Input = core.Data{"note": "星原"}
	f.reject(t, f.Request(), del, invalid("body"))
}

func TestPatchRechecksAdjacencyBeforeWriting(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	f.Seed("item", "", core.Data{"date": date, "sort": "B"})
	f.reject(t, f.Request(), change(leg, core.Data{"minutes": 0}), core.Error{Code: core.RuleViolation, Rule: "invalid_leg_endpoints"})
}

func TestConcurrentPutCannotOverwriteANewLegWithoutVersion(t *testing.T) {
	f := example()
	errs := make(chan error, 2)
	for i := range 2 {
		cmd := put(f.last.ID, nil)
		cmd.Input["minutes"] = 30 + i
		go func() {
			_, err := f.Engine.Execute(t.Context(), f.Request(), cmd)
			errs <- err
		}()
	}
	var successes, missing int
	for range 2 {
		err := <-errs
		if err == nil {
			successes++
		} else if d, ok := errors.AsType[*core.Error](err); ok && d.Code == core.InvalidRequest && len(d.Fields) == 1 && d.Fields[0] == "If-Match" {
			missing++
		} else {
			t.Fatalf("unexpected error %v", err)
		}
	}
	if successes != 1 || missing != 1 || len(f.Image.Groups) != 1 {
		t.Fatalf("%d successes, %d version failures, %d groups", successes, missing, len(f.Image.Groups))
	}
}

func TestPutChecksExistingVersionBeforeOptionalFieldValidation(t *testing.T) {
	f := example()
	leg := f.add(t, f.route())
	current := f.write(t, change(leg, core.Data{"minutes": 1}), 200)
	cmd := f.route()
	cmd.Version = &leg.Version
	cmd.Input["version"] = leg.Version
	f.reject(t, f.Request(), cmd, core.Error{Code: core.VersionConflict, Current: current.Body})
}
