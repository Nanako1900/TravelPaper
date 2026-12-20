// Package sharing manages the human-only access settings for anonymous
// book readers. Invitations have a separate namespace and grant no share.
package sharing

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"io/fs"
	"strings"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
)

// Service derives links using the deployment secret and a fresh 256-bit
// nonce per activation. Neither the URL nor the token enters the journal.
type Service struct{ Secret, PublicURL string }

// Register permits access management even while the contents are archived.
func (s Service) Register(e *changes.Engine) {
	e.Register("setShare", changes.Policy{HumanOnly: true, Unarchive: true}, s.save)
}

func digest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func (s Service) token(bookID, nonce string) string {
	mac := hmac.New(sha256.New, []byte(s.Secret))
	mac.Write([]byte("travelpaper/share/v1\x00" + bookID + "\x00" + nonce))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func (s Service) configured() bool {
	return len(strings.TrimSpace(s.Secret)) >= 32 && strings.TrimSpace(s.PublicURL) != ""
}

// Check the current key too. Rotating the deployment secret invalidates
// every old share, even though a lookup can still match its stored digest.
func (s Service) current(bookID string, data core.Data) string {
	if !s.configured() || !data.Bool("enabled") || data.String("_nonce") == "" {
		return ""
	}
	token := s.token(bookID, data.String("_nonce"))
	if digest(token) != data.String("_digest") {
		return ""
	}
	return token
}

// Read enters the anonymous gate without consulting any website or AI
// credentials. Only public policy choices reach the projection.
func (s Service) Read(ctx context.Context, e *changes.Engine, token string, admit func() error, project func(*changes.View, core.Data) error) error {
	invalid := &core.Error{Code: core.NotFound}
	if len(token) != 43 {
		return invalid
	}
	if _, err := base64.RawURLEncoding.Strict().DecodeString(token); err != nil {
		return invalid
	}
	check := func(id string, grant core.Data) error {
		if !hmac.Equal([]byte(token), []byte(s.current(id, grant))) {
			return invalid
		}
		if admit != nil {
			return admit()
		}
		return nil
	}
	return e.ReadShared(ctx, digest(token), check, func(v *changes.View, grant core.Data) error {
		if !hmac.Equal([]byte(token), []byte(s.current(v.BookID, grant))) {
			return invalid
		}
		return project(v, core.Data{"mode": grant.String("mode"), "include": options(grant)})
	})
}

var choices = []string{"ledger", "tax_refunds", "stay_names", "external_photos"}

func options(d core.Data) core.Data {
	src := core.Object(d["include"])
	out := core.Data{"journals": false}
	for _, key := range choices {
		out[key] = src.Bool(key)
	}
	return out
}

// Settings is returned only to current members in their web session.
func (s Service) Settings(v *changes.View) (core.Data, error) {
	if v.Actor.Via != core.Web {
		return nil, &core.Error{Code: core.HumanOnly}
	}
	row, exists := v.Get("share", v.BookID)
	day, err := lastDay(row.Data, v.Book().Data.String("timezone"))
	if err != nil {
		return nil, err
	}
	out := core.Data{"enabled": false, "mode": "live", "token": nil, "url": nil, "include": options(row.Data),
		"version": row.Version, "expires_at": row.Data["expires_at"], "expires_on": day, "updated_by_member_id": nil, "updated_at": nil}
	if exists {
		out["mode"], out["updated_at"], out["updated_by_member_id"] = row.Data.String("mode"), row.UpdatedAt, row.By
	}
	if token := s.current(v.BookID, row.Data); token != "" {
		out["enabled"], out["token"], out["url"] = true, token, strings.TrimRight(s.PublicURL, "/")+"/s/"+token
	}
	return out, nil
}

func update(input, data core.Data, zone string) error {
	if !fields.Only(input, "enabled", "mode", "rotate", "include", "expires_at", "expires_on") {
		return core.Invalid("body")
	}
	for _, key := range []string{"enabled", "rotate"} {
		if raw, present := input[key]; present {
			if _, ok := raw.(bool); !ok {
				return core.Invalid(key)
			}
			if key == "enabled" {
				data[key] = raw
			}
		}
	}
	if input.Bool("rotate") && !data.Bool("enabled") {
		return core.Invalid("rotate")
	}
	if mode, present := input["mode"]; present {
		if mode != "live" && mode != "final" {
			return core.Invalid("mode")
		}
		data["mode"] = mode
	}
	if raw, present := input["include"]; present {
		patch := core.Object(raw)
		if !fields.Only(patch, "ledger", "tax_refunds", "stay_names", "external_photos", "journals") {
			return core.Invalid("include")
		}
		for key, value := range patch {
			flag, ok := value.(bool)
			if !ok || key == "journals" && flag {
				return core.Invalid("include")
			}
			core.Object(data["include"])[key] = flag
		}
	}
	return deadline(data, input, zone)
}

func (s Service) save(ed *changes.Editor, cmd changes.Command) (changes.Result, error) {
	if cmd.Version == nil {
		return changes.Result{}, core.Invalid("If-Match")
	}
	row, exists := ed.Get("share", ed.BookID)
	if *cmd.Version != row.Version {
		current, err := s.Settings(ed.View)
		if err != nil {
			return changes.Result{}, err
		}
		return changes.Result{}, &core.Error{Code: core.VersionConflict, Current: current}
	}
	enabled := s.current(ed.BookID, row.Data) != ""
	data := core.Data{"enabled": enabled, "mode": "live", "include": options(row.Data), "expires_at": row.Data["expires_at"]}
	if exists {
		data["mode"] = row.Data.String("mode")
	}
	if err := update(cmd.Input, data, ed.Book().Data.String("timezone")); err != nil {
		return changes.Result{}, err
	}
	if data["mode"] == "final" && (data.Bool("enabled") || cmd.Input["mode"] == "final") {
		if final, ok := ed.Final(); !ok || !final.HasBook() {
			return changes.Result{}, core.Rule("no_final")
		}
	}
	if data.Bool("enabled") {
		if !s.configured() {
			return changes.Result{}, diagnostic.At("sharing", "configure link", fs.ErrInvalid)
		}
		nonce := row.Data.String("_nonce")
		if !enabled || cmd.Input.Bool("rotate") || changes.ShareExpired(row.Data, ed.Now) {
			var random [32]byte
			rand.Read(random[:])
			nonce = hex.EncodeToString(random[:])
		}
		data["_nonce"] = nonce
		data["_digest"] = digest(s.token(ed.BookID, nonce))
	}
	var err error
	if exists {
		_, err = ed.Update(row, cmd.Version, data)
	} else {
		_, err = ed.Create("share", ed.BookID, data, "")
	}
	if err != nil {
		return changes.Result{}, diagnostic.At("sharing", "save link", err)
	}
	body, err := s.Settings(ed.View)
	return changes.Result{Body: body}, err
}
