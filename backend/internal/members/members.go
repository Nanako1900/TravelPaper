// Package members handles names and the public representation of book members.
package members

import (
	"io/fs"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

// Register installs the rename command and the shared read/conflict projection.
func Register(engine *changes.Engine) {
	engine.Register("patchMember", changes.Policy{}, patchMember)
	engine.Project("member", Project)
	engine.Guard("member", guard)
}

// Project allowlists Member and PendingApproval fields. Account bindings stay
// in the stored row and in the engine's private undo images.
func Project(v *changes.View, r core.Record) core.Data {
	d := r.Data
	avatar := d["avatar_url"]
	if v != nil {
		avatar = v.MemberAvatar(r)
	}
	r.Data = core.Data{
		"name": d["name"], "status": d["status"], "order": d["order"], "color": d["color"],
		"claimed": d["_user_id"] != nil, "avatar_url": avatar, "pending_removal": nil,
	}
	if p := core.Object(d["pending_removal"]); p != nil {
		r.Data["pending_removal"] = core.Data{
			"requested_by_member_id": p["requested_by_member_id"],
			"requested_at":           p["requested_at"],
		}
	}
	return r.Public()
}

// Name counts code points after trimming ordinary spaces.
func Name(input any) (string, error) {
	name, ok := input.(string)
	name = cleanName(name)
	if !ok || name == "" || utf8.RuneCountInString(name) > 20 {
		return "", core.Invalid("name")
	}
	return name, nil
}

// Check the original string so trimming cannot hide a tab or a line break.
// An invalid profile name may fall back to a label, explicit input must fail.
func cleanName(name string) string {
	if !utf8.ValidString(name) || strings.IndexFunc(name, func(r rune) bool {
		// Emoji may contain joiners and variation selectors.
		return r == '\u200b' || unicode.In(r, unicode.Cc, unicode.Zl, unicode.Zp, unicode.Bidi_Control)
	}) >= 0 {
		return ""
	}
	if !strings.ContainsFunc(name, func(r rune) bool {
		return !unicode.IsSpace(r) && !unicode.In(r, unicode.Cf, unicode.Variation_Selector, unicode.Other_Default_Ignorable_Code_Point)
	}) {
		return ""
	}
	return strings.TrimSpace(name)
}

// Only compare these keys. Keep the display spelling, including emoji joiners.
func nameKey(name string) string {
	return strings.TrimSpace(strings.Map(func(r rune) rune {
		switch r {
		case '\u200c', '\u2060', '\ufeff', '\u034f':
			return -1
		}
		if r >= '\U000e0000' && r <= '\U000e007f' {
			return -1
		}
		return r
	}, name))
}

// Available checks active names in this book, including unclaimed ones.
// Pass an empty exceptID when adding a member.
func Available(v *changes.View, name, exceptID string) bool {
	key := nameKey(name)
	for _, r := range v.List("member") {
		if r.ID != exceptID && r.Data.String("status") == "active" && nameKey(r.Data.String("name")) == key {
			return false
		}
	}
	return true
}

func canRename(v *changes.View, target core.Record) error {
	if target.Data.String("status") != "active" {
		return &core.Error{Code: core.NotFound}
	}
	if target.Data["_user_id"] == nil {
		return nil
	}
	owner := target.Data.String("_user_id")
	if !core.ValidID(owner) {
		return diagnostic.At("members", "read account binding", fs.ErrInvalid)
	}
	if target.ID != v.Actor.MemberID || owner != v.Actor.UserID {
		return &core.Error{Code: core.Forbidden}
	}
	return nil
}

func patchMember(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	// Check edit rights before returning a conflict or validating the input.
	target, ok := ed.Get("member", cmd.Target)
	if !ok {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if err := canRename(ed.View, target); err != nil {
		return changes.Result{}, err
	}
	current, err := ed.Check("member", cmd.Target, cmd.Version)
	if err != nil {
		return changes.Result{}, diagnostic.At("members", "check version", err)
	}
	for key := range cmd.Input {
		if key != "name" {
			return changes.Result{}, core.Invalid("body")
		}
	}
	name, err := Name(cmd.Input["name"])
	if err != nil {
		return changes.Result{}, err
	}
	if !Available(ed.View, name, current.ID) {
		return changes.Result{}, core.Rule("member_name_taken")
	}
	current.Data["name"] = name
	next, err := ed.Update(current, cmd.Version, current.Data)
	if err != nil {
		return changes.Result{}, diagnostic.At("members", "update name", err)
	}
	return changes.Result{Body: ed.Render(next)}, nil
}
