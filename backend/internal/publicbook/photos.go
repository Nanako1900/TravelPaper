package publicbook

import (
	"reflect"
	"regexp"
	"strings"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/attachments"
	"github.com/Nanako1900/TravelPaper/backend/internal/attachments/object"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

var digest = regexp.MustCompile(`^[a-f0-9]{64}$`)

type photoSet struct {
	source, live        *changes.View
	showStays, external bool
	prefix              string
	first               map[core.Key]core.Record
	hidden              map[string]bool
	files               map[string]core.Record
}

func selectPhotos(source, live *changes.View, include core.Data, token string) *photoSet {
	p := &photoSet{
		source: source, live: live, showStays: include.Bool("stay_names"), external: include.Bool("external_photos"),
		prefix: "/api/v1/public/books/" + token + "/photos/",
		first:  make(map[core.Key]core.Record), hidden: make(map[string]bool), files: make(map[string]core.Record),
	}
	p.index(source)
	if source != live && !p.showStays {
		p.index(live)
	}
	return p
}

// Match attachments.Include's fallback (oldest, then ID) before applying
// disclosure settings. A hidden primary never selects a different picture.
// The store deduplicates uploads, so the same bytes may also be attached to a
// day or cover. A hidden stay in either version vetoes all such references.
func (p *photoSet) index(v *changes.View) {
	for _, row := range v.List("attachment") {
		d := row.Data
		if d.String("role") != "photo" {
			continue
		}
		target := core.Object(d["target"])
		key := core.Key{Kind: target.String("type"), ID: target.String("id")}
		if !p.showStays && key.Kind == "item" {
			if item, ok := v.Get("item", key.ID); ok && item.Data.String("type") == "stay" {
				p.hidden[d.String("_object")] = true
				p.hidden[d.String("_digest")] = true
			}
		}
		if v == p.source {
			if first, ok := p.first[key]; !ok || row.CreatedAt.Before(first.CreatedAt) {
				p.first[key] = row
			}
		}
	}
}

func (p *photoSet) get(key core.Key, explicit any) any {
	id, _ := explicit.(string)
	if explicit == nil {
		id = p.first[key].ID
	}
	if !core.ValidID(id) {
		return nil
	}
	current, ok := readPhoto(p.live, id, key, p.showStays)
	if !ok {
		return nil
	}
	d := current.Data
	if p.source != p.live {
		original, allowed := readPhoto(p.source, id, key, p.showStays)
		if !allowed || !samePhoto(original.Data, d) {
			return nil
		}
	}
	if p.hidden[d.String("_object")] || p.hidden[d.String("_digest")] {
		return nil
	}
	credit := core.Object(d["photo"])
	if !p.allowCredit(credit) {
		return nil
	}
	p.files[id] = current
	return core.Data{
		"url": p.prefix + id, "origin": credit.String("origin"),
		"source_name": credit.String("source_name"), "source_url": credit.String("source_url"),
	}
}

func readPhoto(v *changes.View, id string, key core.Key, showStays bool) (core.Record, bool) {
	r, err := attachments.Read(v, id)
	d := r.Data
	t := core.Object(d["target"])
	if err != nil || r.ID != id || r.Kind != "attachment" || d.String("role") != "photo" ||
		t.String("type") != key.Kind || t.String("id") != key.ID ||
		!core.ValidID(d.String("_object")) || !digest.MatchString(d.String("_digest")) ||
		!fields.Integer(d["size"], 1, object.MaxFileBytes) || d.String("mime") != "image/jpeg" && d.String("mime") != "image/png" {
		return core.Record{}, false
	}
	switch key.Kind {
	case "item":
		item, ok := v.Get("item", key.ID)
		kind := item.Data.String("type")
		if !ok || !itemType(kind) || !showStays && kind == "stay" || !schedule.InBook(v, item.Data.String("date")) {
			return core.Record{}, false
		}
	case "day":
		// A day may have a photo without ever having been edited.
		if _, ok := v.Get("day", key.ID); !ok && (v.Revision(key) != 0 || !v.CanReadHistory(key)) {
			return core.Record{}, false
		}
	case "book":
		if key.ID != v.BookID {
			return core.Record{}, false
		}
	default:
		return core.Record{}, false
	}
	return r, true
}

// A new version counter alone need not invalidate a restored photo. Check
// the binding, original file and attribution independently of that counter.
func samePhoto(a, b core.Data) bool {
	for _, field := range []string{"role", "target", "visibility", "photo", "_object", "_digest", "mime", "size", "filename", "taken_at", "uploaded_by_member_id"} {
		if !reflect.DeepEqual(a[field], b[field]) {
			return false
		}
	}
	return true
}

func (p *photoSet) allowCredit(d core.Data) bool {
	switch d.String("origin") {
	case "own", "ai_generated":
	case "external":
		if !p.external {
			return false
		}
	default:
		return false
	}
	for _, field := range []string{"source_name", "author", "license"} {
		if !fields.Text(d[field], 200) || strings.IndexFunc(d.String(field), unicode.IsControl) >= 0 {
			return false
		}
	}
	s := d.String("source_url")
	return strings.HasPrefix(s, "https://") && validURL(s)
}
