package bookexport

import (
	"bytes"
	"encoding/json"
	"io/fs"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
)

// Encode each large snapshot or change detail separately. Only the JSON
// survives the read transaction, not a second tree of the whole history.
type listPage func(cursor string, limit int) (core.Data, error)
type detail func(core.Data) (core.Data, error)

func encodeRows(out *bytes.Buffer, page listPage, expand detail) error {
	enc := json.NewEncoder(out)
	out.WriteByte('[')
	first := true
	cursor := ""
	for {
		p, err := page(cursor, 100)
		if err != nil {
			return err
		}
		items, ok := p["items"].([]core.Data)
		if !ok {
			return fs.ErrInvalid
		}
		for _, item := range items {
			if expand != nil {
				if item, err = expand(item); err != nil {
					return err
				}
			}
			if !first {
				out.WriteByte(',')
			}
			first = false
			if err = enc.Encode(item); err != nil {
				return err
			}
		}
		cursor = p.String("next_cursor")
		if cursor == "" {
			out.WriteByte(']')
			return nil
		}
	}
}

func (a *Archive) prepareHistory(v *changes.View) error {
	a.history.WriteString(`{"changes":`)
	page := func(cursor string, limit int) (core.Data, error) {
		return v.Changes(cursor, limit, "")
	}
	if err := encodeRows(&a.history, page, func(summary core.Data) (core.Data, error) {
		// A list entry previews only the first twenty operations.
		return v.Change(summary.String("id"))
	}); err != nil {
		return err
	}
	a.history.WriteString(`,"trash":`)
	if err := encodeRows(&a.history, v.Trash, nil); err != nil {
		return err
	}
	a.history.WriteByte('}')
	return nil
}

func (a *Archive) prepareBook(v *changes.View) error {
	current := selectFiles(v, v, nil)
	a.files = current.rows
	d, err := document(v, v, current)
	if err != nil {
		return err
	}
	d["export_version"], d["exported_at"] = 1, v.Now.UTC()
	data, err := json.Marshal(d)
	if err != nil {
		return err
	}
	// Leave the top-level object open for the streamed snapshot array.
	a.book.Write(data[:len(data)-1])
	a.book.WriteString(`,"snapshots":`)
	page := func(cursor string, limit int) (core.Data, error) {
		return history.List(v, cursor, limit)
	}
	err = encodeRows(&a.book, page, func(meta core.Data) (core.Data, error) {
		s, readErr := v.Snapshot(meta.String("id"))
		if readErr != nil {
			return nil, readErr
		}
		snapshotFiles := selectFiles(s.View, v, current.ids)
		meta["data"], readErr = document(s.View, v, snapshotFiles)
		return meta, readErr
	})
	if err != nil {
		return err
	}
	a.book.WriteByte('}')
	return nil
}
