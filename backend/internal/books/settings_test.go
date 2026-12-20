package books

import (
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestCreationAndPatchValidateEachSetting(t *testing.T) {
	f := fixture()
	for _, tc := range []struct {
		field  string
		values []any
	}{
		{"title", []any{"", " \t\n　", "团\x00团", "\xff", strings.Repeat("团", 81), true}},
		{"start_date", []any{"2026-12-3", "2026-02-29", "2026-13-01"}},
		{"end_date", []any{"2027-01-00", "2027-01-01T00:00:00Z"}},
		{"timezone", []any{"", "Local", "localtime", "Asia//Tokyo", "Asia/./Tokyo", "Asia/../UTC", "Asia/Unknown", "/UTC", "right/UTC", "posix/UTC", strings.Repeat("a", 65)}},
		{"local_currency", []any{"jpy", "Cny", "JP", "JJJJ", "12A", "ZZZ"}},
		{"settle_currency", []any{"", "EUR ", "gbp", 123}},
	} {
		t.Run(tc.field, func(t *testing.T) {
			want := core.Invalid(tc.field)
			cmd := changes.Command{Name: "createBook", Input: input()}
			delete(cmd.Input, tc.field)
			req := changes.Request{Actor: f.Actor}
			reject(t, f, req, cmd, want)
			for _, value := range append(tc.values, nil) {
				cmd.Input[tc.field] = value
				reject(t, f, req, cmd, want)
				reject(t, f, f.Request(), update(f, 1, core.Data{tc.field: value}), want)
			}
		})
	}
}

func TestBookInputDoesNotAcceptServerFieldsOrAdditionalNamesOnPatch(t *testing.T) {
	f := fixture()
	req := changes.Request{Actor: f.Actor}
	cmd := changes.Command{Name: "createBook", Input: input()}
	cmd.Target = core.NewID()
	reject(t, f, req, cmd, core.Invalid("book_id"))
	cmd.Target, cmd.Version = "", new(int64(1))
	reject(t, f, req, cmd, core.Invalid("If-Match"))
	cmd.Version = nil
	for _, key := range []string{"id", "book_id", "updated_by_member_id", "version", "me", "baseline", "phase", "archived", "deleted_at", "pending_deletion", "_user_id", "members", strings.Repeat("团", 129)} {
		cmd.Input = input()
		cmd.Input[key] = nil
		reject(t, f, req, cmd, core.Invalid("body"))
		reject(t, f, f.Request(), update(f, 1, core.Data{key: nil}), core.Invalid("body"))
	}
	cmd.Input = input()
	cmd.Input["cover_photo_id"] = nil
	reject(t, f, req, cmd, core.Invalid("body"))
	reject(t, f, f.Request(), update(f, 1, core.Data{"member_names": []any{}}), core.Invalid("body"))
	reject(t, f, f.Request(), update(f, 1, core.Data{}), core.Invalid("body"))
}

func TestDateRangeIsInclusiveAndBoundedAt366Dates(t *testing.T) {
	f := fixture()
	req := changes.Request{Actor: f.Actor}
	cmd := changes.Command{Name: "createBook", Input: input()}
	for _, end := range []string{"2027-12-31", "2029-01-01", "9999-12-31"} {
		cmd.Input["start_date"], cmd.Input["end_date"] = "2028-01-01", end
		reject(t, f, req, cmd, core.Rule("invalid_date_range"))
		reject(t, f, f.Request(), update(f, 1, cmd.Input), core.Rule("invalid_date_range"))
	}
	for _, tc := range []struct {
		end   string
		count int
	}{{"2028-01-01", 1}, {"2028-12-31", 366}} {
		cmd.Input["end_date"] = tc.end
		created := write(t, f, req, cmd)
		f.BookID = core.Object(created.Body).String("id")
		if err := f.Engine.Read(t.Context(), f.Actor, f.BookID, func(v *changes.View) error {
			overview, err := Overview(v)
			days, ok := overview["days"].([]core.Data)
			if err != nil || !ok || len(days) != tc.count || days[0]["date"] != "2028-01-01" || days[tc.count-1]["date"] != tc.end {
				t.Fatalf("end %s gave %d days, %v", tc.end, len(days), err)
			}
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
}

func TestMergePatchAndConflictPreserveSettingsAndResolveMePerViewer(t *testing.T) {
	f := fixture()
	other := second(f)
	before := core.Clone(book(f))
	cmd := update(f, 1, core.Data{"title": " 星原 ", "timezone": "UTC", "local_currency": "GBP", "settle_currency": "USD"})
	result := write(t, f, other, cmd)
	saved := core.Object(result.Body)
	if saved["me"] != other.Actor.MemberID || saved["updated_by_member_id"] != other.Actor.MemberID {
		t.Fatalf("wrong writer: %+v", saved)
	}
	want := core.Clone(before)
	want.Version, want.By, want.UpdatedAt = 2, other.Actor.MemberID, f.Last.Now
	for k, value := range cmd.Input {
		want.Data[k] = value
	}
	ops := f.Image.Groups[result.GroupID].Ops
	if len(ops) != 1 || !reflect.DeepEqual(ops[0].Before, &before) || !reflect.DeepEqual(ops[0].After, want) ||
		!reflect.DeepEqual(book(f), want) || len(ops[0].Fields) != 4 {
		t.Fatalf("unexpected patch images: %+v", ops)
	}
	saved["me"] = f.Actor.MemberID
	reject(t, f, f.Request(), update(f, 1, core.Data{"title": nil}), &core.Error{Code: core.VersionConflict, Current: saved})
}

func TestShrinkingRangeProtectsLiveItineraryContent(t *testing.T) {
	for _, tc := range []struct {
		label, kind, id string
		data            core.Data
	}{
		{"first item", "item", "", core.Data{"date": "2026-12-28"}},
		{"last item", "item", "", core.Data{"date": "2027-01-01"}},
		{"overnight", "item", "", core.Data{"date": "2026-12-30", "stay": core.Data{"check_in_date": "2026-12-30", "check_out_date": "2027-01-01"}}},
		{"leg", "leg", "", core.Data{"date": "2027-01-01"}},
		{"city", "day", "2026-12-28", core.Data{"city": "雾川"}},
		{"title", "day", "2027-01-01", core.Data{"title": "星原"}},
		{"photo", "day", "2027-01-01", core.Data{"photo_id": core.NewID()}},
		{"photo without day edit", "attachment", "", core.Data{"role": "photo", "target": core.Data{"type": "day", "id": "2027-01-01"}}},
	} {
		t.Run(tc.label, func(t *testing.T) {
			f := fixture()
			r := f.Seed(tc.kind, tc.id, tc.data)
			cmd := update(f, 1, core.Data{"start_date": "2026-12-29", "end_date": "2026-12-31"})
			reject(t, f, f.Request(), cmd, core.Rule("date_outside_book"))
			if tc.kind == "day" {
				r.Data = core.Data{"city": nil, "title": nil, "photo_id": nil}
			} else {
				r.DeletedAt = &r.CreatedAt
			}
			f.Image.Records[r.Key] = r
			f.Seed("item", "", core.Data{"date": "2026-12-29"})
			f.Seed("item", "", core.Data{"date": "2026-12-31"})
			write(t, f, f.Request(), cmd)
		})
	}
}

func TestCoverRequiresLivePublicPhotoWithinTheBookAndCanBeCleared(t *testing.T) {
	f := fixture()
	cmd := update(f, 1, core.Data{"cover_photo_id": "x"})
	reject(t, f, f.Request(), cmd, core.Invalid("cover_photo_id"))
	id := core.NewID()
	cmd.Input["cover_photo_id"] = id
	reject(t, f, f.Request(), cmd, &core.Error{Code: core.NotFound})
	photo := f.Seed("attachment", id, core.Data{"role": "photo", "visibility": "book", "target": core.Data{"type": "book", "id": f.BookID}})
	for _, change := range []func(*core.Record){
		func(r *core.Record) { r.Data["target"] = core.Data{"type": "item", "id": core.NewID()} },
		func(r *core.Record) { r.BookID = core.NewID() },
		func(r *core.Record) { r.PrivateTo = f.Actor.UserID },
		func(r *core.Record) { r.Data["visibility"] = "private" },
		func(r *core.Record) { r.Data["role"] = "voucher" },
		func(r *core.Record) { r.DeletedAt = &r.CreatedAt },
	} {
		r := core.Clone(photo)
		change(&r)
		f.Image.Records[r.Key] = r
		reject(t, f, f.Request(), cmd, &core.Error{Code: core.NotFound})
	}
	f.Image.Records[photo.Key] = photo
	covered := write(t, f, f.Request(), cmd)
	if core.Object(covered.Body)["cover_photo_id"] != id || book(f).Data["cover_photo_id"] != id {
		t.Fatal("cover not set")
	}
	// With no live photos there is no default when the selection is cleared.
	delete(f.Image.Records, photo.Key)
	cleared := write(t, f, f.Request(), update(f, 2, core.Data{"cover_photo_id": nil}))
	if val, ok := core.Object(cleared.Body)["cover_photo_id"]; !ok || val != nil {
		t.Fatal("explicit null must clear the cover")
	}
}
