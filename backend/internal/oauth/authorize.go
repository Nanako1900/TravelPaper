package oauth

import (
	"crypto/hmac"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/pkce"
)

const (
	requestLifetime = 10 * time.Minute
	maxPending      = 1024
	resumeCookie    = "tp_authorize"
)

// A consent form carries only an opaque lookup key. All protocol parameters
// remain on the server. Before login the key is bound to a separate browser
// cookie, afterwards to the authenticated account and its session CSRF proof.
type authorization struct {
	grant       Grant
	name, state string
	proof       [32]byte
	expires     time.Time
	source      netip.Addr
}

// Login redirects and authenticated forms have separate capacities.
// Only the login pool charges outstanding requests to their source.
type requests struct {
	mu        sync.Mutex
	entries   map[[32]byte]authorization
	perSource int
}

func (p *requests) remember(a authorization, proof string, now time.Time) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries == nil {
		p.entries = make(map[[32]byte]authorization)
	}
	local := 0
	for key, old := range p.entries {
		if !now.Before(old.expires) {
			delete(p.entries, key)
		} else if old.source == a.source {
			local++
		}
	}
	if len(p.entries) >= maxPending || p.perSource > 0 && local >= p.perSource {
		return ""
	}
	id := core.RandomToken()
	a.proof, a.expires = digest(proof), now.Add(requestLifetime)
	p.entries[digest(id)] = a
	return id
}

func (p *requests) consume(id, user, proof string, now time.Time) (authorization, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	key, check := digest(id), digest(proof)
	a, ok := p.entries[key]
	if !ok || !now.Before(a.expires) || a.grant.UserID != user || !hmac.Equal(a.proof[:], check[:]) {
		return authorization{}, false
	}
	delete(p.entries, key)
	// Moving networks does not invalidate a valid browser proof. Do not
	// carry the login source into an authenticated consent form.
	a.source = netip.Addr{}
	return a, true
}

func (h *endpoints) allowAuthorization(w http.ResponseWriter, r *http.Request) (netip.Addr, bool) {
	source := h.TrustedProxies.Source(r)
	if !h.authorizations.Allow(source, time.Now()) {
		retryLater(w, time.Second)
		return source, false
	}
	return source, true
}

func (h *endpoints) authorize(w http.ResponseWriter, r *http.Request) {
	source, allowed := h.allowAuthorization(w, r)
	if !allowed {
		return
	}
	q, ok := parameters(r.URL.RawQuery, "")
	if !ok || len(r.Header.Values("Authorization")) != 0 {
		problem(w, http.StatusBadRequest, invalidRequest)
		return
	}
	var a authorization
	if q.Has("resume") {
		a, ok = h.resume(w, r, q)
	} else {
		a, ok = h.parseAuthorization(w, r, q)
	}
	if !ok {
		return
	}
	actor, csrf, err := h.Session(r)
	if domain(err, core.Unauthenticated) && !q.Has("resume") {
		a.source = source
		h.login(w, r, a)
		return
	}
	if !validSession(w, r, actor, csrf, err) {
		return
	}
	books, err := h.books(r.Context(), actor)
	if err != nil {
		failure(w, r, "list books for consent", err)
		return
	}
	a.grant.UserID = actor.UserID
	id := h.pending.remember(a, csrf, time.Now())
	if id == "" {
		retryLater(w, requestLifetime)
		return
	}
	view := page{RequestID: id, CSRF: csrf, Client: a.name, Books: books, Offline: a.grant.Scope == offlineScope}
	u := redirectURL(a.grant.RedirectURI)
	view.Host, view.Local = u.Host, loopbackIP(u) || u.Hostname() == "localhost"
	if actor.Account != nil {
		view.User = actor.Account.DisplayName
	}
	render(w, r, view)
}

func validSession(w http.ResponseWriter, r *http.Request, a core.Actor, csrf string, err error) bool {
	switch {
	case domain(err, core.Unauthenticated), domain(err, core.Forbidden), domain(err, core.HumanOnly):
		problem(w, http.StatusForbidden, "access_denied")
	case err != nil:
		failure(w, r, "resolve user session", err)
	case csrf == "" || !webActor(a):
		problem(w, http.StatusForbidden, "access_denied")
	default:
		return true
	}
	return false
}

