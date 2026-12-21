package attachments

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func TestOwnPhotoDefaultsNullOrAbsentSourceAndStoresThreeFields(t *testing.T) {
	f := fixture()
	writer := peer(f)
	writer.Actor.Account = &core.User{ID: writer.Actor.UserID, DisplayName: "团团"}
	writer.Actor.MemberID = f.Actor.MemberID // An untrusted hint must not select the uploader.
	for _, tc := range []struct {
		photo core.Data
		name  string
	}{
		{core.Data{"origin": "own"}, "小禾"},
		{core.Data{"origin": "own", "source_url": nil}, "小禾"},
		{core.Data{"origin": "own", "source_name": "雾川"}, "雾川"},
		{core.Data{"origin": "own", "source_name": nil, "source_url": "https://example.invalid/"}, "小禾"},
		{core.Data{"origin": "own", "source_name": "星原", "source_url": nil}, "星原"},
		{core.Data{"origin": "own", "source_name": "星原", "source_url": "https://example.invalid/"}, "星原"},
	} {
		cmd := upload(target("day", firstDay), true)
		cmd.Input["photo"] = tc.photo
		before := core.Clone(tc.photo)
		want := core.Data{"origin": "own", "source_name": tc.name, "source_url": before["source_url"]}
		res := apply(t, f, writer, cmd)
		data := core.Object(res.Body)
		row := f.Image.Records[core.Key{Kind: "attachment", ID: data.String("id")}]
		op := f.Image.Groups[res.GroupID].Ops[0]
		if !reflect.DeepEqual(tc.photo, before) {
			t.Fatal("credit defaults mutated the request")
		}
		for _, d := range []core.Data{data, row.Data, op.After.Data} {
			if got := core.Object(d["photo"]); !reflect.DeepEqual(got, want) {
				t.Fatalf("got credit %v, want %v", got, want)
			}
		}
	}
}

func TestOwnPhotoRejectsInvalidProvidedCreditBeforeFetchingOrSaving(t *testing.T) {
	s, r := fakeService()
	q := mcpWriter(r.f)
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("invalid credit reached the fetcher")
		return nil, "", nil
	}
	for key, bad := range map[string][]any{
		"source_name": {false, "", " ", "雾\n川", strings.Repeat("雾", 201)},
		"author":      {"阿树", nil, false, "", " ", "小\t禾", strings.Repeat("禾", 201)},
		"license":     {"CC0", nil, false, "", " ", "CC0\n", strings.Repeat("星", 201)},
		"source_url":  {false, "", " ", "http://example.invalid/", "https://", "https://a@example.invalid/", "https://example.invalid/" + strings.Repeat("a", 2048)},
		"extra":       {true},
	} {
		for _, v := range bad {
			p := credit()
			p["origin"], p[key] = "own", v
			cmd := upload(target("book", r.f.BookID), true)
			cmd.Input["photo"] = p
			reject(t, r.f, q, cmd, core.Invalid("photo"))
			in := Upload{Filename: "星原.png", Declared: "image/png", Photo: p, Target: target("book", q.BookID), Remote: credit().String("source_url")}
			_, err := s.Upload(t.Context(), q, true, reader(in))
			fail(t, err, core.Invalid("photo"))
		}
	}
	if len(r.events) != 0 || len(r.f.Image.Groups) != 0 {
		t.Fatal("invalid credit touched storage or change sets")
	}
}

func TestOwnPhotoUsesCommitTimeNameAndOriginalIdempotencyInput(t *testing.T) {
	s, r := fakeService()
	req := r.f.Request()
	req.IdempotencyKey = core.NewID()
	member := core.Key{Kind: "member", ID: req.Actor.MemberID}
	r.afterPut = func() { r.f.Image.Records[member].Data["name"] = "小禾" }
	in := picture(t)
	in.Target, in.Photo = target("book", req.BookID), core.Data{"origin": "own"}
	want := core.Data{"origin": "own", "source_name": "小禾", "source_url": nil}
	first, err := s.Upload(t.Context(), req, true, reader(in))
	data := core.Object(first.Body)
	if err != nil || first.Status != 201 || !reflect.DeepEqual(core.Object(data["photo"]), want) || len(in.Photo) != 1 {
		t.Fatalf("commit credit = %v, error %v", data["photo"], err)
	}
	r.f.Image.Records[member].Data["name"] = "团团"
	r.events = nil
	retry, err := s.Upload(t.Context(), req, true, reader(in))
	if err != nil || retry.Status != first.Status || retry.GroupID != first.GroupID || !reflect.DeepEqual(core.Object(retry.Body), core.Clone(data)) || len(r.events) != 0 {
		t.Fatal("replayed upload changed after rename", err)
	}
	in.Photo["source_name"] = "小禾"
	_, err = s.Upload(t.Context(), req, true, reader(in))
	fail(t, err, core.Rule("idempotency_key_reused"))
	if len(r.events) != 0 || len(r.f.Image.Groups) != 1 {
		t.Fatal("retry wrote a file or change set")
	}
}

