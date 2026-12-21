// Package publicbook builds the read-only link's closed, anonymous projection.
// Stored documents, member-facing projections and attachment rows must never
// be serialized directly to an anonymous reader.
package publicbook

import (
	"math"
	"regexp"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/books"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

var tokenPath = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)

// Project runs inside Engine.ReadShared after authorization. The second
// result contains live file references for the caller's use with Service.Open.
// Only the first result may be returned as JSON.
func Project(live *changes.View, settings core.Data, token string) (core.Data, map[string]core.Record, error) {
	if live == nil || live.Actor != (core.Actor{Via: core.Share}) || !tokenPath.MatchString(token) {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	v := live
	var setAt any
	switch settings.String("mode") {
	case "final":
		snapshot, found := live.Final()
		if !found || snapshot.CreatedAt.IsZero() {
			return nil, nil, &core.Error{Code: core.NotFound}
		}
		v, setAt = snapshot.View, snapshot.CreatedAt.UTC().Format(time.RFC3339Nano)
	case "live":
	default:
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	volume, found := v.Get("book", v.BookID)
	if _, err := books.ValidateSettings(volume.Data); !found || err != nil {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	dates, err := schedule.Dates(volume.Data)
	if err != nil {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	people := activeMembers(v)
	if people == nil {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	include := core.Object(settings["include"])
	photos := selectPhotos(v, live, include, token)
	d := volume.Data
	result := core.Data{
		"title": d.String("title"), "start_date": d.String("start_date"), "end_date": d.String("end_date"),
		"timezone": d.String("timezone"), "local_currency": d.String("local_currency"), "settle_currency": d.String("settle_currency"),
		"mode": settings.String("mode"), "final_set_at": setAt, "members": people,
		"cover_photo": photos.get(volume.Key, d["cover_photo_id"]),
		"days":        days(v, dates, photos), "pages": pages(v),
		"spending": nil, "tax_refunds": nil,
	}
	totals(v, include, len(people), result)
	return result, photos.files, nil
}

func activeMembers(v *changes.View) []core.Data {
	active := members.Ordered(v, true)
	if len(active) > 12 {
		return nil
	}
	out := make([]core.Data, 0, len(active))
	for _, r := range active {
		color, ok := core.Int64(r.Data["color"])
		if !ok || color < 0 || color > math.MaxInt32 || !core.ValidID(r.ID) || !fields.Text(r.Data["name"], 20) {
			return nil
		}
		out = append(out, core.Data{"id": r.ID, "name": r.Data.String("name"), "color": color})
	}
	return out
}

func pages(v *changes.View) []core.Data {
	out := []core.Data{}
	for _, r := range book.OrderedPages(v) {
		d := r.Data
		if d.String("kind") != "page" || !core.ValidID(r.ID) || book.ValidatePageText(d) != nil {
			continue
		}
		var pinned any
		if date := d.String("pinned_date"); date != "" && schedule.InBook(v, date) {
			pinned = date
		}
		out = append(out, core.Data{"id": r.ID, "title": d.String("title"), "body_md": d.String("body_md"), "pinned_date": pinned})
	}
	return out
}
