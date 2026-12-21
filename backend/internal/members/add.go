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

// Approval discloses only the requesting member and time.
func Approval(raw any) any {
	if p := core.Object(raw); p != nil {
		return p.Pick("requested_by_member_id", "requested_at")
	}
	return nil
}

// Consent decides whether to execute a deletion or member removal now.
// Only a current, claimed member other than the target may cast a vote.
// Cancellation requires both the original member and account.
func Consent(v *changes.View, r core.Record, action string) (bool, error) {
	removal := r.Kind == "member"
	field, excluded := "pending_deletion", ""
	if removal {
		field, excluded = "pending_removal", r.ID
	}
	if action == "requestBookDeletion" || action == "requestMemberRemoval" {
		switch {
		case removal && r.Data["_user_id"] == nil:
			return true, nil
		case removal && core.Object(r.Data[field]) != nil, !removal && r.Data[field] != nil:
			return false, core.Rule("pending_request_exists")
		case !removal && Voters(v) == 1:
			return true, nil
		case removal && Voters(v) < 3:
			return false, &core.Error{Code: core.NeedsSecondApproval}
		}
		r.Data[field] = core.Data{"requested_by_member_id": v.Actor.MemberID, "requested_at": v.Now}
		return false, nil
	}
	id := core.Object(r.Data[field]).String("requested_by_member_id")
	author, ok := v.Get("member", id)
	account := author.Data.String("_user_id")
	if !ok || id == excluded || author.Data.String("status") != "active" || !core.ValidID(account) {
		return false, core.Rule("no_pending_request")
	}
	switch action {
	case "cancelBookDeletion", "cancelMemberRemoval":
		if id != v.Actor.MemberID || account != v.Actor.UserID {
			return false, &core.Error{Code: core.Forbidden}
		}
		r.Data[field] = nil
		return false, nil
	case "approveBookDeletion", "approveMemberRemoval":
		if id == v.Actor.MemberID || account == v.Actor.UserID || excluded == v.Actor.MemberID {
			return false, &core.Error{Code: core.NeedsSecondApproval}
		}
		return true, nil
	}
	return false, core.Invalid("operation")
}

// Add creates one unclaimed name. A non-empty name always comes from an
// explicit request and must not silently be changed on a collision.
func Add(ed *changes.Editor, input any) (core.Record, error) {
	name, err := Name(input)
	if err != nil {
		return core.Record{}, err
	}
	if err = checkAvailable(ed.View, name, ""); err != nil {
		return core.Record{}, err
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
