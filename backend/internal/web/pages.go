package web

import (
	"net/http"

	"github.com/Nanako1900/TravelPaper/backend/internal/book"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/server"
)

func (a API) pageRoutes(r *server.Routes) {
	const pages = bookPath + "/pages"
	const pagePath = pages + "/{page_id}"
	const journal = bookPath + "/journal/{date}"
	r.Handle("GET", pages, a.read(func(v *changes.View, _ *http.Request) (core.Data, error) {
		return core.Data{"items": book.ListPages(v), "next_cursor": nil}, nil
	}))
	r.Handle("POST", pages, a.write("addPage", "", noMatch, requiredObject))
	r.Handle("GET", pagePath, a.read(func(v *changes.View, req *http.Request) (core.Data, error) {
		return book.GetPage(v, req.PathValue("page_id"))
	}))
	r.Handle("PATCH", pagePath, a.write("patchPage", "page_id", matchRequired, requiredObject))
	r.Handle("POST", pagePath+"/move", a.write("movePage", "page_id", matchRequired, requiredObject))
	r.Handle("DELETE", pagePath, a.write("deletePage", "page_id", matchRequired, optionalObject))
	r.Handle("GET", journal, a.read(func(v *changes.View, req *http.Request) (core.Data, error) {
		return book.DayJournal(v, req.PathValue("date"))
	}))
	r.Handle("PUT", journal, a.write("putJournal", "date", matchOptional, requiredObject))
}
