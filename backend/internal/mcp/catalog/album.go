package catalog

import (
	"context"
	"errors"
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (c catalog) album() {
	described := func(schema core.Data, description string) core.Data {
		out := maps.Clone(schema)
		out["description"] = description
		return out
	}
	book := described(id, "Book ID from list_books. The connection must include this book.")
	filters := paged(core.Data{
		"book_id":      book,
		"date":         described(date, "Local album date in YYYY-MM-DD form. Omit when requesting unsorted photos."),
		"item_id":      described(id, "Itinerary item ID from get_day. Omit when requesting unsorted photos."),
		"member_id":    described(id, "Member ID of the uploader, as shown in get_book."),
		"without_item": described(boolean, "With date, return only photos that have no itinerary item. Omit item_id and unsorted."),
		"unsorted":     described(boolean, "Set true to return only photos with no assigned day."),
	})
	filters["limit"] = described(core.Object(filters["limit"]), "Photos per page, from 1 through 100. Defaults to 20.")
	c.read("get_album", `Find photos for a journal or a cover. Returns whole-book counts and a page of photo metadata in capture order.
Use the same filters and next_cursor to continue. For example, pass book_id and item_id to find photos of a stop.
Only completed photos appear. No files or download links are returned. A book outside the connection returns not_found.`, object(filters, "book_id"))
	dest := object(core.Data{
		"type": described(enum("day", "item"), "Choose day for a local date or item for an itinerary entry."),
		"id":   described(core.Data{"anyOf": []core.Data{date, id}}, "Local date for a day, or itinerary item ID for an item."),
	}, "type", "id")
	dest["if"] = core.Data{"properties": core.Data{"type": core.Data{"const": "day"}}}
	dest["then"] = core.Data{"properties": core.Data{"id": described(date, "Local date in YYYY-MM-DD form.")}}
	dest["else"] = core.Data{"properties": core.Data{"id": described(id, "Itinerary item ID from get_day.")}}
	c.single("use_album_photo", "useAlbumPhoto", "photo_id", `Set a day or item cover from a ready album preview. This creates a separate photo in an undoable change set.
For example, choose a photo from get_album, read the target with get_day, then pass its version. Send this tool separately from apply_changes.
If preview_not_ready is returned, check the preview status later. On version_conflict read the target again. A held change requires human approval.`, object(core.Data{
		"book_id":  book,
		"photo_id": described(id, "Album photo ID from get_album with preview set to ready."),
		"target":   described(dest, "Day or item in this book whose primary photo will change."),
		"version":  described(initialVersion, "Current target version from get_day. Use zero for a day that has never been edited."),
	}, "book_id", "photo_id", "target", "version"), true)
}

func albumTool(ctx context.Context, e *changes.Engine, files attachments.Transfer, req changes.Request, name string, args core.Data) (Result, error) {
	// Authorize even when a deployment has no album store configured.
	if err := e.Read(ctx, req.Actor, req.BookID, func(v *changes.View) error {
		_, err := core.Authorize(v.Actor, core.Access{BookID: v.BookID, Write: name == "use_album_photo", Archived: v.Book().Data.Bool("archived")}, v.List("member"))
		return err
	}); err != nil {
		return Result{}, err
	}
	svc, ok := files.(*attachments.Service)
	if !ok || svc == nil || svc.Album == nil {
		return Result{}, &core.Error{Code: core.Internal}
	}
	if name == "get_album" {
		scope := album.Scope{Actor: req.Actor, Book: req.BookID}
		f := album.Filter{Date: args.String("date"), Item: args.String("item_id"), Member: args.String("member_id"), Unsorted: args.Bool("unsorted"), WithoutItem: args.Bool("without_item"), Limit: limit(args), Cursor: args.String("cursor")}
		summary, err := svc.Album.Overview(ctx, scope)
		if err != nil {
			return Result{}, err
		}
		rows, err := svc.Album.List(ctx, scope, f)
		if err != nil {
			return Result{}, err
		}
		body := album.Page(rows, f.Limit, true)
		body["summary"] = summary
		return Result{Result: changes.Result{Status: 200, Body: body}}, nil
	}
	n, _ := core.Int64(args["version"])
	res, err := svc.UseAlbumPhoto(ctx, req, args.String("photo_id"), core.Object(args["target"]), n)
	if err != nil {
		if p, ok := errors.AsType[*core.Error](err); ok && p.Code == core.VersionConflict {
			return Result{}, &core.Error{Code: p.Code, Current: selectFields(core.Object(p.Current), "id", "date", "version")}
		}
		return Result{}, toolError(err)
	}
	if res.Status != 202 {
		res.Body = selectFields(core.Object(res.Body), "id", "version")
	}
	return Result{Result: res}, nil
}
