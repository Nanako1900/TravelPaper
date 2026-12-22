// Package album owns private originals, independent of book history.
package album

import (
	"context"
	"errors"
	"io"
	"sync"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/capacity"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/imagebudget"
)

// Storage parts and default limits. Only the original counts against quota.
const (
	Original     = "original"
	Preview      = "preview"
	Thumb        = "thumb"
	PreviewLimit = 8 << 20
	DefaultMax   = 100_000_000
	DefaultQuota = 20_000_000_000
)

// Application error codes shared by HTTP and MCP.
const (
	VideoNotSupported  core.Code = "video_not_supported"
	PreviewNotReady    core.Code = "preview_not_ready"
	DownloadInProgress core.Code = "download_in_progress"
	UploadInProgress   core.Code = "upload_in_progress"
	ServerBusy         core.Code = "album_busy"
	DownloadLimit      core.Code = "download_limit"
)

// ErrMismatch denotes a missing or unverified original.
var ErrMismatch = errors.New("checksum mismatch")

// Capacity reports a rejected reservation. For a file limit Used is the submitted size.
type Capacity struct {
	Used, Limit int64
	File        bool
}

func (*Capacity) Error() string { return "album capacity exceeded" }

// Photo exposes only the metadata permitted by AlbumPhoto. Account and storage details stay private.
type Photo struct {
	ID                 string     `json:"id"`
	Book               string     `json:"book_id"`
	Version            int64      `json:"version"`
	Member             string     `json:"uploaded_by_member_id"`
	User               string     `json:"-"`
	Filename           string     `json:"filename"`
	MIME               string     `json:"mime"`
	Size               int64      `json:"size"`
	Hash               string     `json:"sha256"`
	Taken              *time.Time `json:"taken_at"`
	Source             string     `json:"taken_at_source"`
	Date               *string    `json:"date"`
	Item               *string    `json:"item_id"`
	Width              *int       `json:"width"`
	Height             *int       `json:"height"`
	Preview            string     `json:"preview"`
	State              string     `json:"state"`
	Deleted            *time.Time `json:"deleted_at"`
	Created            time.Time  `json:"created_at"`
	Updated            time.Time  `json:"updated_at"`
	By                 string     `json:"updated_by_member_id"`
	Auto               bool       `json:"-"`
	ClientOnly         bool       `json:"-"`
	Received           bool       `json:"-"`
	NeedsClientPreview bool       `json:"needs_client_preview"`
	Name               string     `json:"-"`
	Title              string     `json:"-"`
}

// Scope binds a request to the authenticated actor, book and optional web session digest.
type Scope struct {
	Actor       core.Actor
	Book        string
	SessionHash [32]byte
}

// Filter selects a list page or the contents of an archive.
type Filter struct {
	Date, Item, Member, Cursor                string
	Deleted, Unsorted, Uploading, WithoutItem bool
	Limit                                     int
	IDs                                       []string
	Selection                                 string
	Head                                      bool
}

// Key identifies one private object independently of its display name.
type Key struct{ Book, ID, Part string }

// Key returns the object identifier for one rendition of this photo.
func (p Photo) Key(part string) Key { return Key{p.Book, p.ID, part} }

// Files uses the existing private volume or S3 client. A negative length
// requests the whole object. Open returns a stream owned by the caller.
type Files interface {
	PutAlbum(context.Context, Key, io.Reader, int64) error
	OpenAlbum(context.Context, Key, int64, int64) (io.ReadCloser, error)
	DeleteAlbum(context.Context, Key) error
}

// Session holds freshly authorized membership and local calendar data inside one transaction.
type Session struct {
	Actor            core.Actor
	Start, End, Zone string
	Tx               Tx
}

// Tx provides book-scoped operations within the authorization transaction.
type Tx interface {
	Photo(string) (Photo, error)
	Duplicate(string) (Photo, bool, error)
	Used() (int64, error)
	Reservations() (int64, int64, error)
	Insert(Photo) (Photo, error)
	Update(Photo) (Photo, error)
	Cancel(string) error
	QueuePreview(string) error
	Issue([32]byte, [32]byte, []string) (time.Time, error)
	Redeem([32]byte, [32]byte, bool) ([]string, error)
	RecordUpload(Photo) error
	ItemDate(string) (string, error)
	List(Filter) ([]Photo, error)
	Activity(string, int) ([]core.Data, error)
	Summary() (core.Data, error)
}

// Access distinguishes read-only transactions, book edits and short-lived tickets.
type Access uint8

