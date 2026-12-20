package attachments

import (
	"context"
	"net/url"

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
	origin, err := url.Parse(s.Album.Origin)
	if err != nil || origin.Host == "" {
		origin = &url.URL{Host: "example.invalid"}
	}
	origin.Scheme = "https"
	origin.Path = "/"
	return s.Upload(ctx, req, true, func() (Upload, error) {
		data, name, e := s.Album.Cover(ctx, album.Scope{Book: req.BookID, Actor: req.Actor}, id)
		return Upload{Data: data, Filename: "cover.jpg", Declared: "image/jpeg", Target: target, albumID: id, coverVersion: &version,
			Photo: core.Data{"source_name": name, "source_url": origin.String(), "author": name, "license": "自摄", "origin": "own"}}, e
	})
}

func useAlbumPhoto(ed *changes.Editor, c changes.Command) (changes.Result, error) {
	if !core.ValidID(c.Target) || c.Version == nil {
		return changes.Result{}, core.Invalid("photo_id")
	}
	version := c.Version
	c.Name = "addPhoto"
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
