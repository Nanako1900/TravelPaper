package attachments

import (
	"context"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

// Upload carries one multipart or MCP upload. Remote is a fetch request
// distinct from the attribution URL in Photo. Only MCP can request a fetch.
type Upload struct {
	Filename string
	Declared string
	Data     []byte
	Remote   string
	Target   core.Data
	Photo    core.Data
	TakenAt  string

	albumID      string
	coverVersion *int64
}

// Transfer is shared by the website and the MCP tools. Upload calls read
// only after checking the writer and acquiring a processing slot. Load
// returns public metadata plus verified bytes for the current viewer.
type Transfer interface {
	Upload(ctx context.Context, req changes.Request, photo bool, read func() (Upload, error)) (changes.Result, error)
	Load(ctx context.Context, actor core.Actor, bookID, id string) (core.Data, object.File, error)
}
