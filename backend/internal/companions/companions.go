// Package companions handles membership, invitations and removal approvals.
package companions

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

// Service uses the configured public origin and application secret. Neither
// the origin nor the writer's identity is taken from a command's input.
type Service struct {
	PublicURL string
	Secret    string
}

// Register installs actions alongside the shared member projection and
// history guard registered by members.Register.
func (s Service) Register(engine *changes.Engine) {
	human := changes.Policy{HumanOnly: true}
	engine.Register("createMember", human, createMember)
	engine.Register("unclaimMember", human, changeMember)
	engine.Register("leaveBook", human, changeMember)
	engine.Register("requestMemberRemoval", human, changeMember)
	engine.Register("cancelMemberRemoval", human, changeMember)
	engine.Register("approveMemberRemoval", human, changeMember)
	engine.Register("setInvite", human, s.setInvite)
	engine.Register("acceptInvite", changes.Policy{HumanOnly: true, Join: true}, acceptInvite)
}

func createMember(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	for key := range cmd.Input {
		if key != "name" {
			return changes.Result{}, core.Invalid("body")
		}
	}
	added, err := members.Add(ed, cmd.Input["name"])
	if err != nil {
		return changes.Result{}, diagnostic.At("companions", "add name", err)
	}
	return changes.Result{Status: 201, Body: ed.Render(added)}, nil
}

func changeMember(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	target := cmd.Target
	if cmd.Name == "leaveBook" {
		target = ed.Actor.MemberID
	}
	m, ok := ed.Get("member", target)
	if !ok || m.Data.String("status") != "active" {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if cmd.Name == "unclaimMember" && target != ed.Actor.MemberID ||
		cmd.Name == "requestMemberRemoval" && target == ed.Actor.MemberID {
		return changes.Result{}, &core.Error{Code: core.Forbidden}
	}
	if _, err := ed.Check("member", target, cmd.Version); err != nil {
		return changes.Result{}, diagnostic.At("companions", "check member version", err)
	}
	if len(cmd.Input) != 0 {
		return changes.Result{}, core.Invalid("body")
	}
	switch cmd.Name {
	case "unclaimMember":
		m.Data["_user_id"], m.Data["avatar_url"] = nil, nil
	case "leaveBook":
		m.Data["status"] = "left"
	case "requestMemberRemoval", "cancelMemberRemoval", "approveMemberRemoval":
		if err := removal(ed, &m, cmd.Name); err != nil {
			return changes.Result{}, err
		}
	default:
		return changes.Result{}, core.Invalid("operation")
	}
	if cmd.Name == "unclaimMember" || m.Data.String("status") != "active" {
		m.Data["pending_removal"] = nil
		if err := cleanupDeparture(ed, m); err != nil {
			return changes.Result{}, err
		}
	}
	next, err := ed.Update(m, &m.Version, m.Data)
	if err != nil {
		return changes.Result{}, diagnostic.At("companions", "update member", err)
	}
	if cmd.Name == "leaveBook" && members.Voters(ed.View) == 0 {
		if err = ed.DeleteAfterDeparture(); err != nil {
			return changes.Result{}, diagnostic.At("companions", "delete book after last departure", err)
		}
	}
	if cmd.Name == "cancelMemberRemoval" {
		return changes.Result{Status: 204}, nil
	}
	return changes.Result{Body: ed.Render(next)}, nil
}

func removal(ed *changes.Editor, m *core.Record, action string) error {
	v := ed.View
	pending := core.Object(m.Data["pending_removal"])
	if action == "requestMemberRemoval" {
		if m.Data["_user_id"] == nil {
			return removeMember(ed, m)
		}
		if pending != nil {
			return core.Rule("pending_request_exists")
		}
		if members.Voters(v) < 3 {
			return &core.Error{Code: core.NeedsSecondApproval}
		}
		m.Data["pending_removal"] = members.Pending(v)
		return nil
	}
	requester := pending.String("requested_by_member_id")
	// A vote is valid only while its author remains a claimed member.
	author, ok := v.Get("member", requester)
	accountID := author.Data.String("_user_id")
	if !ok || author.Data.String("status") != "active" || !core.ValidID(accountID) || requester == m.ID {
		return core.Rule("no_pending_request")
	}
	if action == "cancelMemberRemoval" {
		if requester != v.Actor.MemberID || accountID != v.Actor.UserID {
			return &core.Error{Code: core.Forbidden}
		}
		m.Data["pending_removal"] = nil
		return nil
	}
	if requester == v.Actor.MemberID || accountID == v.Actor.UserID || m.ID == v.Actor.MemberID {
		return &core.Error{Code: core.NeedsSecondApproval}
	}
	return removeMember(ed, m)
}

func removeMember(ed *changes.Editor, m *core.Record) error {
	// Earlier versions allowed votes on unclaimed names. Retire such a vote
	// separately so undo can restore the name without restoring the vote.
	if m.Data["_user_id"] == nil && m.Data["pending_removal"] != nil {
		m.Data["pending_removal"] = nil
		cleared, err := ed.Update(*m, &m.Version, m.Data)
		if err != nil {
			return diagnostic.At("companions", "withdraw obsolete removal", err)
		}
		*m = cleared
	}
	m.Data["status"] = "removed"
	return nil
}

// A name can be claimed again by a different account. Withdraw the old
// account's votes in this same change set, before its binding disappears.
func cleanupDeparture(ed *changes.Editor, member core.Record) error {
	id := member.ID
	book := ed.Book()
	if core.Object(book.Data["pending_deletion"]).String("requested_by_member_id") == id {
		book.Data["pending_deletion"] = nil
		if _, err := ed.Update(book, &book.Version, book.Data); err != nil {
			return diagnostic.At("companions", "withdraw book deletion", err)
		}
	}
	for _, other := range ed.List("member") {
		if other.ID == id || core.Object(other.Data["pending_removal"]).String("requested_by_member_id") != id {
			continue
		}
		other.Data["pending_removal"] = nil
		if _, err := ed.Update(other, &other.Version, other.Data); err != nil {
			return diagnostic.At("companions", "withdraw member removal", err)
		}
	}
	// A removed account could otherwise immediately rejoin using the link
	// it could read before removal. An unclaimed name never had access.
	if member.Data.String("status") == "removed" && member.Data["_user_id"] != nil {
		return closeActiveInvite(ed)
	}
	return nil
}