// Transaction modes distinguish album edits from temporary download authorizations.
const (
	Read Access = iota
	Write
	Ticket
)

// Repository authorizes using stored membership in the transaction. The
// transfer lock is per object or account, never a book lock during file I/O.
type Repository interface {
	Album(context.Context, Scope, Access, func(Session) error) error
	AlbumLock(context.Context, string, func(context.Context) error) error
	AlbumPreview(context.Context, func(context.Context, Photo) (int, int, string, error)) (bool, error)
	AlbumClean(context.Context, func(context.Context, Photo) error) error
}

// Service coordinates the book repository, object store and bounded transfer slots.
type Service struct {
	Disk          *capacity.Disk
	DB            Repository
	Files         Files
	Max, Quota    int64
	downloads     chan struct{}
	uploads       chan struct{}
	mu            sync.Mutex
	uploading     map[string]int
	decoder       chan struct{}
	clientDecoder chan struct{}
}

// New connects a private album to its existing attachment storage backend.
func New(db Repository, files Files) *Service {
	return &Service{
		DB: db, Files: files, Max: DefaultMax, Quota: DefaultQuota,
		downloads: make(chan struct{}, 8), uploads: make(chan struct{}, 8),
		uploading:     make(map[string]int),
		decoder:       imagebudget.DecoderSlot(),
		clientDecoder: make(chan struct{}, 1),
	}
}

func missing() error { return &core.Error{Code: core.NotFound} }
func busy() error    { return &core.Error{Code: ServerBusy} }
func (s *Service) access(ctx context.Context, q Scope, mode Access, fn func(Session) error) error {
	if !core.ValidID(q.Book) {
		return missing()
	}
	if s == nil || s.DB == nil {
		return &core.Error{Code: core.Internal}
	}
	return s.DB.Album(ctx, q, mode, fn)
}

// Check runs before parsing input so malformed arguments cannot probe other books.
func (s *Service) Check(ctx context.Context, q Scope) error {
	return s.access(ctx, q, Read, func(v Session) error {
		if v.Actor.Via != core.Web {
			return &core.Error{Code: core.HumanOnly}
		}
		return nil
	})
}

// Get resolves one visible photo. Unpublished records are private to the uploader.
func (s *Service) Get(ctx context.Context, q Scope, id string) (p Photo, err error) {
	err = s.access(ctx, q, Read, func(v Session) error {
		if !core.ValidID(id) {
			return missing()
		}
		var e error
		p, e = v.Tx.Photo(id)
		if e != nil {
			return e
		}
		if p.State != "ready" && (p.User != v.Actor.UserID || v.Actor.Via != core.Web) {
			return missing()
		}
		return nil
	})
	return
}

// Overview returns counts of ready photos and capacity including reservations.
func (s *Service) Overview(ctx context.Context, q Scope) (data core.Data, err error) {
	err = s.access(ctx, q, Read, func(v Session) error {
		var e error
		data, e = v.Tx.Summary()
		if e == nil {
			data["max_file_bytes"] = s.Max
			data["quota_bytes"] = s.Quota
		}
		return e
	})
	return
}

// List returns a page plus a possible lookahead row in capture order.
func (s *Service) List(ctx context.Context, q Scope, f Filter) (rows []Photo, err error) {
	err = s.access(ctx, q, Read, func(v Session) error {
		if (f.Deleted || f.Uploading) && v.Actor.Via != core.Web {
			return missing()
		}
		if e := f.Validate(); e != nil {
			return e
		}
		var e error
		rows, e = v.Tx.List(f)
		return e
	})
	return
}

// Activity lists upload windows separately from reversible changes.
func (s *Service) Activity(ctx context.Context, q Scope, cursor string, limit int) (rows []core.Data, err error) {
	err = s.access(ctx, q, Read, func(v Session) error {
		var e error
		rows, e = v.Tx.Activity(cursor, limit)
		return e
	})
	return
}

// Page trims the lookahead row and projects the narrower MCP metadata when requested.
func Page(rows []Photo, limit int, ai bool) core.Data {
	var next any
	if len(rows) > limit {
		rows = rows[:limit]
		next = photoCursor(rows[limit-1])
	}
	items := make([]any, 0, len(rows))
	for _, p := range rows {
		if ai {
			items = append(items, core.Data{"id": p.ID, "date": p.Date, "item_id": p.Item, "taken_at": p.Taken, "uploaded_by_member_id": p.Member, "preview": p.Preview})
		} else {
			items = append(items, p)
		}
	}
	return core.Data{"items": items, "next_cursor": next}
}
