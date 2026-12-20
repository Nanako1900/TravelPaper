package publicbook_test

import (
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func addPhoto(f *testkit.Fixture, kind, id, origin string) core.Record {
	return f.Seed("attachment", "", core.Data{
		"role": "photo", "visibility": "book", "mime": "image/jpeg", "size": 42, "filename": "private.jpg",
		"target": core.Data{"type": kind, "id": id}, "uploaded_by_member_id": f.Actor.MemberID, "taken_at": nil,
		"_object": core.NewID(), "_digest": fmt.Sprintf("%064x", len(f.Image.Records)),
		"photo": core.Data{"origin": origin, "source_name": "雾川", "source_url": source, "author": "阿树", "license": "CC0"},
		"urls":  core.Data{"content": "/api/v1/books/private"},
	})
}

func expectedPhoto(id, origin string) core.Data {
	return core.Data{"url": "/api/v1/public/books/" + token + "/photos/" + id, "origin": origin, "source_name": "雾川", "source_url": source, "author": "阿树", "license": "CC0"}
}

func TestOwnPhotoPublishesNullableCreditAndOnlyPermittedFiles(t *testing.T) {
	for _, fields := range [][]string{{"source_url"}, {"license"}, {"source_url", "license"}} {
		t.Run(strings.Join(fields, "-"), func(t *testing.T) {
			f := fixture()
			cover := addPhoto(f, "book", f.BookID, "own")
			stay := addPhoto(f, "item", hotel(f).ID, "own")
			want := expectedPhoto(cover.ID, "own")
			for _, k := range fields {
				core.Object(cover.Data["photo"])[k] = nil
				core.Object(stay.Data["photo"])[k] = nil
				want[k] = nil
			}
			finalize(t, f)
			revise(f, core.Key{Kind: "member", ID: f.Actor.MemberID}, func(r *core.Record) { r.Data["name"] = "团团" })
			for _, mode := range []string{"live", "final"} {
				body, files := project(t, f, mode, nil)
				equalJSON(t, body["cover_photo"], want)
				if len(files) != 1 || files[cover.ID].ID != cover.ID || list(t, list(t, body, "days")[0], "items")[0]["photo"] != nil {
					t.Fatal("nullable own credit changed stay visibility")
				}
			}
		})
	}
}

func TestPublicPhotoRejectsNullExternalAndGeneratedCredits(t *testing.T) {
	for _, origin := range []string{"external", "ai_generated"} {
		for _, k := range []string{"source_name", "author", "source_url", "license"} {
			t.Run(origin+"/"+k, func(t *testing.T) {
				f := fixture()
				cover := addPhoto(f, "book", f.BookID, origin)
				core.Object(cover.Data["photo"])[k] = nil
				body, files := project(t, f, "live", core.Data{"external_photos": true})
				if len(files) != 0 || body["cover_photo"] != nil {
					t.Fatal("incomplete attribution exposed a photo")
				}
			})
		}
	}
}

func TestOnlySelectedPhotosReturnTokenScopedURLsAndLiveFiles(t *testing.T) {
	f := fixture()
	trip := ticket(f)
	book := addPhoto(f, "book", f.BookID, "own")
	cover := addPhoto(f, "book", f.BookID, "external")
	revise(f, core.Key{Kind: "book", ID: f.BookID}, func(r *core.Record) { r.Data["cover_photo_id"] = cover.ID })
	addPhoto(f, "day", second, "own")
	day := addPhoto(f, "day", second, "ai_generated")
	revise(f, day.Key, func(r *core.Record) { r.CreatedAt = f.Now.Add(-time.Hour) })
	visible := addPhoto(f, "item", trip.ID, "own")
	addExtension(visible.Data)
	unselected := addPhoto(f, "item", trip.ID, "external")
	revise(f, unselected.Key, func(r *core.Record) { r.CreatedAt = visible.CreatedAt })
	for _, external := range []bool{false, true} {
		body, files := project(t, f, "live", core.Data{"external_photos": external})
		expected := map[string]core.Record{day.ID: f.Image.Records[day.Key], visible.ID: f.Image.Records[visible.Key]}
		if external {
			expected[cover.ID] = cover
			equalJSON(t, body["cover_photo"], expectedPhoto(cover.ID, "external"))
		} else if body["cover_photo"] != nil {
			t.Fatal("external cover or replacement exposed")
		}
		if !reflect.DeepEqual(files, expected) || files[book.ID].ID != "" || files[unselected.ID].ID != "" {
			t.Fatal("file map differs from selected, permitted live rows")
		}
		days := list(t, body, "days")
		equalJSON(t, days[1]["photo"], expectedPhoto(day.ID, "ai_generated"))
		equalJSON(t, list(t, days[0], "items")[0]["photo"], expectedPhoto(visible.ID, "own"))
	}
}

func TestRejectsInvalidOrMisboundPhotos(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*core.Record)
	}{
		{"private", func(r *core.Record) { r.PrivateTo = core.NewID() }},
		{"other book", func(r *core.Record) { r.BookID = core.NewID() }},
		{"deleted", func(r *core.Record) { r.DeletedAt = &r.UpdatedAt }},
		{"visibility", func(r *core.Record) { r.Data["visibility"] = "private" }},
		{"voucher", func(r *core.Record) { r.Data["role"] = "voucher" }},
		{"receipt", func(r *core.Record) { r.Data["role"] = "receipt" }},
		{"inbox", func(r *core.Record) { r.Data["role"] = "inbox" }},
		{"wrong target", func(r *core.Record) { core.Object(r.Data["target"])["id"] = core.NewID() }},
		{"wrong role target", func(r *core.Record) { core.Object(r.Data["target"])["type"] = "expense" }},
		{"invalid object", func(r *core.Record) { r.Data["_object"] = "private" }},
		{"invalid digest", func(r *core.Record) { r.Data["_digest"] = strings.Repeat("z", 64) }},
		{"invalid size", func(r *core.Record) { r.Data["size"] = 0 }},
		{"pdf", func(r *core.Record) { r.Data["mime"] = "application/pdf" }},
		{"invalid origin", func(r *core.Record) { core.Object(r.Data["photo"])["origin"] = "future" }},
		{"unsafe url", func(r *core.Record) { core.Object(r.Data["photo"])["source_url"] = "http://example.org/" }},
		{"malformed IPv6", func(r *core.Record) { core.Object(r.Data["photo"])["source_url"] = "https://[bad:bad]/" }},
		{"object as URL", func(r *core.Record) { core.Object(r.Data["photo"])["source_url"] = core.Data{"private": true} }},
		{"object as author", func(r *core.Record) { core.Object(r.Data["photo"])["author"] = core.Data{"private": true} }},
		{"object as license", func(r *core.Record) { core.Object(r.Data["photo"])["license"] = core.Data{"private": true} }},
		{"missing URL", func(r *core.Record) { delete(core.Object(r.Data["photo"]), "source_url") }},
		{"missing license", func(r *core.Record) { delete(core.Object(r.Data["photo"]), "license") }},
		{"embedded credentials", func(r *core.Record) { core.Object(r.Data["photo"])["source_url"] = "https://private@example.org/" }},
		{"object as name", func(r *core.Record) { core.Object(r.Data["photo"])["source_name"] = core.Data{"private": true} }},
		{"control", func(r *core.Record) { core.Object(r.Data["photo"])["source_name"] = "星原\n" }},
		{"missing attribution", func(r *core.Record) { delete(core.Object(r.Data["photo"]), "author") }},
		{"missing metadata", func(r *core.Record) { delete(r.Data, "photo") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			trip := ticket(f)
			p := addPhoto(f, "item", trip.ID, "own")
			trip.Data["cover_photo_id"] = p.ID
			revise(f, p.Key, tc.change)
			body, files := project(t, f, "live", core.Data{"external_photos": true, "stay_names": true})
			item := list(t, list(t, body, "days")[0], "items")[0]
			if len(files) != 0 || item["photo"] != nil {
				t.Fatal("unusable photo returned metadata or a file capability")
			}
		})
	}
}

