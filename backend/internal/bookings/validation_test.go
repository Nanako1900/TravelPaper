package bookings

import (
	"encoding/json"
	"errors"
	"maps"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

func TestCreateAndPatchRejectOneInvalidField(t *testing.T) {
	cases := []struct {
		name, field string
		value       any
	}{
		{"null title", "title", nil},
		{"blank title", "title", " \t"},
		{"long title", "title", strings.Repeat("雾", 101)},
		{"null status", "status", nil},
		{"unknown status", "status", "pending"},
		{"bad item id", "item_id", "星原"},
		{"non-string item", "item_id", 1},
		{"bad member id", "assignee_member_id", "团团"},
		{"non-string member", "assignee_member_id", false},
		{"impossible deadline", "due_date", "2026-02-29"},
		{"unpadded date", "due_date", "2026-1-05"},
		{"timestamp instead of day", "free_cancel_until", "2026-12-27T00:00:00Z"},
		{"impossible cancellation", "free_cancel_until", "2026-04-31"},
		{"blank confirmation", "confirmation_no", "  "},
		{"long confirmation", "confirmation_no", strings.Repeat("星", 61)},
		{"empty note", "note", ""},
		{"long note", "note", strings.Repeat("原", 501)},
		{"NUL note", "note", "雾川\x00"},
		{"non-string note", "note", true},
	}
	f := fixture()
	r := save(t, f, core.Data{"title": "星原"})
	base := fullInput(f)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			bad := maps.Clone(base)
			bad[tc.field] = tc.value
			reject(t, f, f.Request(), changes.Command{Name: "createBooking", Input: bad}, core.InvalidRequest, tc.field)
			reject(t, f, f.Request(), editCommand("patchBooking", r, bad), core.InvalidRequest, tc.field)
		})
	}
}

func TestPaidRejectsInvalidMoneyOnEveryWrite(t *testing.T) {
	f := fixture()
	r := save(t, f, fullInput(f))
	paid := core.Object(r.Data["paid"])
	cases := []struct {
		name  string
		value any
	}{
		{"not an object", 1200},
		{"empty object", core.Data{}},
		{"negative", fields.Merge(paid, core.Data{"amount": -1})},
		{"too large", fields.Merge(paid, core.Data{"amount": int64(fields.MaxAmount) + 1})},
		{"fraction", fields.Merge(paid, core.Data{"amount": json.Number("1.2")})},
		{"quoted", fields.Merge(paid, core.Data{"amount": "1"})},
		{"null amount", fields.Merge(paid, core.Data{"amount": nil})},
		{"null currency", fields.Merge(paid, core.Data{"currency": nil})},
		{"unknown currency", fields.Merge(paid, core.Data{"currency": "ZZZ"})},
		{"wrong case", fields.Merge(paid, core.Data{"currency": "jpy"})},
		{"extra key", fields.Merge(paid, core.Data{"other": true})},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			input := core.Data{"title": "雾川", "paid": tc.value}
			reject(t, f, f.Request(), changes.Command{Name: "createBooking", Input: input}, core.InvalidRequest, "paid")
			for _, op := range []string{"patchBooking", "markBookingBooked"} {
				reject(t, f, f.Request(), editCommand(op, r, core.Data{"paid": tc.value}), core.InvalidRequest, "paid")
			}
		})
	}
	// A PATCH can merge one property into an existing payment. The other
	// two commands require both properties even when a payment exists.
	for _, partial := range []core.Data{{"amount": 1}, {"currency": "CNY"}} {
		reject(t, f, f.Request(), changes.Command{Name: "createBooking", Input: core.Data{"title": "星原", "paid": partial}}, core.InvalidRequest, "paid")
		reject(t, f, f.Request(), editCommand("markBookingBooked", r, core.Data{"paid": partial}), core.InvalidRequest, "paid")
	}
}

