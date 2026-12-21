package catalog_test

import (
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/mcp/catalog"
)

func TestAttachmentSchemasRejectAmbiguousOrMissingParameters(t *testing.T) {
	f := newTrip()
	check := published(t)
	examples := f.examples()
	reject := func(name string, args core.Data, field string) {
		t.Helper()
		if check[name].Validate(core.Clone[any](f.args(name, args))) == nil {
			t.Errorf("published %s schema accepted invalid %s", name, field)
		}
		p := f.refused(t, f.me, name, args, core.InvalidRequest)
		if !slices.Equal(p.Fields, []string{field}) {
			t.Errorf("%s fields = %v, want %s", name, p.Fields, field)
		}
	}
	for name, required := range map[string]string{
		"attach_file": "filename mime", "add_photo": "filename mime source_name source_url origin target",
		"file_inbox_item": "attachment_id version target", "remove_photo": "attachment_id version", "get_attachment": "attachment_id",
	} {
		for _, key := range strings.Fields(required) {
			d := maps.Clone(examples[name])
			delete(d, key)
			reject(name, d, key)
		}
	}
	for _, name := range []string{"file_inbox_item", "remove_photo"} {
		d := maps.Clone(examples[name])
		d["version"] = 0
		reject(name, d, "version")
	}
	file := fileInput()
	file["source_url"] = photoInput()["source_url"]
	reject("attach_file", file, "arguments")
	file = fileInput()
	delete(file, "data_base64")
	reject("attach_file", file, "arguments")
	file["source_url"] = "http://example.invalid"
	reject("attach_file", file, "source_url")
}

func TestAttachmentFieldsAndDestinationsMatchDiscovery(t *testing.T) {
	f := newTrip()
	check := published(t)
	for _, tc := range []struct {
		tool, key string
		values    []any
	}{
		{"list_inbox", "limit", []any{0, 101}},
		{"get_attachment", "attachment_id", []any{"", "x"}},
		{"attach_file", "mime", []any{"", "text/html"}},
		{"attach_file", "filename", []any{" ", strings.Repeat("雾", 201)}},
		{"attach_file", "taken_at", []any{"2026-12-28T08:00:00+01:00", "2026-02-31T08:00:00Z"}},
		{"attach_file", "data_base64", []any{nil, []any{}, 1, ""}},
		{"attach_file", "target", []any{nil, target("day", first), target("item", first)}},
		{"file_inbox_item", "target", []any{target("book", f.BookID), core.Data{"type": "expense"}, core.Data{"type": "expense", "id": core.NewID(), "extra": true}}},
		{"add_photo", "target", []any{target("day", f.BookID), target("book", first), target("day", "2026-02-29"), target("booking", core.NewID())}},
		{"add_photo", "source_url", []any{"http://example.invalid/", "https://a@example.invalid/", "https://example.invalid/ "}},
		{"add_photo", "source_name", []any{nil, " ", strings.Repeat("星", 201)}},
		{"add_photo", "mime", []any{"application/pdf", "image/svg+xml"}},
		{"add_photo", "origin", []any{"other", nil}},
	} {
		for _, bad := range tc.values {
			d := f.examples()[tc.tool]
			d[tc.key] = bad
			if check[tc.tool].Validate(core.Clone[any](f.args(tc.tool, d))) == nil {
				t.Errorf("%s schema accepted invalid %s", tc.tool, tc.key)
			}
			p := f.refused(t, f.me, tc.tool, d, core.InvalidRequest)
			if !slices.Equal(p.Fields, []string{tc.key}) {
				t.Errorf("%s invalid fields %v, want %s", tc.tool, p.Fields, tc.key)
			}
		}
	}
}