func TestSelectedPhotoMustBelongToThatTarget(t *testing.T) {
	f := fixture()
	trip := ticket(f)
	cover := addPhoto(f, "book", f.BookID, "own")
	day := addPhoto(f, "day", first, "own")
	item := addPhoto(f, "item", trip.ID, "own")
	trip.Data["cover_photo_id"] = cover.ID
	f.Seed("day", first, core.Data{"photo_id": item.ID})
	revise(f, core.Key{Kind: "book", ID: f.BookID}, func(r *core.Record) { r.Data["cover_photo_id"] = day.ID })
	body, files := project(t, f, "live", nil)
	firstDay := list(t, body, "days")[0]
	if len(files) != 0 || firstDay["photo"] != nil || body["cover_photo"] != nil || list(t, firstDay, "items")[0]["photo"] != nil {
		t.Fatal("misbound attachment was public")
	}
}

func TestDayPhotoRequiresVisibleDayInBothVersions(t *testing.T) {
	for _, state := range []string{"private", "deleted", "outside trip"} {
		t.Run(state, func(t *testing.T) {
			f := fixture()
			photo := addPhoto(f, "day", last, "own")
			row := f.Seed("day", last, core.Data{"photo_id": photo.ID})
			finalize(t, f)
			switch state {
			case "private":
				revise(f, row.Key, func(r *core.Record) { r.PrivateTo = f.Actor.UserID })
			case "deleted":
				revise(f, row.Key, func(r *core.Record) { r.DeletedAt = &f.Now })
			case "outside trip":
				revise(f, core.Key{Kind: "book", ID: f.BookID}, func(r *core.Record) { r.Data["end_date"] = second })
			}
			body, files := project(t, f, "final", nil)
			if len(files) != 0 || list(t, body, "days")[2]["photo"] != nil {
				t.Fatal("unavailable current day exposed an old photo")
			}
		})
	}
}

