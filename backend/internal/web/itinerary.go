package web

import (
	"net/http"
	"net/url"

	"github.com/Nanako1900/TravelPaper/backend/internal/bookings"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/completeness"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/days"
	"github.com/Nanako1900/TravelPaper/backend/internal/itinerary"
	"github.com/Nanako1900/TravelPaper/backend/internal/legs"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func registerItinerary(e *changes.Engine) {
	days.Register(e)
	itinerary.Register(e)
	legs.Register(e)
	bookings.Register(e)
}

func (a API) itineraryRoutes(r *server.Routes) {
	r.Handle("GET", bookPath+"/completeness", a.read(checkBook))
	r.Handle("GET", bookPath+"/days", a.read(listDays))
	r.Handle("GET", bookPath+"/days/{date}", a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		return itinerary.Day(v, r.PathValue("date"))
	}))
	r.Handle("PATCH", bookPath+"/days/{date}", a.write("patchDay", "date", matchRequired, requiredObject))
	const item = bookPath + "/items/{item_id}"
	r.Handle("POST", bookPath+"/items", a.write("createItem", "", noMatch, requiredObject))
	r.Handle("GET", item, a.read(func(v *changes.View, r *http.Request) (core.Data, error) {
		return itinerary.Get(v, r.PathValue("item_id"))
	}))
	r.Handle("PATCH", item, a.write("patchItem", "item_id", matchRequired, requiredObject))
	r.Handle("DELETE", item, a.write("deleteItem", "item_id", matchRequired, optionalObject))
	r.Handle("POST", item+"/move", a.write("moveItem", "item_id", matchRequired, requiredObject))
	const options = item + "/candidates"
	r.Handle("POST", options, a.write("addCandidate", "item_id", matchRequired, requiredObject))
	r.Handle("PATCH", options+"/{candidate_id}", a.write("patchCandidate", "item_id", matchRequired, requiredObject))
	r.Handle("DELETE", options+"/{candidate_id}", a.write("removeCandidate", "item_id", matchRequired, optionalObject))
	r.Handle("PUT", options+"/order", a.write("orderCandidates", "item_id", matchRequired, requiredObject))
	r.Handle("PUT", item+"/choice", a.write("chooseCandidate", "item_id", matchRequired, requiredObject))
	r.Handle("DELETE", item+"/choice", a.write("cancelChoice", "item_id", matchRequired, optionalObject))
	const leg = bookPath + "/legs/{leg_id}"
	r.Handle("PUT", bookPath+"/legs", a.write("upsertLeg", "", matchOptional, requiredObject))
	r.Handle("PATCH", leg, a.write("patchLeg", "leg_id", matchRequired, requiredObject))
	r.Handle("DELETE", leg, a.write("deleteLeg", "leg_id", matchRequired, optionalObject))
	const booking = bookPath + "/bookings/{booking_id}"
	r.Handle("GET", bookPath+"/bookings", a.read(listBookings))
	r.Handle("POST", bookPath+"/bookings", a.write("createBooking", "", noMatch, requiredObject))
	r.Handle("PATCH", booking, a.write("patchBooking", "booking_id", matchRequired, requiredObject))
	r.Handle("DELETE", booking, a.write("deleteBooking", "booking_id", matchRequired, optionalObject))
	for _, op := range []struct{ path, name string }{
		{"/claim", "claimBooking"}, {"/unclaim", "unclaimBooking"}, {"/mark-booked", "markBookingBooked"},
	} {
		r.Handle("POST", booking+op.path, a.write(op.name, "booking_id", matchRequired, optionalObject))
	}
}

func checkBook(v *changes.View, r *http.Request) (core.Data, error) {
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return nil, core.Invalid("query")
	}
	if q.Has("date") && (len(q["date"]) != 1 || q.Get("date") == "") {
		return nil, core.Invalid("date")
	}
	return completeness.Check(v, q.Get("date"))
}

func listBookings(v *changes.View, r *http.Request) (core.Data, error) {
	rows, err := bookings.List(v)
	if err != nil {
		return nil, err
	}
	return page(r, rows, rowID)
}

func listDays(v *changes.View, r *http.Request) (core.Data, error) {
	rows, err := days.List(v)
	if err != nil {
		return nil, err
	}
	return page(r, rows, func(row core.Data) string { return row.String("date") })
}