// DCR clients are self-asserted. Never automatically redirect an invalid
// request to a URL provided by such a client (OAuth 2.1 section 7.12.2).
func (h *endpoints) parseAuthorization(w http.ResponseWriter, r *http.Request, q url.Values) (authorization, bool) {
	if !core.ValidID(q.Get("client_id")) {
		problem(w, http.StatusBadRequest, invalidRequest)
		return authorization{}, false
	}
	c, err := h.Store.FindClient(r.Context(), q.Get("client_id"))
	if domain(err, core.NotFound) {
		problem(w, http.StatusBadRequest, invalidRequest)
		return authorization{}, false
	}
	if err != nil {
		failure(w, r, "find client", err)
		return authorization{}, false
	}
	g := Grant{
		ClientID: c.ID, RedirectURI: registeredRedirect(c, q),
		Challenge: q.Get("code_challenge"), Scope: scope(q.Get("scope"), c.Refresh),
	}
	if code := h.checkAuthorization(g, q); code != "" {
		problem(w, http.StatusBadRequest, code)
		return authorization{}, false
	}
	return authorization{grant: g, name: c.Name, state: q.Get("state")}, true
}

var stateText = regexp.MustCompile(`^[\x20-\x7e]*$`)

func (s *Server) checkAuthorization(g Grant, q url.Values) string {
	switch {
	case g.RedirectURI == "" || q.Get("response_type") == "":
		return invalidRequest
	case q.Has("client_secret") || q.Has("access_token") || q.Has("refresh_token") || q.Has("code_verifier"):
		return invalidRequest
	case q.Get("response_type") != "code":
		return "unsupported_response_type"
	case q.Get("resource") != s.PublicURL+"/mcp":
		return "invalid_target"
	case g.Scope == "":
		return "invalid_scope"
	case q.Get("code_challenge_method") != "S256" || !pkce.ValidChallenge(g.Challenge):
		return invalidRequest
	case len(q.Get("state")) > 1024 || !stateText.MatchString(q.Get("state")):
		return invalidRequest
	}
	return ""
}

func (h *endpoints) login(w http.ResponseWriter, r *http.Request, a authorization) {
	if h.Development {
		render(w, r, page{Login: true})
		return
	}
	proof := core.RandomToken()
	id := h.logins.remember(a, proof, time.Now())
	if id == "" {
		retryLater(w, requestLifetime)
		return
	}
	http.SetCookie(w, browserCookie(proof, int(requestLifetime/time.Second)))
	// Only the short, local path passes through website login. No client
	// metadata, state or callback query is sent to the login provider.
	target := "/oauth/authorize?resume=" + id
	w.Header().Set("Location", "/auth/login?return_to="+url.QueryEscape(target))
	w.WriteHeader(http.StatusFound)
}

func browserCookie(proof string, seconds int) *http.Cookie {
	return &http.Cookie{
		Name: resumeCookie, Value: proof, Path: "/oauth/authorize", MaxAge: seconds,
		Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode,
	}
}

func (h *endpoints) resume(w http.ResponseWriter, r *http.Request, q url.Values) (authorization, bool) {
	cookies := r.CookiesNamed(resumeCookie)
	if len(q) == 1 && len(cookies) == 1 {
		a, ok := h.logins.consume(q.Get("resume"), "", cookies[0].Value, time.Now())
		if ok {
			http.SetCookie(w, browserCookie("", -1))
			return a, true
		}
	}
	problem(w, http.StatusBadRequest, invalidRequest)
	return authorization{}, false
}

func (s *Server) callback(a authorization, code string) string {
	values := url.Values{"iss": {s.PublicURL}}
	if code == "" {
		values.Set("error", "access_denied")
	} else {
		values.Set("code", code)
	}
	if a.state != "" {
		values.Set("state", a.state)
	}
	// Preserve the original query octets. Reserved response parameters
	// have already been excluded during callback registration.
	sep := "?"
	if strings.Contains(a.grant.RedirectURI, "?") {
		sep = "&"
	}
	return a.grant.RedirectURI + sep + values.Encode()
}