func TestAttachmentReaderRestrictionsApplyToGeneratedPhotos(t *testing.T) {
	f := fixture()
	stay, place := hotel(f), ticket(f)
	place.Data["type"] = "sight"
	addPhoto(f, "item", stay.ID, "ai_generated")
	addPhoto(f, "item", place.ID, "ai_generated")
	body, files := project(t, f, "live", core.Data{"stay_names": true, "external_photos": true})
	items := list(t, list(t, body, "days")[0], "items")
	if len(files) != 0 || items[0]["photo"] != nil || items[1]["photo"] != nil {
		t.Fatal("restricted generated photo was public")
	}
}

func TestHiddenStayAlsoExcludesReusedFilesInEitherVersion(t *testing.T) {
	for _, key := range []string{"_object", "_digest"} {
		for _, version := range []string{"live", "before", "after"} {
			t.Run(key+version, func(t *testing.T) {
				f := fixture()
				hide := hotel(f)
				cover := addPhoto(f, "book", f.BookID, "own")
				stay := addPhoto(f, "item", hide.ID, "external")
				if version != "after" {
					stay.Data[key] = cover.Data[key]
				}
				mode := "live"
				if version != "live" {
					mode = "final"
					finalize(t, f)
					revise(f, stay.Key, func(r *core.Record) {
						switch {
						case version == "after":
							r.Data[key] = cover.Data[key]
						case key == "_digest":
							r.Data[key] = strings.Repeat("a", 64)
						default:
							r.Data[key] = core.NewID()
						}
					})
				}
				hidden, files := project(t, f, mode, core.Data{"external_photos": true})
				if hidden["cover_photo"] != nil || len(files) != 0 {
					t.Fatal("reused stay photo was visible")
				}
				shown, files := project(t, f, mode, core.Data{"stay_names": true})
				equalJSON(t, shown["cover_photo"], expectedPhoto(cover.ID, "own"))
				if len(files) != 1 || files[cover.ID].ID != cover.ID {
					t.Fatal("stay opt-in must not enable external photos")
				}
			})
		}
	}
}

