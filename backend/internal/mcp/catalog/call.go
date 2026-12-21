package catalog

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
)

// Result keeps JPEG previews separate from the structured tool response.
type Result struct {
	changes.Result
	Pages [][]byte `json:"-"`
}

// Call accepts only the authenticated MCP principal. Authorization for each
// book and each record remains inside the engine's read or write transaction.
func Call(ctx context.Context, e *changes.Engine, files attachments.Transfer, actor core.Actor, name string, args core.Data) (Result, error) {
	if actor.Via != core.MCP || actor.Connection == nil || !core.ValidID(actor.UserID) || !core.ValidID(actor.AIConnectionID) {
		return Result{}, &core.Error{Code: core.Unauthenticated}
	}
	if HumanOnly(name) {
		return Result{}, &core.Error{Code: core.HumanOnly}
	}
	item, ok := registry[name]
	if !ok {
		return Result{}, core.Invalid("tool")
	}
	args, err := item.arguments(args)
	if err != nil {
		return Result{}, err
	}
	req := changes.Request{Actor: actor, BookID: args.String("book_id")}
	if name == "get_album" || name == "use_album_photo" {
		return albumTool(ctx, e, files, req, name, args)
	}
	if IsUpload(name) || name == "get_attachment" {
		return transfer(ctx, files, req, name, args)
	}
	res, err := item.run(ctx, e, files, req, args)
	if name == "file_inbox_item" || name == "remove_photo" {
		return fileResult(res, err)
	}
	return Result{Result: res}, err
}

func (item entry) run(ctx context.Context, e *changes.Engine, files attachments.Transfer, req changes.Request, args core.Data) (changes.Result, error) {
	if item.ReadOnly {
		return read(ctx, e, req.Actor, item.Name, args)
	}
	if item.Name == "apply_changes" {
		return batch(ctx, e, files, req, args)
	}
	cmd := item.adapt(args)
	res, err := e.Execute(ctx, req, cmd)
	if err != nil {
		return changes.Result{}, toolError(err)
	}
	if res.Status == 204 && res.Body == nil {
		res.Body = deletion(cmd)
	}
	return res, nil
}

func (item entry) arguments(args core.Data) (core.Data, error) {
	raw := make(map[string]any, len(args))
	for key, value := range args {
		field, err := normalize(value, 1)
		if err != nil {
			if item.Name == "apply_changes" && key == "ops" {
				return nil, changes.KeepOperation(err, core.Invalid("ops"))
			}
			if core.Object(item.Input["properties"])[key] != nil {
				return nil, core.Invalid(key)
			}
			return nil, core.Invalid("arguments")
		}
		raw[key] = field
	}
	if err := checkHumanAction(item.Name, raw); err != nil {
		return nil, err
	}
	if err := item.validator.Validate(raw); err != nil {
		return nil, item.invalid(err)
	}
	return raw, nil
}

// Report only property names from our schema, never input values, unknown
// user-supplied keys or the validator's diagnostic text.
func (item entry) invalid(err error) error {
	var fields []string
	if problem, ok := errors.AsType[*jsonschema.ValidationError](err); ok {
		for _, cause := range problem.Causes {
			if path := cause.InstanceLocation; len(path) != 0 {
				if item.Name == "apply_changes" && path[0] == "ops" {
					if opErr := invalidOperation(cause); opErr != nil {
						return opErr
					}
				}
				if core.Object(item.Input["properties"])[path[0]] != nil {
					fields = append(fields, path[0])
				}
				continue
			}
			switch reason := cause.ErrorKind.(type) {
			case *kind.Required:
				fields = append(fields, reason.Missing...)
			case *kind.DependentRequired:
				fields = append(fields, reason.Missing...)
			}
		}
	}
	if len(fields) == 0 {
		return core.Invalid("arguments")
	}
	slices.Sort(fields)
	return core.Invalid(slices.Compact(fields)...)
}

// The engine uses the web header name for missing versions. The MCP field is
// always version, including for natural keys whose existence only it knows.
func toolError(err error) error {
	if problem, ok := errors.AsType[*core.Error](err); ok && problem.Code == core.InvalidRequest && slices.Contains(problem.Fields, "If-Match") {
		return changes.KeepOperation(err, core.Invalid("version"))
	}
	return err
}