func TestCommandShapesRejectReadOnlyFieldsAndEmptyPatch(t *testing.T) {
	f := fixture()
	r := save(t, f, core.Data{"title": "星原"})
	createCmd := changes.Command{Name: "createBooking", Input: core.Data{"title": "雾川"}}
	bad := createCmd
	bad.Target = core.NewID()
	reject(t, f, f.Request(), bad, core.InvalidRequest, "booking_id")
	bad = createCmd
	bad.Version = &r.Version
	reject(t, f, f.Request(), bad, core.InvalidRequest, "If-Match")
	bad = createCmd
	bad.Input = core.Data{}
	reject(t, f, f.Request(), bad, core.InvalidRequest, "title")
	bad.Input = nil
	reject(t, f, f.Request(), bad, core.InvalidRequest, "body")
	reject(t, f, f.Request(), editCommand("patchBooking", r, core.Data{}), core.InvalidRequest, "body")
	for _, key := range []string{"id", "version", "book_id", "updated_by_member_id", "expense_id", "_restored_from", "extra"} {
		bad = createCmd
		bad.Input = maps.Clone(createCmd.Input)
		bad.Input[key] = core.NewID()
		reject(t, f, f.Request(), bad, core.InvalidRequest, "body")
		reject(t, f, f.Request(), editCommand("patchBooking", r, bad.Input), core.InvalidRequest, "body")
	}
	reject(t, f, f.Request(), editCommand("markBookingBooked", r, core.Data{"record_expense": "true"}), core.InvalidRequest, "record_expense")
	reject(t, f, f.Request(), editCommand("markBookingBooked", r, core.Data{"record_expense": true}), core.RuleViolation, "booking_payment_required")
	for _, in := range []core.Data{{"expense_id": core.NewID()}, {"assignee_member_id": f.Actor.MemberID}, {"status": "booked"}, {"free_cancel_until": "2026-12-27"}} {
		reject(t, f, f.Request(), editCommand("markBookingBooked", r, in), core.InvalidRequest, "body")
	}
	reject(t, f, f.Request(), editCommand("markBookingBooked", r, core.Data{"confirmation_no": " "}), core.InvalidRequest, "confirmation_no")
	for _, op := range []string{"claimBooking", "deleteBooking"} {
		reject(t, f, f.Request(), editCommand(op, r, core.Data{"title": "雾川"}), core.InvalidRequest, "body")
	}
	run(t, f, f.Request(), editCommand("claimBooking", r, nil), 200)
	reject(t, f, f.Request(), editCommand("unclaimBooking", f.Image.Records[r.Key], core.Data{"title": "雾川"}), core.InvalidRequest, "body")
}

func TestReferencesRejectCrossBookDeletedAndInactiveTargets(t *testing.T) {
	f := fixture()
	r := save(t, f, core.Data{"title": "星原"})
	for _, change := range []struct {
		name   string
		mutate func(*core.Record)
	}{
		{"cross book", func(r *core.Record) { r.BookID = core.NewID() }},
		{"deleted", func(r *core.Record) { r.DeletedAt = &r.UpdatedAt }},
		{"private", func(r *core.Record) { r.PrivateTo = f.Actor.UserID }},
		{"left", func(r *core.Record) { r.Data["status"] = "left" }},
		{"removed", func(r *core.Record) { r.Data["status"] = "removed" }},
	} {
		for field, kind := range map[string]string{"item_id": "item", "assignee_member_id": "member"} {
			if kind == "item" && (change.name == "left" || change.name == "removed") {
				continue
			}
			t.Run(field+"/"+change.name, func(t *testing.T) {
				ref := f.Seed(kind, "", core.Data{"title": "星原", "status": "active"})
				change.mutate(&ref)
				f.Image.Records[ref.Key] = ref
				in := core.Data{field: ref.ID}
				reject(t, f, f.Request(), editCommand("patchBooking", r, in), core.NotFound, "")
				in["title"] = "雾川"
				reject(t, f, f.Request(), changes.Command{Name: "createBooking", Input: in}, core.NotFound, "")
			})
		}
	}
}

