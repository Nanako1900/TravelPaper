package companions

import (
	"cmp"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"regexp"
	"slices"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/members"
)

var tokenFormat = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,256}$`)

// Digest converts an invitation path parameter to its lookup key. Invalid
// values never match an enabled link.
func Digest(token string) string {
	if !tokenFormat.MatchString(token) {
		return ""
	}
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// A fresh nonce makes each activation independent of all earlier links.
// Re-derivation lets members retrieve their URL without storing it in history.
func (s Service) token(bookID, nonce string) string {
	mac := hmac.New(sha256.New, []byte(s.Secret))
	mac.Write([]byte("travelpaper/invite/v1\x00" + bookID + "\x00" + nonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// Invite returns the current link only to a web member of the authorized book.
func (s Service) Invite(v *changes.View) (core.Data, error) {
	if v.Actor.Via != core.Web {
		return nil, &core.Error{Code: core.HumanOnly}
	}
	r, ok := v.Get("invite", v.BookID)
	if !ok || !r.Data.Bool("enabled") {
		return core.Data{"enabled": false, "url": nil}, nil
	}
	nonce := r.Data.String("_nonce")
	token := s.token(v.BookID, nonce)
	if strings.TrimSpace(s.Secret) == "" || s.PublicURL == "" || nonce == "" || Digest(token) != r.Data.String("_digest") {
		return nil, diagnostic.At("companions", "verify invitation", fs.ErrInvalid)
	}
	url := strings.TrimRight(s.PublicURL, "/") + "/join/" + token
	return core.Data{"enabled": true, "url": url}, nil
}

func inviteFlags(input core.Data) (bool, bool, error) {
	for key := range input {
		if key != "enabled" && key != "rotate" {
			return false, false, core.Invalid("body")
		}
	}
	enabled, ok := input["enabled"].(bool)
	if !ok {
		return false, false, core.Invalid("enabled")
	}
	rotate, valid := input["rotate"].(bool)
	if _, present := input["rotate"]; present && (!valid || rotate && !enabled) {
		return false, false, core.Invalid("rotate")
	}
	return enabled, rotate, nil
}

func (s Service) setInvite(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	enabled, rotate, err := inviteFlags(cmd.Input)
	if err != nil {
		return changes.Result{}, err
	}
	r, exists := ed.Get("invite", ed.BookID)
	data := core.Data{"enabled": enabled}
	if enabled {
		if r.Data.Bool("enabled") && !rotate {
			data = r.Data
		} else {
			nonce := rand.Text()
			data["_nonce"] = nonce
			data["_digest"] = Digest(s.token(ed.BookID, nonce))
			data["_invited_by_member_id"] = ed.Actor.MemberID
		}
	}
	// PUT always has its own operation, including a repeat which keeps the
	// same link and inviter. Only the invitation's internal version advances.
	if exists {
		_, err = ed.Update(r, &r.Version, data)
	} else {
		_, err = ed.Create("invite", ed.BookID, data, "")
	}
	if err != nil {
		return changes.Result{}, diagnostic.At("companions", "save invitation", err)
	}
	state, err := s.Invite(ed.View)
	return changes.Result{Body: state}, err
}

func closeActiveInvite(ed *changes.Editor) error {
	r, exists := ed.Get("invite", ed.BookID)
	if !exists || !r.Data.Bool("enabled") {
		return nil
	}
	_, err := ed.Update(r, &r.Version, core.Data{"enabled": false})
	return diagnostic.At("companions", "close invitation after removal", err)
}

// Cover renders the engine's minimal invitation projection. An ID is present
// only for an unclaimed name, so it is never exposed for a claimed member.
func Cover(i changes.Invitation) core.Data {
	names := slices.Clone(i.Names)
	slices.SortStableFunc(names, func(a, b changes.InviteName) int { return cmp.Compare(a.Order, b.Order) })
	claimed, unclaimed := []core.Data{}, []core.Data{}
	for _, name := range names {
		d := core.Data{"name": name.Name, "color": name.Color}
		if name.ID != "" {
			d["id"] = name.ID
			unclaimed = append(unclaimed, d)
		} else {
			claimed = append(claimed, d)
		}
	}
	out := core.Data{
		"title": i.Title, "start_date": i.StartDate, "end_date": i.EndDate, "invited_by": i.InvitedBy,
		"members": claimed, "unclaimed": unclaimed, "my_book_id": nil,
	}
	if i.MyBookID != "" {
		out["my_book_id"] = i.MyBookID
	}
	return out
}

// The engine has already revalidated the link and reserved the real author
// under the book lock. A repeat never writes or claims a second name.
func acceptInvite(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	for key := range cmd.Input {
		if key != "member_id" {
			return changes.Result{}, core.Invalid("body")
		}
	}
	reply := changes.Result{Body: core.Data{"book_id": ed.BookID, "member_id": ed.Actor.MemberID}}
	m, exists := ed.Get("member", ed.Actor.MemberID)
	if !exists {
		if _, err := members.AddSelf(ed); err != nil {
			return changes.Result{}, diagnostic.At("companions", "join book", err)
		}
		reply.Status = 201
	} else if m.Data["_user_id"] == nil {
		profile := ed.Actor.Account
		if profile == nil || profile.ID != ed.Actor.UserID {
			return changes.Result{}, diagnostic.At("companions", "read account profile", fs.ErrInvalid)
		}
		m.Data["_user_id"], m.Data["avatar_url"] = profile.ID, profile.AvatarURL
		// A legacy vote about a placeholder cannot target the new account.
		m.Data["pending_removal"] = nil
		if _, err := ed.Update(m, &m.Version, m.Data); err != nil {
			return changes.Result{}, diagnostic.At("companions", "claim name", err)
		}
	}
	return reply, nil
}
