package changes

import (
	"github.com/Nanako1900/TravelPaper/backend/internal/album"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// AlbumRepository exposes only the separate album transaction boundary.
func (e *Engine) AlbumRepository() album.Repository {
	db, _ := e.db.(album.Repository)
	return db
}

// SelectAlbumCover applies the registered target edit inside the attachment
// transaction. Both changes are approved or reverted through normal history.
func (ed *Editor) SelectAlbumCover(kind, id, photo string, version *int64) error {
	cmd := Command{Target: id, Version: version, Input: core.Data{primaryField(kind): photo}}
	switch kind {
	case "item":
		cmd.Name = "patchItem"
	case "day":
		cmd.Name = "patchDay"
	default:
		return core.Invalid("target")
	}
	b, ok := ed.engine.commands[cmd.Name]
	if !ok {
		return core.Invalid("target")
	}
	_, err := b.handle(ed, cmd)
	return err
}
