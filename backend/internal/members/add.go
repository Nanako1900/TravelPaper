package members

import (
	"cmp"
	"io/fs"
	"math"
	"slices"
	"strconv"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

const maxMembers = 12

// Ordered includes unclaimed names. Use activeOnly for a book overview.
func Ordered(v *changes.View, activeOnly bool) []core.Record {
	rows := v.List("member")
	if activeOnly {
		rows = slices.DeleteFunc(rows, func(m core.Record) bool { return m.Data.String("status") != "active" })
	}
	slices.SortStableFunc(rows, func(a, b core.Record) int {
		x, _ := core.Int64(a.Data["order"])
		y, _ := core.Int64(b.Data["order"])
		return cmp.Compare(x, y)
	})
	return rows
}

// Voters counts accounts that can actually approve a pending request.
func Voters(v *changes.View) int {
	total := 0
	for _, m := range Ordered(v, true) {
		if core.ValidID(m.Data.String("_user_id")) {
			total++
		}
	}
	return total
}

// Pending is the canonical representation of both consent requests.
func Pending(v *changes.View) core.Data {
	return core.Data{"requested_by_member_id": v.Actor.MemberID, "requested_at": v.Now}
}

// Add creates one unclaimed name. A non-empty name always comes from an
// explicit request and must not silently be changed on a collision.
func Add(ed *changes.Editor, input any) (core.Record, error) {
	name, err := Name(input)
	if err != nil {
		return core.Record{}, err
	}
	if !Available(ed.View, name, "") {
		return core.Record{}, core.Rule("member_name_taken")
	}
	return add(ed, "", name, nil)
}

// AddSelf uses the reserved creator / joiner ID. Duplicate profile names
// never silently claim an existing name.
func AddSelf(ed *changes.Editor, reserved ...string) (core.Record, error) {
	profile := ed.Actor.Account
	if profile == nil || profile.ID != ed.Actor.UserID {
		return core.Record{}, diagnostic.At("members", "read account profile", fs.ErrInvalid)
	}
	runes := []rune(cleanName(profile.DisplayName))
	for i := 1; i <= maxMembers+1; i++ {
		suffix := ""
		if i > 1 {
			suffix = "·" + strconv.Itoa(i)
		}
		// Truncating a profile to make room for the suffix can remove its
		// last visible character. Validate the prefix before appending it.
		prefix := cleanName(string(runes[:min(len(runes), 20-len([]rune(suffix)))]))
		if prefix == "" {
			prefix = "同行人"
		}
		name := prefix + suffix
		key := nameKey(name)
		if !slices.ContainsFunc(reserved, func(s string) bool { return nameKey(s) == key }) && Available(ed.View, name, "") {
			return add(ed, ed.Actor.MemberID, name, profile)
		}
	}
	return core.Record{}, core.Rule("member_limit")
}

func add(ed *changes.Editor, id, name string, user *core.User) (core.Record, error) {
	order := ed.NextMemberOrder()
	if len(Ordered(ed.View, true)) >= maxMembers || order > math.MaxInt32 {
		return core.Record{}, core.Rule("member_limit")
	}
	d := core.Data{"name": name, "order": order, "color": order - 1, "status": "active", "_user_id": nil, "avatar_url": nil, "pending_removal": nil}
	if user != nil {
		d["_user_id"] = user.ID
		d["avatar_url"] = user.AvatarURL
	}
	return ed.Create("member", id, d, "")
}
