package catalog

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const refName = "[A-Za-z][A-Za-z0-9_]{0,31}"

// Keep the outer array position even for a nested argument error. A photo
// count violation points to the first excess photo in the original batch.
func invalidOperation(cause *jsonschema.ValidationError) error {
	path := cause.InstanceLocation
	if len(path) > 1 {
		if i, err := strconv.Atoi(path[1]); err == nil && i >= 0 {
			if invalidPhotoURL(cause) {
				return changes.AtOperation(i, core.Invalid("source_url"))
			}
			return changes.AtOperation(i, core.Invalid("ops"))
		}
	}
	if limit, ok := cause.ErrorKind.(*kind.MaxContains); ok && len(limit.Got) > limit.Want {
		return changes.AtOperation(limit.Got[limit.Want], core.Invalid("ops"))
	}
	return nil
}

// Branches of the batch schema wrap the field error in allOf/anyOf.
func invalidPhotoURL(cause *jsonschema.ValidationError) bool {
	path := cause.InstanceLocation
	if len(path) == 4 && path[0] == "ops" && path[2] == "arguments" && path[3] == "source_url" {
		return true
	}
	return slices.ContainsFunc(cause.Causes, invalidPhotoURL)
}

func refField() core.Data { return core.Data{"type": "string", "pattern": "^" + refName + "$"} }

// The same table controls which ID fields accept a typed reference in the
// discovery schema and which values the adapter can rewrite. Text stays literal.
var linkKind = map[string]string{
	"item_id": "item", "after": "item", "after_item_id": "item",
	"from_item_id": "item", "to_item_id": "item", "candidate_id": "candidate",
	"booking_id": "booking", "page_id": "page",
}

var creates = map[string]string{"add_item": "item", "add_candidate": "candidate", "upsert_booking": "booking", "upsert_page": "page"}