func TestAttachmentDiscoveryAcceptsSupportedTypesAndTargets(t *testing.T) {
	f := newTrip()
	check := published(t)
	validate := func(name string, args core.Data) {
		t.Helper()
		if err := check[name].Validate(core.Clone[any](f.args(name, args))); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	for _, mime := range []string{"image/jpeg", "image/gif", "image/webp", "image/png", "application/octet-stream", "application/pdf"} {
		file := fileInput()
		file["mime"] = mime
		for _, kind := range []string{"item", "booking", "expense"} {
			file["target"] = target(kind, core.NewID())
			validate("attach_file", file)
		}
		if mime != "application/pdf" {
			photo := photoInput()
			photo["mime"] = mime
			for _, dst := range []core.Data{target("book", f.BookID), target("item", core.NewID()), target("candidate", core.NewID()), target("day", first)} {
				photo["target"] = dst
				for _, origin := range []string{"own", "external", "ai_generated"} {
					photo["origin"] = origin
					validate("add_photo", photo)
				}
			}
		}
	}
}

func TestPhotoSelectionSchemasOnlyAllowEditingTheMatchingField(t *testing.T) {
	f := newTrip()
	check := published(t)
	validate := func(name string, args core.Data, invalid string) {
		t.Helper()
		err := check[name].Validate(core.Clone[any](f.args(name, args)))
		if (err != nil) != (invalid != "") {
			t.Fatalf("%s schema, expected invalid field %q, got %v", name, invalid, err)
		}
		if invalid != "" {
			p := f.refused(t, f.me, name, args, core.InvalidRequest)
			if !slices.Equal(p.Fields, []string{invalid}) {
				t.Fatalf("%s fields = %v, want %s", name, p.Fields, invalid)
			}
		}
	}
	for _, tc := range []struct {
		tool, field, wrong string
		base               core.Data
	}{
		{"update_item", "cover_photo_id", "photo_id", core.Data{"item_id": core.NewID(), "version": 1}},
		{"set_day", "photo_id", "cover_photo_id", core.Data{"date": first, "version": 0}},
	} {
		for _, value := range []any{core.NewID(), nil} {
			args := maps.Clone(tc.base)
			args[tc.field] = value
			validate(tc.tool, args, "")
			validate("apply_changes", ops(op(tc.tool, args)), "")
			args[tc.wrong] = value
			validate(tc.tool, args, "arguments")
			validate("apply_changes", ops(op(tc.tool, args)), "ops")
		}
		bad := maps.Clone(tc.base)
		bad[tc.field] = first
		validate(tc.tool, bad, tc.field)
		validate("apply_changes", ops(op(tc.tool, bad)), "ops")
	}
	for _, value := range []any{core.NewID(), nil} {
		create := addItem()
		create["cover_photo_id"] = value
		validate("add_item", create, "arguments")
		validate("apply_changes", ops(op("add_item", create)), "ops")
	}
}

func TestAttachmentRestoreSchemaRequiresIDAndOnlyAllowsRole(t *testing.T) {
	f := newTrip()
	const name = "restore_change"
	check := published(t)[name]
	base := core.Data{"from": core.NewID(), "entity": "attachment", "entity_id": core.NewID(), "version": 0}
	for _, withRole := range []bool{false, true} {
		args := maps.Clone(base)
		if withRole {
			args["field"] = "role"
		}
		if err := check.Validate(core.Clone[any](f.args(name, args))); err != nil {
			t.Fatal(err)
		}
	}
	reject := func(args core.Data, key string) {
		t.Helper()
		if check.Validate(core.Clone[any](f.args(name, args))) == nil {
			t.Fatalf("restore_change accepted invalid %s", key)
		}
		f.refused(t, f.me, name, args, core.InvalidRequest)
	}
	invalid := core.Data{"field": "target", "date": first, "entity": "photo", "entity_id": first, "version": -1, "attachment_id": core.NewID()}
	for key, value := range invalid {
		args := maps.Clone(base)
		args[key] = value
		reject(args, key)
	}
	for key := range base {
		args := maps.Clone(base)
		delete(args, key)
		reject(args, key)
	}
}

func TestFileToolsWithoutConfiguredServiceFailClosed(t *testing.T) {
	f := newTrip()
	f.files = nil
	for _, name := range []string{"attach_file", "add_photo", "get_attachment"} {
		f.refused(t, f.me, name, f.examples()[name], core.Internal)
	}
	rows(t, f.ok(t, "list_inbox", nil, 200), "items", 0)
}

// Simulate a command that clears a selected photo and then deletes the
// item. The adapter must preserve the version returned by the command.
func deleteWithCover(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	r, err := ed.Check("item", cmd.Target, cmd.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if r.Data["cover_photo_id"] == nil {
		return changes.Result{Status: 204}, ed.Delete(r, cmd.Version)
	}
	r.Data["cover_photo_id"] = nil
	r, err = ed.Update(r, cmd.Version, r.Data)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 204, Body: core.Data{"id": cmd.Target, "deleted": true, "version": r.Version + 1}}, ed.Delete(r, &r.Version)
}

func TestDeletionPreservesCommandVersionSingleAndBatch(t *testing.T) {
	for _, batched := range []bool{false, true} {
		f := testkit.New()
		f.Engine.Register("deleteItem", changes.Policy{}, deleteWithCover)
		item := f.Seed("item", "", core.Data{"title": "雾川", "cover_photo_id": core.NewID()})
		actor := core.Actor{Via: core.MCP, UserID: f.Actor.UserID, AIConnectionID: core.NewID(),
			Connection: &core.Connection{BookIDs: []string{f.BookID}, Write: true}}
		name, args := "remove_item", core.Data{"item_id": item.ID, "version": item.Version}
		wantOps := 2
		plain := f.Seed("item", "", core.Data{"title": "星原"})
		if batched {
			wantOps++
			name, args = "apply_changes", ops(op(name, args), op(name, core.Data{"item_id": plain.ID, "version": plain.Version}))
		}
		args["book_id"] = f.BookID
		res, err := catalog.Call(t.Context(), f.Engine, nil, actor, name, args)
		if err != nil || !core.ValidID(res.GroupID) || len(f.Image.Groups[res.GroupID].Ops) != wantOps {
			t.Fatal("unexpected deletion result", err)
		}
		d := body(res.Result)
		if batched {
			results := rows(t, d, "results", 2)
			if !results[1].Bool("deleted") || results[1]["id"] != plain.ID {
				t.Fatal("missing fallback receipt", results[1])
			}
			number(t, results[1], "version", 2)
			d = results[0]
		}
		if !d.Bool("deleted") || d["id"] != item.ID {
			t.Fatal(name, d)
		}
		number(t, d, "version", 3)
	}
}

func TestOwnPhotoSchemaRequiresBytesInSingleAndBatchUploads(t *testing.T) {
	f := newTrip()
	schema := published(t)
	inspect := func(p core.Data, valid bool) {
		t.Helper()
		for name, input := range map[string]core.Data{"add_photo": p, "apply_changes": ops(op("add_photo", p))} {
			err := schema[name].Validate(core.Clone[any](f.args(name, input)))
			if (err == nil) != valid {
				t.Errorf("%s schema expected valid=%v: %v", name, valid, err)
			}
			if !valid {
				f.refused(t, f.me, name, input, core.InvalidRequest)
			}
		}
	}
	own := fileInput()
	own["target"] = target("day", first)
	own["origin"] = "own"
	inspect(own, true)
	own["source_url"], own["source_name"] = nil, nil
	inspect(own, true)
	delete(own, "data_base64")
	inspect(own, false)
	delete(own, "source_url")
	inspect(own, false)
	own["source_url"] = "https://example.invalid/file.png"
	inspect(own, false)
	own["data_base64"] = fileInput()["data_base64"]
	inspect(own, true)
	for _, origin := range []string{"external", "ai_generated"} {
		p := photoInput()
		p["origin"] = origin
		inspect(p, true)
		delete(p, "data_base64")
		inspect(p, true)
		for _, k := range []string{"source_name", "source_url"} {
			without := maps.Clone(p)
			delete(without, k)
			inspect(without, false)
			without[k] = nil
			inspect(without, false)
		}
	}
}