var errValue = errors.New("invalid argument value")

// JSON Schema treats 1.0 and 1e0 as integers. Keep the stricter money and
// version contract, and normalize named Go maps for the schema validator.
func normalize(value any, depth int) (any, error) {
	if depth > 32 {
		return nil, errValue
	}
	if obj := core.Object(value); obj != nil {
		out := make(map[string]any, len(obj))
		for k, field := range obj {
			child, err := normalize(field, depth+1)
			if err != nil {
				return nil, err
			}
			out[k] = child
		}
		return out, nil
	}
	switch v := value.(type) {
	case nil, bool:
		return value, nil
	case string:
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return nil, errValue
		}
		return v, nil
	case []any:
		return values(v, depth)
	case []core.Data:
		return values(v, depth)
	case []string:
		return values(v, depth)
	}
	if n, ok := core.Int64(value); ok {
		return n, nil
	}
	return nil, errValue
}

func values[T any](list []T, depth int) (any, error) {
	if list == nil {
		return nil, nil
	}
	out := make([]any, len(list))
	for i, elem := range list {
		child, err := normalize(elem, depth+1)
		if err != nil {
			// Only the outer ops array can supply an operation index.
			if depth == 1 {
				return nil, changes.AtOperation(i, err)
			}
			return nil, err
		}
		out[i] = child
	}
	return out, nil
}

// Report the same human-only refusal for a reserved action embedded in a
// valid tool or a batch. No user text is treated as another tool call.
func checkHumanAction(name string, args core.Data) error {
	var denied bool
	switch name {
	case "create_snapshot":
		denied = args["kind"] == "final" || args.Bool("final") || args.Bool("set_final") || args.Bool("is_current_final")
	case "restore_change":
		_, scopes := args["scopes"]
		denied = scopes || args["snapshot_id"] != nil || args["entity"] == "book" || args["entity"] == "member" ||
			args["entity"] == "transfer" && args["field"] == "status"
	case "mark_transfer_sent":
		denied = args["status"] == "confirmed" || args.Bool("confirmed") || args.Bool("confirm")
	case "apply_changes":
		ops, _ := args["ops"].([]any)
		for i, raw := range ops {
			op := core.Object(raw)
			tool := op.String("tool")
			if HumanOnly(tool) || checkHumanAction(tool, core.Object(op["arguments"])) != nil {
				return changes.AtOperation(i, &core.Error{Code: core.HumanOnly})
			}
		}
	}
	if denied {
		return &core.Error{Code: core.HumanOnly}
	}
	return nil
}

func (item entry) adapt(args core.Data) changes.Command {
	d := maps.Clone(args)
	cmd := changes.Command{Name: item.command, Target: d.String(item.target)}
	if value, ok := core.Int64(d["version"]); ok {
		cmd.Version = &value
	}
	delete(d, "version")
	delete(d, "book_id")
	delete(d, item.target)
	switch item.Name {
	case "update_candidate", "remove_candidate":
		cmd.CandidateID = d.String("candidate_id")
		delete(d, "candidate_id")
	case "choose_candidate":
		if d["candidate_id"] == nil {
			cmd.Name = "cancelChoice"
			delete(d, "candidate_id")
		}
	case "upsert_page":
		if cmd.Target != "" {
			cmd.Name = "patchPage"
		}
	case "upsert_booking":
		if cmd.Target != "" {
			cmd.Name = "patchBooking"
		}
	case "set_place":
		d = core.Data{"place": d}
	case "set_tax_refund":
		if _, nested := d["tax_refund"]; !nested {
			d = core.Data{"tax_refund": d}
		}
	case "set_leg":
		// A missing endpoint means the stay. The shared PUT handler requires
		// explicit nulls to distinguish them from malformed IDs.
		for _, k := range []string{"from_item_id", "to_item_id"} {
			if _, specified := d[k]; !specified {
				d[k] = nil
			}
		}
	}
	cmd.Input = d
	return cmd
}

// A delete without its own receipt appends just one tombstone. A command
// that also clears a cover supplies the actual version in its own receipt.
func deletion(cmd changes.Command) core.Data {
	return core.Data{"id": cmd.Target, "version": *cmd.Version + 1, "deleted": true}
}