func (c catalog) operations() core.Data {
	var names []string
	for name, item := range c {
		if item.batch {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	op := object(core.Data{
		"tool":      enum(names...),
		"ref":       refField(),
		"arguments": core.Data{"type": "object"},
	}, "tool", "arguments")
	op["if"] = core.Data{"required": []string{"ref"}}
	op["then"] = core.Data{"properties": core.Data{
		"tool": enum(slices.Sorted(maps.Keys(creates))...),
		"arguments": core.Data{"not": core.Data{"anyOf": []core.Data{
			{"required": []string{"booking_id"}}, {"required": []string{"page_id"}},
		}}},
	}}
	var rules []core.Data
	for _, name := range names {
		rules = append(rules, core.Data{
			"if":   core.Data{"properties": core.Data{"tool": core.Data{"const": name}}},
			"then": core.Data{"properties": core.Data{"arguments": c[name].batchInput()}},
		})
	}
	op["allOf"] = rules
	ops := array(op, 1, 500)
	ops["contains"] = core.Data{"properties": core.Data{"tool": core.Data{"const": "add_photo"}}}
	ops["minContains"], ops["maxContains"] = 0, attachments.MaxBatchPhotos
	return ops
}

func (item entry) batchInput() core.Data {
	link := core.Data{"anyOf": []core.Data{
		id, {"type": "string", "pattern": "^[$]" + refName + "$"}, object(core.Data{"ref": refField()}, "ref"),
	}}
	input := maps.Clone(item.Input)
	if item.Name == "set_leg" {
		// The leg's constraint also requires a non-null endpoint.
		input = legInput(link)
	}
	props := maps.Clone(core.Object(input["properties"]))
	input["properties"] = props
	for key := range linkKind {
		if value := core.Object(props[key]); value != nil {
			if value["anyOf"] != nil {
				props[key] = nullable(link)
			} else {
				props[key] = link
			}
		}
	}
	switch item.Name {
	case "add_photo":
		props["target"] = photoTarget(link)
	case "add_item", "update_item":
		fields := candidateFields(false)
		fields["ref"] = refField()
		props["candidates"] = array(object(fields, "name"), 2, 6)
	}
	required, _ := input["required"].([]string)
	input["required"] = slices.DeleteFunc(slices.Clone(required), func(k string) bool { return k == "book_id" })
	allowInheritedBook(input)
	if then := core.Object(input["then"]); then["minProperties"] != nil {
		// Only the edit branch of an upsert has a minimum.
		input["then"] = maps.Clone(then)
		allowInheritedBook(core.Object(input["then"]))
	}
	return input
}

// An optional copy of the enclosing book_id must never count as an edit.
func allowInheritedBook(input core.Data) {
	if minimum, ok := input["minProperties"].(int); ok {
		input["minProperties"] = minimum - 1
		input["dependentSchemas"] = core.Data{"book_id": core.Data{"minProperties": minimum}}
	}
}

type binding struct{ kind, id string }
type batchRefs map[string]binding

func (refs batchRefs) resolve(d core.Data, key, kind string) bool {
	name, local := strings.CutPrefix(d.String(key), "$")
	if obj := core.Object(d[key]); obj != nil {
		name, local = obj.String("ref"), true
	}
	if !local {
		return true
	}
	b, ok := refs[name]
	if !ok || b.kind != kind {
		return false
	}
	d[key] = b.id
	return true
}

func (refs batchRefs) reserve(name, kind string) (string, bool) {
	if _, exists := refs[name]; exists || kind == "" {
		return "", false
	}
	id := core.NewID()
	refs[name] = binding{kind, id}
	return id, true
}

// Reserve IDs only after resolving all links, so forward and self references
// are both rejected. Reservations are local to the detached request.
func (refs batchRefs) declare(cmd *changes.Command, op core.Data) bool {
	if name := op.String("ref"); name != "" {
		kind := creates[op.String("tool")]
		id, ok := refs.reserve(name, kind)
		if !ok {
			return false
		}
		if kind == "candidate" {
			cmd.NewCandidateIDs = []string{id}
		} else {
			cmd.ReservedID = id
		}
	}
	options, _ := cmd.Input["candidates"].([]any)
	if len(options) == 0 {
		return true
	}
	cmd.NewCandidateIDs = make([]string, len(options))
	for i, raw := range options {
		option := core.Object(raw)
		if name := option.String("ref"); name != "" {
			id, ok := refs.reserve(name, "candidate")
			if !ok {
				return false
			}
			cmd.NewCandidateIDs[i] = id
			delete(option, "ref")
		}
	}
	return true
}

func (refs batchRefs) adapt(op core.Data, book string, at int) (changes.Command, *attachments.Upload, error) {
	item := registry[op.String("tool")]
	args := core.Object(op["arguments"])
	if !item.batch || args == nil {
		return changes.Command{}, nil, core.Invalid("ops")
	}
	if id, ok := args["book_id"]; ok && id != book {
		return changes.Command{}, nil, core.Invalid("book_id")
	}
	invalid := func() error { return core.Invalid(fmt.Sprintf("ops[%d]", at)) }
	if item.Name == "add_photo" {
		target := core.Object(args["target"])
		if !refs.resolve(target, "id", target.String("type")) {
			return changes.Command{}, nil, invalid()
		}
		in, err := upload(args, true)
		if err != nil {
			return changes.Command{}, nil, err
		}
		return changes.Command{Name: item.command}, &in, nil
	}
	for key, kind := range linkKind {
		if !refs.resolve(args, key, kind) {
			return changes.Command{}, nil, invalid()
		}
	}
	cmd := item.adapt(args)
	if !refs.declare(&cmd, op) {
		return changes.Command{}, nil, invalid()
	}
	return cmd, nil, nil
}

// A deployment without a file service can still accept text-only batches.
type photoBatch interface {
	ApplyWithPhotos(context.Context, changes.Request, []changes.Command, string, map[int]attachments.Upload) (changes.Result, error)
}

func batch(ctx context.Context, e *changes.Engine, files attachments.Transfer, req changes.Request, args core.Data) (changes.Result, error) {
	ops, _ := args["ops"].([]any)
	commands := make([]changes.Command, len(ops))
	photos := make(map[int]attachments.Upload)
	refs := make(batchRefs)
	for i, raw := range ops {
		cmd, photo, err := refs.adapt(core.Object(raw), req.BookID, i)
		if err != nil {
			return changes.Result{}, changes.AtOperation(i, err)
		}
		commands[i] = cmd
		if photo != nil {
			photos[i] = *photo
		}
	}
	var res changes.Result
	var err error
	if len(photos) == 0 {
		res, err = e.ApplyChanges(ctx, req, commands, args.String("summary"))
	} else if service, ok := files.(photoBatch); ok {
		res, err = service.ApplyWithPhotos(ctx, req, commands, args.String("summary"), photos)
	} else {
		return changes.Result{}, &core.Error{Code: core.Internal}
	}
	if err != nil {
		return changes.Result{}, toolError(err)
	}
	// Held groups deliberately contain no projected or provisional results.
	results, _ := core.Object(res.Body)["results"].([]any)
	for i, row := range results {
		cmd := commands[i]
		if cmd.Name == "addPhoto" {
			results[i] = metadata(core.Object(row))
		} else if row == nil && (cmd.Name == "deleteItem" || cmd.Name == "deleteExpense") {
			results[i] = deletion(cmd)
		}
	}
	return res, nil
}