func TestFinalPhotoRequiresMatchingCurrentBindingAndFile(t *testing.T) {
	f := fixture()
	trip := ticket(f)
	row := addPhoto(f, "item", trip.ID, "own")
	finalize(t, f)
	revise(f, row.Key, func(r *core.Record) { r.UpdatedAt = f.Now })
	before, files := project(t, f, "final", nil)
	equalJSON(t, list(t, list(t, before, "days")[0], "items")[0]["photo"], expectedPhoto(row.ID, "own"))
	if !reflect.DeepEqual(files[row.ID], f.Image.Records[row.Key]) {
		t.Fatal("returned old file record")
	}
	for _, tc := range []struct {
		name   string
		change func(*core.Record)
	}{
		{"object", func(r *core.Record) { r.Data["_object"] = core.NewID() }},
		{"digest", func(r *core.Record) { r.Data["_digest"] = strings.Repeat("a", 64) }},
		{"size", func(r *core.Record) { r.Data["size"] = 43 }},
		{"mime", func(r *core.Record) { r.Data["mime"] = "image/png" }},
		{"filename", func(r *core.Record) { r.Data["filename"] = "other.jpg" }},
		{"uploader", func(r *core.Record) { r.Data["uploaded_by_member_id"] = core.NewID() }},
		{"role", func(r *core.Record) { r.Data["role"] = "voucher" }},
		{"target", func(r *core.Record) { r.Data["target"] = core.Data{"type": "book", "id": f.BookID} }},
		{"origin", func(r *core.Record) { core.Object(r.Data["photo"])["origin"] = "external" }},
		{"credit", func(r *core.Record) { core.Object(r.Data["photo"])["source_name"] = "星原" }},
		{"author", func(r *core.Record) { core.Object(r.Data["photo"])["author"] = "小禾" }},
		{"license", func(r *core.Record) { core.Object(r.Data["photo"])["license"] = nil }},
		{"private", func(r *core.Record) { r.PrivateTo = f.Actor.UserID }},
		{"deleted", func(r *core.Record) { r.DeletedAt = &f.Now }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.Image.Records[row.Key] = row
			revise(f, row.Key, tc.change)
			body, files := project(t, f, "final", core.Data{"external_photos": true})
			if len(files) != 0 || list(t, list(t, body, "days")[0], "items")[0]["photo"] != nil {
				t.Fatal("old photo remained public after live record changed")
			}
		})
	}
}

func TestFinalPhotoCannotSurviveHiddenOrMissingCurrentTarget(t *testing.T) {
	f := fixture()
	trip := ticket(f)
	addPhoto(f, "item", trip.ID, "own")
	finalize(t, f)
	for _, tc := range []struct {
		name   string
		change func(*core.Record)
	}{
		{"deleted", func(r *core.Record) { r.DeletedAt = &f.Now }},
		{"stay", func(r *core.Record) { r.Data["type"] = "stay" }},
		{"private", func(r *core.Record) { r.PrivateTo = f.Actor.UserID }},
		{"outside trip", func(r *core.Record) { r.Data["date"] = "2027-01-01" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f.Image.Records[trip.Key] = trip
			revise(f, trip.Key, tc.change)
			body, files := project(t, f, "final", nil)
			if len(files) != 0 || list(t, list(t, body, "days")[0], "items")[0]["photo"] != nil {
				t.Fatal("unavailable target still exposed the old photo")
			}
		})
	}
}
