// Package books manages a travel book's settings, archive and deletion consent.
package books

import (
	"io/fs"
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

// Register installs the policies shared by web requests and AI connections.
func Register(engine *changes.Engine) {
	engine.Project("book", project)
	engine.Guard("book", guard)
	engine.Register("createBook", changes.Policy{CreateBook: true}, create)
	engine.Register("patchBook", changes.Policy{}, edit)
	engine.Register("archiveBook", changes.Policy{}, edit)
	engine.Register("unarchiveBook", changes.Policy{Unarchive: true}, edit)
	engine.Register("requestBookDeletion", changes.Policy{HumanOnly: true}, edit)
	engine.Register("approveBookDeletion", changes.Policy{HumanOnly: true}, edit)
	engine.Register("cancelBookDeletion", changes.Policy{HumanOnly: true, AllowDeleted: true}, edit)
}

func create(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if cmd.Target != "" {
		return changes.Result{}, core.Invalid("book_id")
	}
	if cmd.Version != nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	for field := range cmd.Input {
		if !setting(field) && field != "member_names" {
			return changes.Result{}, core.Invalid("body")
		}
	}
	names, err := companions(cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	if ed.Actor.Via != core.Web && len(names) > 0 {
		return changes.Result{}, &core.Error{Code: core.HumanOnly}
	}
	if _, err = validate(cmd.Input); err != nil {
		return changes.Result{}, err
	}
	data := maps.Clone(cmd.Input)
	delete(data, "member_names")
	data["archived"], data["pending_deletion"], data["cover_photo_id"] = false, nil, nil
	book, err := ed.Create("book", ed.BookID, data, "")
	if err != nil {
		return changes.Result{}, diagnostic.At("books", "create book", err)
	}
	// Reserve all explicit names while auto-naming the first member. A
	// matching display name must never claim someone else's place.
	if _, err = members.AddSelf(ed, names...); err != nil {
		return changes.Result{}, diagnostic.At("books", "bind first member", err)
	}
	for _, name := range names {
		if _, err = members.Add(ed, name); err != nil {
			return changes.Result{}, diagnostic.At("books", "add companion", err)
		}
	}
	return changes.Result{Status: 201, Body: ed.Render(book)}, nil
}

func companions(input core.Data) ([]string, error) {
	raw, present := input["member_names"]
	if !present {
		return nil, nil
	}
	// Support both JSON arrays and in-process callers without normalizing
	// invalid UTF-8 before the shared member-name validator sees it.
	values, _ := raw.([]any)
	if list, ok := raw.([]string); ok && list != nil && len(list) <= 11 {
		values = make([]any, len(list))
		for i, name := range list {
			values[i] = name
		}
	}
	if values == nil || len(values) > 11 {
		return nil, core.Invalid("member_names")
	}
	names := make([]string, len(values))
	for i, value := range values {
		name, err := members.Name(value)
		if err != nil {
			return nil, core.Invalid("member_names")
		}
		names[i] = name
	}
	return names, nil
}

func edit(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if cmd.Target != ed.BookID {
		return changes.Result{}, &core.Error{Code: core.NotFound}
	}
	if cmd.Name != "patchBook" && len(cmd.Input) != 0 {
		return changes.Result{}, core.Invalid("body")
	}
	if cmd.Name == "cancelBookDeletion" && ed.Book().DeletedAt != nil {
		// A cancellation that lost a race with approval must not restore
		// a book the caller never intended to restore.
		if cmd.Version != nil {
			return changes.Result{}, core.Invalid("If-Match")
		}
		restored, err := ed.RestoreBook()
		return saved(ed, restored, err)
	}
	book, err := ed.Check("book", cmd.Target, cmd.Version)
	if err != nil {
		return changes.Result{}, diagnostic.At("books", "check version", err)
	}
	switch cmd.Name {
	case "patchBook":
		if err = patch(ed.View, book.Data, cmd.Input); err != nil {
			return changes.Result{}, err
		}
	case "archiveBook", "unarchiveBook":
		book.Data["archived"] = cmd.Name == "archiveBook"
	case "requestBookDeletion", "approveBookDeletion", "cancelBookDeletion":
		remove, consentErr := consent(ed.View, book.Data, cmd.Name)
		if consentErr != nil {
			return changes.Result{}, consentErr
		}
		if remove {
			deleted, deleteErr := ed.DeleteBook(cmd.Version)
			return saved(ed, deleted, deleteErr)
		}
	default:
		return changes.Result{}, core.Invalid("operation")
	}
	next, err := ed.Update(book, cmd.Version, book.Data)
	return saved(ed, next, err)
}

func saved(ed *changes.Editor, book core.Record, err error) (changes.Result, error) {
	if err != nil {
		return changes.Result{}, diagnostic.At("books", "save book", err)
	}
	body := ed.Render(book)
	if body == nil {
		return changes.Result{}, diagnostic.At("books", "read book settings", fs.ErrInvalid)
	}
	return changes.Result{Body: body}, nil
}

// consent updates a pending request or returns true if deletion is authorized.
// Unclaimed names can take part in a trip but cannot cast a vote.
func consent(v *changes.View, data core.Data, action string) (bool, error) {
	if action == "requestBookDeletion" {
		if data["pending_deletion"] != nil {
			return false, core.Rule("pending_request_exists")
		}
		if members.Voters(v) == 1 {
			return true, nil
		}
		data["pending_deletion"] = members.Pending(v)
		return false, nil
	}
	id := core.Object(data["pending_deletion"]).String("requested_by_member_id")
	requester, ok := v.Get("member", id)
	account := requester.Data.String("_user_id")
	if !ok || requester.Data.String("status") != "active" || !core.ValidID(account) {
		return false, core.Rule("no_pending_request")
	}
	if action == "cancelBookDeletion" {
		if id != v.Actor.MemberID || account != v.Actor.UserID {
			return false, &core.Error{Code: core.Forbidden}
		}
		data["pending_deletion"] = nil
		return false, nil
	}
	if id == v.Actor.MemberID || account == v.Actor.UserID {
		return false, &core.Error{Code: core.NeedsSecondApproval}
	}
	return true, nil
}