func bookingEdits(r core.Record) []changes.Command {
	return []changes.Command{
		editCommand("patchBooking", r, core.Data{"note": "星原"}),
		editCommand("deleteBooking", r, nil),
		editCommand("claimBooking", r, nil),
		editCommand("unclaimBooking", r, nil),
		editCommand("markBookingBooked", r, nil),
	}
}

func TestEveryEditRequiresVersionAndReturnsLatestPublicBooking(t *testing.T) {
	f := fixture()
	other := companion(f)
	r := save(t, f, core.Data{"title": "雾川"})
	latest := run(t, f, other, editCommand("claimBooking", r, nil), 200)
	row := f.Image.Records[r.Key]
	row.Data["_restored_from"], row.Data["other"] = core.NewID(), "团团"
	for _, cmd := range bookingEdits(r) {
		t.Run(cmd.Name, func(t *testing.T) {
			req := f.Request()
			if cmd.Name == "unclaimBooking" {
				req = other
			}
			got := reject(t, f, req, cmd, core.VersionConflict, "")
			if !reflect.DeepEqual(got, latest.Body) || got.String("updated_by_member_id") != other.Actor.MemberID {
				t.Fatalf("outdated or private conflict payload for %s: %v", cmd.Name, got)
			}
			cmd.Version = nil
			reject(t, f, req, cmd, core.InvalidRequest, "If-Match")
			cmd.Target = core.NewID()
			reject(t, f, req, cmd, core.NotFound, "")
		})
	}
}

func TestOtherBookMemberCannotReadOrWriteAnyBooking(t *testing.T) {
	f, other := fixture(), testkit.New()
	maps.Copy(f.Image.Records, other.Image.Records)
	r := save(t, f, core.Data{"title": "雾川", "assignee_member_id": f.Actor.MemberID})
	req := other.Request()
	req.BookID, req.Actor.MemberID = f.BookID, f.Actor.MemberID
	for _, cmd := range append(bookingEdits(r), changes.Command{Name: "createBooking", Input: core.Data{"title": "星原"}}) {
		reject(t, f, req, cmd, core.NotFound, "")
	}
	err := f.Engine.Read(t.Context(), req.Actor, req.BookID, func(*changes.View) error {
		t.Fatal("accessed foreign book")
		return nil
	})
	if domain, ok := errors.AsType[*core.Error](err); !ok || domain.Code != core.NotFound {
		t.Fatalf("expected not_found, got %v", err)
	}
}

func TestConcurrentClaimsReturnOneWinnerAndOneMatchingConflict(t *testing.T) {
	f := fixture()
	other := companion(f)
	r := save(t, f, core.Data{"title": "雾川"})
	cmd := editCommand("claimBooking", r, nil)
	type reply struct {
		member string
		result changes.Result
		err    error
	}
	results := make(chan reply, 2)
	for _, req := range []changes.Request{f.Request(), other} {
		go func() {
			res, err := f.Engine.Execute(t.Context(), req, cmd)
			results <- reply{req.Actor.MemberID, res, err}
		}()
	}
	win, lose := <-results, <-results
	if win.err != nil {
		win, lose = lose, win
	}
	if win.err != nil || win.result.Status != 200 || !core.ValidID(win.result.GroupID) ||
		core.Object(win.result.Body)["assignee_member_id"] != win.member {
		t.Fatalf("missing successful claim: %#v", win)
	}
	conflict, ok := errors.AsType[*core.Error](lose.err)
	if !ok || conflict.Code != core.VersionConflict || !reflect.DeepEqual(conflict.Current, win.result.Body) ||
		lose.result.GroupID != "" || len(f.Image.Groups) != 2 || f.Image.Records[r.Key].Version != 2 {
		t.Fatal("the losing claim did not return exactly the committed booking")
	}
}
