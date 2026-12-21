package attachments

import (
	"context"
	"maps"

	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// UseAlbumPhoto copies only the sanitized preview. No album reference, user
// identifier or private download route is saved in the public photo credit.
func (s *Service) UseAlbumPhoto(ctx context.Context, req changes.Request, id string, target core.Data, version int64) (changes.Result, error) {
	if target.String("type") != "day" && target.String("type") != "item" {
		return changes.Result{}, core.Invalid("target")
	}
	return s.Upload(ctx, req, true, func() (Upload, error) {
		data, name, e := s.Album.Cover(ctx, album.Scope{Book: req.BookID, Actor: req.Actor}, id)
		return Upload{Data: data, Filename: "cover.jpg", Declared: "image/jpeg", Target: target, albumID: id, coverVersion: &version,
			Photo: core.Data{"source_name": name, "origin": "own"}}, e
	})
}

func useAlbumPhoto(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if !core.ValidID(c.Target) || c.Version == nil {
		return changes.Result{}, core.Invalid("photo_id")
	}
	version := c.Version
	c.Target = ""
	c.Version = nil
	res, err := create(ed, c)
	if err != nil {
		return changes.Result{}, err
	}
	target := core.Object(c.Input["target"])
	err = ed.SelectAlbumCover(target.String("type"), target.String("id"), core.Object(res.Body).String("id"), version)
	if err != nil {
		return changes.Result{}, err
	}
	row := core.Object(res.Body)
	res.Body = core.Data{"id": row["id"], "version": row["version"], "origin": "own", "source_name": core.Object(c.Input["photo"]).String("source_name")}
	return res, nil
}

// A compact credit is created only by useAlbumPhoto. Incomplete legacy
// records must continue to fail validation, including during history replay.
func validAttachmentCredit(d core.Data) bool {
	p := core.Object(d["photo"])
	if d.Bool("_source_only") {
		return len(p) == 2 && p.String("origin") == "own" && p.String("source_name") != "" && validCreditInput(p)
	}
	return validStoredCredit(p)
}

// The existing attachment and public photo responses still require five
// credit fields. Supply defaults on a copy, never in stored history.
func projectCredit(r core.Record) core.Record {
	if r.Data.Bool("_source_only") && validAttachmentCredit(r.Data) {
		name := core.Object(r.Data["photo"]).String("source_name")
		r.Data = maps.Clone(r.Data)
		r.Data["photo"] = core.Data{"origin": "own", "source_name": name, "author": name, "source_url": nil, "license": nil}
	}
	return r
}
