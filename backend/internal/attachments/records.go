// Package attachments owns filing and photo attribution. All commands run
// through the book engine. No command accepts user-supplied storage keys.
package attachments

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"maps"
	"reflect"
	"strings"
	"time"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

const (
	maxPhotos   = 6
	maxVouchers = 100
)

// Register installs the same commands and projections for HTTP and MCP.
func Register(e *changes.Engine) {
	e.Register("uploadAttachment", changes.Policy{History: true}, create)
	e.Register("useAlbumPhoto", changes.Policy{History: true}, useAlbumPhoto)
	e.Register("addPhoto", changes.Policy{History: true}, create)
	e.Register("fileAttachment", changes.Policy{}, file)
	e.Register("deleteAttachment", changes.Policy{}, remove)
	e.Register("removePhoto", changes.Policy{}, remove)
	e.Project("attachment", project)
	e.Guard("attachment", guard)
}

func create(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	d := maps.Clone(c.Input)
	if c.Target != "" || c.Version != nil || !fields.Only(d, "filename", "mime", "size", "_digest", "target", "photo", "taken_at") {
		return changes.Result{}, core.Invalid("body")
	}
	if err := metadata(d); err != nil {
		return changes.Result{}, err
	}
	if value, provided := d["target"]; provided && core.Object(value) == nil {
		return changes.Result{}, core.Invalid("target")
	}
	if c.Name == "addPhoto" || c.Name == "useAlbumPhoto" {
		if d.String("mime") == "application/pdf" {
			return changes.Result{}, core.Invalid("file")
		}
		if c.Name == "useAlbumPhoto" {
			d["_source_only"] = true
		} else {
			d["photo"] = creditAtUpload(ed.View, core.Object(d["photo"]))
		}
		if !validAttachmentCredit(d) {
			return changes.Result{}, core.Invalid("photo")
		}
	} else if _, supplied := d["photo"]; supplied {
		return changes.Result{}, core.Invalid("photo")
	}
	role, owner, err := destination(ed.View, core.Object(d["target"]), core.Object(d["photo"]), "")
	if err != nil {
		return changes.Result{}, err
	}
	d["uploaded_by_member_id"], d["role"], d["visibility"] = ed.Actor.MemberID, role, visibility(owner)
	for _, k := range []string{"photo", "target", "taken_at"} {
		if _, ok := d[k]; !ok {
			d[k] = nil
		}
	}
	row, err := ed.CreateAttachment(d, c, owner)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Status: 201, Body: ed.Render(row)}, nil
}

func visibility(owner string) string {
	if owner != "" {
		return "private"
	}
	return "book"
}

func displayInfo(d core.Data) error {
	name := d.String("filename")
	if !fields.Text(name, 200) || strings.ContainsAny(name, "/\\") || strings.IndexFunc(name, unicode.IsControl) >= 0 || name == "." || name == ".." {
		return core.Invalid("filename")
	}
	if d["taken_at"] != nil {
		ts := d.String("taken_at")
		if _, err := time.Parse(time.RFC3339Nano, ts); err != nil || len(ts) < 20 || len(ts) > 30 || strings.Contains(ts, ",") || ts[10] != 'T' || ts[13] != ':' || !strings.HasSuffix(ts, "Z") {
			return core.Invalid("taken_at")
		}
	}
	return nil
}

func metadata(d core.Data) error {
	if err := displayInfo(d); err != nil {
		return err
	}
	hash, err := hex.DecodeString(d.String("_digest"))
	if err != nil || len(hash) != sha256.Size || hex.EncodeToString(hash) != d.String("_digest") || !fields.Integer(d["size"], 1, object.MaxFileBytes) {
		return core.Invalid("file")
	}
	switch d.String("mime") {
	case "image/jpeg", "image/png", "application/pdf":
		return nil
	}
	return core.Invalid("file")
}

func file(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	row, err := ed.Check("attachment", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if row.Data.String("role") != "inbox" {
		return changes.Result{}, core.Rule("attachment_already_filed")
	}
	target := core.Object(c.Input["target"])
	if !fields.Only(c.Input, "target") || target == nil {
		return changes.Result{}, core.Invalid("target")
	}
	if _, _, err = destination(ed.View, target, nil, c.Target); err != nil {
		return changes.Result{}, err
	}
	updated, err := ed.FileInbox(c.Target, c.Version, target)
	if err != nil {
		return changes.Result{}, err
	}
	return changes.Result{Body: ed.Render(updated)}, nil
}

func remove(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if len(c.Input) != 0 {
		return changes.Result{}, core.Invalid("body")
	}
	if r, ok := ed.Get("attachment", c.Target); !ok || c.Name == "removePhoto" && r.Data.String("role") != "photo" {
		return changes.Result{}, missing()
	}
	r, err := ed.Check("attachment", c.Target, c.Version)
	if err != nil {
		return changes.Result{}, err
	}
	if parent, field, used := selected(ed.View, r); used {
		data := maps.Clone(parent.Data)
		data[field] = nil
		if _, err = ed.Update(parent, &parent.Version, data); err != nil {
			return changes.Result{}, err
		}
	}
	return changes.Result{Status: 204}, ed.Delete(r, c.Version)
}

func selected(v *changes.View, r core.Record) (core.Record, string, bool) {
	target := core.Object(r.Data["target"])
	if r.Data.String("role") != "photo" || target == nil {
		return core.Record{}, "", false
	}
	parent, ok := v.Get(target.String("type"), target.String("id"))
	if target.String("type") == "candidate" {
		parent, ok = v.CandidateParent(target.String("id"))
	}
	field := "cover_photo_id"
	if parent.Kind == "day" {
		field = "photo_id"
	}
	return parent, field, ok && parent.Data.String(field) == r.ID
}

func guard(v *changes.View, before *core.Record, after core.Record) error {
	d := after.Data
	if !core.ValidID(d.String("_object")) || !core.ValidID(d.String("uploaded_by_member_id")) || metadata(d) != nil {
		return denied()
	}
	if before == nil {
		if d.String("uploaded_by_member_id") != v.Actor.MemberID {
			return denied()
		}
	} else {
		for _, key := range []string{"_object", "_digest", "mime", "size", "filename", "taken_at", "uploaded_by_member_id", "photo", "_source_only"} {
			if !reflect.DeepEqual(before.Data[key], d[key]) {
				return denied()
			}
		}
	}
	if after.DeletedAt != nil {
		if _, _, used := selected(v, after); used || before == nil || before.DeletedAt != nil {
			return missing()
		}
		return nil
	}
	photo := core.Object(d["photo"])
	if photo != nil && (!validAttachmentCredit(d) || d.String("mime") == "application/pdf") {
		return denied()
	}
	// A pending creation is still a new upload. Only a prior record
	// can restore an existing photo attached to a converted slot.
	exclude := ""
	if before != nil {
		exclude = before.ID
	}
	role, owner, err := destination(v, core.Object(d["target"]), photo, exclude)
	if err != nil {
		// A target that changed while held is no longer a valid destination.
		if problem, ok := errors.AsType[*core.Error](err); before == nil && ok && problem.Code == core.InvalidRequest {
			return missing()
		}
		return err
	}
	if role != d.String("role") || owner != after.PrivateTo || visibility(owner) != d.String("visibility") {
		return denied()
	}
	return nil
}

func denied() error  { return &core.Error{Code: core.Forbidden} }
func missing() error { return &core.Error{Code: core.NotFound} }
