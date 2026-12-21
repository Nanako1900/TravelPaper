package oauth

import (
	"context"
	"crypto/hmac"
	"net/http"
	"net/url"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
)

func webActor(a core.Actor) bool {
	return a.Via == core.Web && core.ValidID(a.UserID) && a.Connection == nil && a.AIConnectionID == ""
}

type book struct{ ID, Title string }

func (s *Server) books(ctx context.Context, actor core.Actor) ([]book, error) {
	var options []book
	err := s.Engine.Books(ctx, actor, false, func(v *changes.View) error {
		if b := v.Book(); b.DeletedAt == nil {
			options = append(options, book{ID: b.ID, Title: b.Data.String("title")})
		}
		return nil
	})
	return options, err
}

// VerifyBooks validates a full selection, including the empty selection.
// Both consent and later edits must verify live membership at submission.
// Unknown, deleted and inaccessible books have indistinguishable errors.
func (s *Server) VerifyBooks(ctx context.Context, a core.Actor, ids []string) error {
	if !webActor(a) {
		return &core.Error{Code: core.HumanOnly}
	}
	if len(ids) > 100 {
		return core.Invalid("book_ids")
	}
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if !core.ValidID(id) || seen[id] {
			return core.Invalid("book_ids")
		}
		seen[id] = true
	}
	for _, id := range ids {
		err := s.Engine.Read(ctx, a, id, func(*changes.View) error { return nil })
		if domain(err, core.NotFound) || domain(err, core.Forbidden) {
			return core.Invalid("book_ids")
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (h *endpoints) decide(w http.ResponseWriter, r *http.Request) {
	if _, allowed := h.allowAuthorization(w, r); !allowed {
		return
	}
	if len(r.Header.Values("Authorization")) != 0 {
		problem(w, http.StatusForbidden, "access_denied")
		return
	}
	actor, csrf, err := h.Session(r)
	if !validSession(w, r, actor, csrf, err) {
		return
	}
	proof := r.Header.Values("X-TP-CSRF")
	if len(proof) != 1 || !hmac.Equal([]byte(proof[0]), []byte(csrf)) {
		problem(w, http.StatusForbidden, "access_denied")
		return
	}
	q, ok := form(w, r, "book_ids")
	if !ok || !validChoice(q) {
		problem(w, http.StatusBadRequest, invalidRequest)
		return
	}
	a, ok := h.pending.consume(q.Get("request_id"), actor.UserID, csrf, time.Now())
	if !ok {
		problem(w, http.StatusBadRequest, invalidRequest)
		return
	}
	var code string
	if q.Get("decision") == "allow" {
		a.grant.BookIDs = q["book_ids"]
		a.grant.Write = q.Get("access") == "write"
		a.grant.CanCreateBooks = q.Get("can_create_books") == "true"
		a.grant.HoldChanges = q.Get("hold_changes") == "true"
		if err = h.VerifyBooks(r.Context(), actor, a.grant.BookIDs); err != nil {
			if domain(err, core.InvalidRequest) {
				problem(w, http.StatusBadRequest, invalidRequest)
			} else {
				failure(w, r, "verify book selection", err)
			}
			return
		}
		code = core.RandomToken()
		if err = h.Store.SaveCode(r.Context(), digest(code), a.grant); err != nil {
			if domain(err, core.Unauthenticated) {
				// An old, unused registration can expire while the form is open.
				problem(w, http.StatusBadRequest, invalidRequest)
				return
			}
			failure(w, r, "save authorization code", err)
			return
		}
	}
	writeJSON(w, http.StatusOK, core.Data{"redirect_to": h.callback(a, code)})
}

func validChoice(q url.Values) bool {
	if q.Get("request_id") == "" || q.Get("decision") != "allow" && q.Get("decision") != "deny" {
		return false
	}
	if q.Get("decision") == "allow" && q.Get("can_create_books") == "true" && q.Get("access") != "write" {
		return false
	}
	for key := range q {
		switch key {
		case "request_id", "decision", "book_ids":
		case "access":
			if q.Get(key) != "read" && q.Get(key) != "write" {
				return false
			}
		case "can_create_books", "hold_changes":
			if q.Get(key) != "true" && q.Get(key) != "false" {
				return false
			}
		default:
			return false
		}
	}
	return true
}
