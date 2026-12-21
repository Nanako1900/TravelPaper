// Package companions handles membership, invitations and removal approvals.
package companions

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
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
	for _, name := range []string{"unclaimMember", "leaveBook", "requestMemberRemoval", "cancelMemberRemoval", "approveMemberRemoval"} {
		engine.Register(name, human, changeMember)
	}
	engine.Register("setInvite", human, s.setInvite)
	engine.Register("acceptInvite", changes.Policy{HumanOnly: true, Join: true}, acceptInvite)
}

func createMember(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if len(cmd.Input) > 0 && !fields.Only(cmd.Input, "name") {
		return changes.Result{}, core.Invalid("body")
	}
	added, err := members.Add(ed, cmd.Input["name"])
	return ed.Reply(201, added, diagnostic.At("companions", "add name", err))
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
		remove, err := members.Consent(ed.View, m, cmd.Name)
		if err == nil && remove {
			err = removeMember(ed, &m)
		}
		if err != nil {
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
	withdraw := func(r core.Record, field, step string) error {
		if core.Object(r.Data[field]).String("requested_by_member_id") != member.ID {
			return nil
		}
		r.Data[field] = nil
		_, err := ed.Update(r, &r.Version, r.Data)
		return diagnostic.At("companions", step, err)
	}
	if err := withdraw(ed.Book(), "pending_deletion", "withdraw book deletion"); err != nil {
		return err
	}
	for _, other := range ed.List("member") {
		if other.ID != member.ID {
			if err := withdraw(other, "pending_removal", "withdraw member removal"); err != nil {
				return err
			}
		}
	}
	// A removed account could otherwise immediately rejoin using the link
	// it could read before removal. An unclaimed name never had access.
	if member.Data.String("status") == "removed" && member.Data["_user_id"] != nil {
		return closeActiveInvite(ed)
	}
	return nil
}
