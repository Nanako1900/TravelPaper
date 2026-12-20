// Package publicbook builds the read-only link's closed, anonymous projection.
// Stored documents, member-facing projections and attachment rows must never
// be serialized directly to an anonymous reader.
package publicbook

import (
	"math"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
	"github.com/Nanako1900/TravelPaper/backend/internal/schedule"
)

var (
	tokenPath = regexp.MustCompile(`^[A-Za-z0-9_-]{43}$`)
	zoneName  = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+.-]*(/[A-Za-z0-9_+.-]+)*$`)
)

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
	book, found := v.Get("book", v.BookID)
	first, last, valid := calendar(book.Data)
	if !found || !valid {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	people := activeMembers(v)
	if people == nil {
		return nil, nil, &core.Error{Code: core.NotFound}
	}
	include := core.Object(settings["include"])
	photos := selectPhotos(v, live, include, token)
	d := book.Data
	result := core.Data{
		"title": d.String("title"), "start_date": d.String("start_date"), "end_date": d.String("end_date"),
		"timezone": d.String("timezone"), "local_currency": d.String("local_currency"), "settle_currency": d.String("settle_currency"),
		"mode": settings.String("mode"), "final_set_at": setAt, "members": people,
		"cover_photo": photos.get(book.Key, d["cover_photo_id"]),
		"days":        days(v, first, last, photos), "pages": pages(v),
		"spending": nil, "tax_refunds": nil,
	}
	totals(v, include, len(people), result)
	return result, photos.files, nil
}

// Arithmetic uses the trip's local date labels, never system-local times.
func calendar(d core.Data) (time.Time, time.Time, bool) {
	first, startErr := time.Parse(time.DateOnly, d.String("start_date"))
	last, endErr := time.Parse(time.DateOnly, d.String("end_date"))
	zone := d.String("timezone")
	if startErr != nil || endErr != nil || last.Before(first) || last.After(first.AddDate(0, 0, 365)) ||
		!fields.Text(d["title"], 80) || !fields.Currency(d.String("local_currency")) || !fields.Currency(d.String("settle_currency")) ||
		len(zone) > 64 || !zoneName.MatchString(zone) || strings.Contains(zone, "/.") || zone == "Local" || zone == "localtime" ||
		zone == "posixrules" || strings.HasPrefix(zone, "right/") || strings.HasPrefix(zone, "posix/") {
		return first, last, false
	}
	_, err := time.LoadLocation(zone)
	return first, last, err == nil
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
	rows := v.List("page")
	slices.SortFunc(rows, schedule.Order)
	out := []core.Data{}
	for _, r := range rows {
		d := r.Data
		body, ok := d["body_md"].(string)
		if d.String("kind") != "page" || !core.ValidID(r.ID) || !fields.Text(d["title"], 80) ||
			!ok || body != "" && !fields.String(body, 65536) {
			continue
		}
		var pinned any
		if date := d.String("pinned_date"); date != "" && schedule.InBook(v, date) {
			pinned = date
		}
		out = append(out, core.Data{"id": r.ID, "title": d.String("title"), "body_md": body, "pinned_date": pinned})
	}
	return out
}