func TestOwnPhotoKeepsUploadNameThroughHoldApprovalAndUndo(t *testing.T) {
	s, r := fakeService()
	other := peer(r.f)
	req := mcpWriter(r.f)
	req.Actor.Connection.HoldChanges = true
	in := picture(t)
	in.Target, in.Photo = target("book", req.BookID), core.Data{"origin": "own"}
	want := core.Data{"origin": "own", "source_name": "阿树", "source_url": nil}
	held, err := s.Upload(t.Context(), req, true, reader(in))
	if err != nil || held.Status != 202 {
		t.Fatal("expected a held photo", err)
	}
	row := r.f.Image.Groups[held.GroupID].Pending[0].After
	if !reflect.DeepEqual(core.Object(row.Data["photo"]), want) {
		t.Fatal("missing credit in pending operation")
	}
	_, _, err = s.Load(t.Context(), other.Actor, req.BookID, row.ID)
	fail(t, err, missing())
	r.f.Image.Records[core.Key{Kind: "member", ID: req.Actor.MemberID}].Data["name"] = "团团"
	apply(t, r.f, r.f.Request(), changes.Command{Name: "confirmChangeSet", Target: held.GroupID})
	check := func() {
		t.Helper()
		d, _, loadErr := s.Load(t.Context(), other.Actor, req.BookID, row.ID)
		if loadErr != nil || !reflect.DeepEqual(core.Object(d["photo"]), want) {
			t.Fatal("changed credit after approval or undo", d["photo"], loadErr)
		}
	}
	check()
	removed := apply(t, r.f, other, change("removePhoto", row.ID, 1, nil))
	_, _, err = s.Load(t.Context(), other.Actor, req.BookID, row.ID)
	fail(t, err, missing())
	apply(t, r.f, other, changes.Command{Name: "revertChangeSet", Target: removed.GroupID})
	check()
}
func TestPhotoProjectionKeepsOnlySourceFieldsFromLegacyRecords(t *testing.T) {
	f := fixture()
	id := add(t, f, upload(target("day", firstDay), true))
	r := f.Image.Records[core.Key{Kind: "attachment", ID: id}]
	old := core.Object(r.Data["photo"])
	old["author"], old["license"] = "阿树", "CC0"
	view(t, f, f.Request(), func(v *changes.View) {
		got := core.Object(v.Render(r)["photo"])
		if !reflect.DeepEqual(got, credit()) || old["author"] != "阿树" {
			t.Fatal("legacy attribution exposed or mutated", got)
		}
	})
}
func TestRemotePhotosOnlyOwnCanDefaultSourceBeforeFetch(t *testing.T) {
	s, r := fakeService()
	q := mcpWriter(r.f)
	s.remote = func(context.Context, string) ([]byte, string, error) {
		t.Fatal("remote image fetched without a source name")
		return nil, "", nil
	}
	for _, origin := range []string{"external", "ai_generated"} {
		p := credit()
		p["origin"], p["source_name"] = origin, nil
		in := Upload{Filename: "星原.png", Declared: "image/png", Photo: p, Target: target("book", q.BookID), Remote: p.String("source_url")}
		_, err := s.Upload(t.Context(), q, true, reader(in))
		fail(t, err, core.Invalid("photo"))
	}
}

func TestAlbumCoverCreditAddsOnlyTheNullableURLToAReadCopy(t *testing.T) {
	compact := core.Data{"origin": "own", "source_name": "阿树"}
	row := core.Record{Data: core.Data{"_source_only": true, "photo": core.Clone(compact)}}
	view := projectCredit(row)
	want := core.Data{"origin": "own", "source_name": "阿树", "source_url": nil}
	if credit := core.Object(view.Data["photo"]); !reflect.DeepEqual(credit, want) || !ValidPhotoCredit(credit) {
		t.Fatal("album cover must expose only the standard three photo fields")
	}
	if !reflect.DeepEqual(row.Data["photo"], compact) || !validAttachmentCredit(row.Data) {
		t.Fatal("reading an album cover changed its stored two-field credit")
	}
	delete(row.Data, "_source_only")
	if validAttachmentCredit(row.Data) || ValidPhotoCredit(core.Object(projectCredit(row).Data["photo"])) {
		t.Fatal("ordinary photos must not accept incomplete album credits")
	}
}
