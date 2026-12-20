package catalog

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

const refName = "[A-Za-z][A-Za-z0-9_]{0,31}"

// Use the same arguments as standalone tools except for inherited book_id,
// local item references and the stricter upload boundary for batch photos.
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
		"ref":       core.Data{"type": "string", "pattern": "^" + refName + "$"},
		"arguments": core.Data{"type": "object"},
	}, "tool", "arguments")
	op["if"] = core.Data{"required": []string{"ref"}}
	op["then"] = core.Data{"properties": core.Data{"tool": core.Data{"const": "add_item"}}}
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
	link := core.Data{"anyOf": []core.Data{id, {"type": "string", "pattern": "^[$]" + refName + "$"}}}
	input := maps.Clone(item.Input)
	switch item.Name {
	case "set_leg":
		input = legInput(link)
	case "upsert_booking":
		input = bookingInput(link)
	case "add_photo":
		input = uploadSchema(true)
		core.Object(input["properties"])["target"] = core.Data{"oneOf": []core.Data{
			object(core.Data{"type": enum("item"), "id": link}, "type", "id"),
			object(core.Data{"type": enum("book"), "id": id}, "type", "id"),
			object(core.Data{"type": enum("day"), "id": date}, "type", "id"),
		}}
	}
	required, _ := input["required"].([]string)
	required = slices.DeleteFunc(slices.Clone(required), func(k string) bool { return k == "book_id" })
	if item.Name == "add_photo" {
		required = append(required, "data_base64")
	}
	input["required"] = required
	return input
}

// Resolve only explicitly typed item links. Titles, notes, URLs, versions
// and book IDs are never interpreted as templates or client-selected IDs.
type itemRefs map[string]string

func (refs itemRefs) resolve(args core.Data, field string) error {
	if name, local := strings.CutPrefix(args.String(field), "$"); local {
		id, ok := refs[name]
		if !ok {
			return core.Invalid("ops")
		}
		args[field] = id
	}
	return nil
}

func (refs itemRefs) adapt(op core.Data, book string) (changes.Command, *attachments.Upload, error) {
	item := registry[op.String("tool")]
	args := core.Object(op["arguments"])
	if !item.batch || args == nil {
		return changes.Command{}, nil, core.Invalid("ops")
	}
	if id, ok := args["book_id"]; ok && id != book {
		return changes.Command{}, nil, core.Invalid("book_id")
	}
	if item.Name == "add_photo" {
		in, err := upload(args, true)
		if err != nil {
			return changes.Command{}, nil, err
		}
		if in.Target.String("type") == "item" {
			if err = refs.resolve(in.Target, "id"); err != nil {
				return changes.Command{}, nil, err
			}
		}
		return changes.Command{Name: item.command}, &in, nil
	}
	cmd := item.adapt(args)
	switch item.Name {
	case "add_item":
		if name := op.String("ref"); name != "" {
			if _, exists := refs[name]; exists {
				return changes.Command{}, nil, core.Invalid("ops")
			}
			cmd.ReservedID = core.NewID()
			refs[name] = cmd.ReservedID
		}
	case "set_leg":
		for _, key := range []string{"from_item_id", "to_item_id"} {
			if err := refs.resolve(cmd.Input, key); err != nil {
				return changes.Command{}, nil, err
			}
		}
	case "upsert_booking":
		if err := refs.resolve(cmd.Input, "item_id"); err != nil {
			return changes.Command{}, nil, err
		}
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
	refs := make(itemRefs)
	for i, raw := range ops {
		cmd, photo, err := refs.adapt(core.Object(raw), req.BookID)
		if err != nil {
			return changes.Result{}, err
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
