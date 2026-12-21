package catalog

import (
	"context"
	"errors"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func (c catalog) album() {
	c.read("get_album", scoped(paged(core.Data{
		"date": date, "item_id": id, "member_id": id, "without_item": boolean, "unsorted": boolean,
	})))
	dest := object(core.Data{
		"type": enum("day", "item"),
		"id":   core.Data{"anyOf": []core.Data{date, id}},
	}, "type", "id")
	dest["if"] = core.Data{"properties": core.Data{"type": core.Data{"const": "day"}}}
	dest["then"] = core.Data{"properties": core.Data{"id": date}}
	dest["else"] = core.Data{"properties": core.Data{"id": id}}
	c.single("use_album_photo", "useAlbumPhoto", "photo_id", scoped(core.Data{"photo_id": id, "target": dest, "version": initialVersion}, "photo_id", "target", "version"), true)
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
