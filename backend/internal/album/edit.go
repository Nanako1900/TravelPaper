package album

import (
	"cmp"
	"context"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

var mimePattern = regexp.MustCompile(`^[a-zA-Z0-9.+_-]+/[a-zA-Z0-9.+_-]+$`)

// An image suffix is a fallback for unrecognized content, never a MIME
// override. Keep the upload allowlist and preview hints in one place.
func imageSuffix(filename string) string {
	ext := strings.ToLower(path.Ext(filename))
	switch ext {
	case ".jpg", ".jpeg", ".jpe":
		return "image/jpeg"
	case ".heic", ".heif", ".gif", ".png", ".webp":
		return "image/" + ext[1:]
	case ".tiff", ".tif":
		return "image/tiff"
	case ".avif", ".jxl", ".bmp", ".dng", ".raw", ".cr2", ".cr3", ".nef", ".nrw", ".arw", ".orf", ".raf", ".rw2", ".pef", ".srw",
		".crw", ".3fr", ".iiq", ".erf", ".mrw", ".x3f", ".sr2", ".kdc":
		return "application/octet-stream"
	}
	return ""
}

func previewHint(p Photo, declared string) (bool, error) {
	declared = strings.ToLower(declared)
	if strings.HasPrefix(declared, "video/") || declared == "application/mp4" {
		return false, &core.Error{Code: VideoNotSupported}
	}
	switch strings.ToLower(path.Ext(strings.TrimRight(p.Filename, " ."))) {
	case ".mp4", ".mov", ".avi", ".webm", ".m4v", ".mkv", ".mpg", ".mpeg", ".3gp", ".wmv", ".flv", ".mts", ".m2ts", ".ogv":
		return false, &core.Error{Code: VideoNotSupported}
	}
	typ := cmp.Or(imageSuffix(p.Filename), declared)
	// A declaration can warn us about a more expensive codec, but it
	// cannot turn a RAW suffix into a supported image.
	return needsPreview(p, typ) || strings.HasPrefix(declared, "image/") && needsPreview(p, declared), nil
}

// Validate checks album filters before any row lookup.
func (f Filter) Validate() error {
	if f.Date != "" && !fields.Date(f.Date) || f.Unsorted && (f.Item != "" || f.Date != "") {
		return core.Invalid("date")
	}
	if f.Item != "" && !core.ValidID(f.Item) {
		return core.Invalid("item_id")
	}
	if f.Member != "" && !core.ValidID(f.Member) {
		return core.Invalid("member_id")
	}
	if f.WithoutItem && (f.Date == "" || f.Item != "") || f.Uploading && f.Deleted {
		return core.Invalid("query")
	}
	if f.Limit < 0 || f.Limit > 100 {
		return core.Invalid("limit")
	}
	return nil
}

func registration(in core.Data) (Photo, error) {
	p := Photo{Filename: in.String("filename"), Hash: in.String("sha256"), Source: "none", Auto: true}
	if !fields.Only(in, "filename", "sha256", "size", "taken_at", "date", "item_id", "declared_mime", "width", "height") {
		return p, core.Invalid("body")
	}
	if !fields.String(p.Filename, 255) || p.Filename == "." || p.Filename == ".." || strings.ContainsAny(p.Filename, "/\\") || strings.IndexFunc(p.Filename, func(r rune) bool { return unicode.IsControl(r) || unicode.Is(unicode.Cf, r) }) >= 0 {
		return p, core.Invalid("filename")
	}
	_, w := in["width"]
	_, h := in["height"]
	if w || h {
		width, validWidth := core.Int64(in["width"])
		height, validHeight := core.Int64(in["height"])
		if !validWidth || !validHeight || width < 1 || width > maxEdge || height < 1 || height > maxEdge || !validAspect(int(width), int(height)) {
			return p, core.Invalid("width", "height")
		}
		p.Width, p.Height = new(int(width)), new(int(height))
	}
	declared := in.String("declared_mime")
	if _, ok := in["declared_mime"]; ok && (len(declared) > 127 || !mimePattern.MatchString(declared)) {
		return p, core.Invalid("declared_mime")
	}
	size, ok := core.Int64(in["size"])
	if !ok || size < 1 || size > fields.MaxAmount {
		return p, core.Invalid("size")
	}
	p.Size = size
	hint, err := previewHint(p, declared)
	if err != nil {
		return p, err
	}
	p.NeedsClientPreview = hint
	if !fields.Digest(p.Hash) {
		return p, core.Invalid("sha256")
	}
	if _, ok := in["taken_at"]; ok {
		raw := in.String("taken_at")
		ts, err := time.Parse(time.RFC3339Nano, raw)
		if err != nil || !strings.HasSuffix(raw, "Z") || len(raw) > 30 || strings.Contains(raw, ",") {
			return p, core.Invalid("taken_at")
		}
		p.Taken = &ts
		p.Source = "client"
	}
	return p, nil
}

// Register reserves capacity under the book lock or returns the uploader's existing photo.
func (s *Service) Register(ctx context.Context, q Scope, in core.Data) (out Photo, created bool, err error) {
	err = s.access(ctx, q, Write, func(v Session) error {
		p, e := registration(in)
		if e != nil {
			return e
		}
		var exists bool
		out, exists, e = v.Tx.Duplicate(p.Hash)
		if exists || e != nil {
			return e
		}
		used, e := v.Tx.Used()
		if e != nil {
			return e
		}
		if p.Size > s.Max {
			return &Capacity{p.Size, s.Max, true}
		}
		if p.Size > s.Quota-used {
			return &Capacity{used, s.Quota, false}
		}
		count, reserved, e := v.Tx.Reservations()
		if e != nil {
			return e
		}
		if count >= 50 || p.Size > max(s.Max, 2_000_000_000)-reserved {
			return &core.Error{Code: "upload_reservation_limit"}
		}
		dest := core.Data{}
		for _, key := range []string{"date", "item_id"} {
			if val, ok := in[key]; ok {
				if val == nil {
					return core.Invalid(key)
				}
				dest[key] = val
			}
		}
		if len(dest) > 0 {
			if e = assign(v, &p, dest); e != nil {
				return e
			}
		}
		release, e := s.Disk.Reserve(p.Size)
		if e != nil {
			return e
		}
		release() // The later PUT reserves actual disk space for its duration.
		out, e = v.Tx.Insert(p)
		created = e == nil
		return e
	})
	return
}

func assign(v Session, p *Photo, d core.Data) error {
	if len(d) == 0 || !fields.Only(d, "date", "item_id") {
		return core.Invalid("destination")
	}
	p.Auto = false
	p.Item = nil
	date, hasDate := d["date"]
	if hasDate {
		p.Date = nil
		if date != nil {
			value := d.String("date")
			if !fields.Date(value) || value < v.Start || value > v.End {
				return core.Invalid("date")
			}
			p.Date = &value
		}
	}
	if d["item_id"] != nil {
		item := d.String("item_id")
		if !core.ValidID(item) {
			return core.Invalid("item_id")
		}
		value, err := v.Tx.ItemDate(item)
		if err != nil {
			return err
		}
		if hasDate && date != value {
			return core.Invalid("date")
		}
		p.Item = &item
		p.Date = &value
	}
	return nil
}

// Edit pairs a photo ID with the caller's expected version.
type Edit struct {
	ID      string
	Version int64
}

// Edit atomically applies a move, deletion, cancellation or restoration.
func (s *Service) Edit(ctx context.Context, q Scope, edits []Edit, dest core.Data, action string) (out []Photo, err error) {
	err = s.access(ctx, q, Write, func(v Session) error {
		if len(edits) == 0 || len(edits) > 200 {
			return core.Invalid("photos")
		}
		seen := map[string]bool{}
		for _, edit := range edits {
			if seen[edit.ID] || !core.ValidID(edit.ID) || edit.Version < 0 {
				return core.Invalid("photos")
			}
			seen[edit.ID] = true
			p, e := v.Tx.Photo(edit.ID)
			if e != nil {
				return e
			}
			if action != "move" && p.User != v.Actor.UserID {
				return missing()
			}
			cancel := action == "deleteOne" && p.State == "uploading"
			if action == "restore" && p.State != "deleted" || action != "restore" && p.State != "ready" && !cancel {
				return missing()
			}
			if edit.Version != p.Version {
				return &core.Error{Code: core.VersionConflict, Current: p}
			}
			if cancel {
				if e = v.Tx.Cancel(p.ID); e != nil {
					return e
				}
				continue
			}
			switch action {
			case "delete", "deleteOne":
				p.State = "deleted"
			case "restore":
				p.State = "ready"
			case "move":
				if e = assign(v, &p, dest); e != nil {
					return e
				}
			default:
				return core.Invalid("action")
			}
			p, e = v.Tx.Update(p)
			if e != nil {
				return e
			}
			out = append(out, p)
		}
		return nil
	})
	return
}
