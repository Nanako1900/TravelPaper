package sharing_test

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io/fs"
	"reflect"
	"testing"
	"time"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/companions"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/history"
	"github.com/Nanako1900/TravelPaper/backend/internal/sharing"
)

type site struct {
	*testkit.Fixture
	link sharing.Service
}

func setup(zone string) *site {
	s := &site{Fixture: testkit.New(), link: sharing.Service{Secret: rand.Text() + rand.Text(), PublicURL: "https://example.org/"}}
	s.Now = time.Date(2026, 3, 6, 10, 0, 0, 0, time.UTC)
	s.Seed("book", s.BookID, core.Data{"title": "示例之旅", "timezone": zone})
	s.link.Register(s.Engine)
	history.Register(s.Engine)
	return s
}

func (s *site) get(t *testing.T) core.Data {
	t.Helper()
	var settings core.Data
	err := s.Engine.Read(t.Context(), s.Actor, s.BookID, func(v *changes.View) error {
		var err error
		settings, err = s.link.Settings(v)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return settings
}

func (s *site) put(t *testing.T, version int64, input core.Data) core.Data {
	t.Helper()
	r, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Version: &version, Input: input})
	if err != nil || r.Status != 200 || r.GroupID == "" || len(s.Image.Groups[r.GroupID].Ops) != 1 {
		t.Fatalf("save version %d: status %d err %v", version, r.Status, err)
	}
	data := core.Object(r.Body)
	actual, ok := core.Int64(data["version"])
	if !ok || actual != version+1 || data["updated_by_member_id"] != s.Actor.MemberID || data["updated_at"] != s.Now || !reflect.DeepEqual(s.get(t), data) {
		t.Fatal("saved metadata or GET disagrees with PUT")
	}
	return data
}

func denied(t *testing.T, err error, code core.Code) *core.Error {
	t.Helper()
	d, ok := errors.AsType[*core.Error](err)
	if !ok || d.Code != code {
		t.Fatalf("expected %v, got %T %v", code, err, err)
	}
	return d
}

func (s *site) check(t *testing.T, token string, allowed bool) {
	t.Helper()
	called := false
	err := s.link.Read(t.Context(), s.Engine, token, nil, func(v *changes.View, settings core.Data) error {
		called = true
		if !allowed || v.Actor.Via != core.Share || v.BookID != s.BookID || len(settings) != 2 || settings["mode"] == nil || len(core.Object(settings["include"])) != 4 {
			t.Fatal("unexpected anonymous projection")
		}
		return nil
	})
	if allowed {
		if err != nil || !called {
			t.Fatalf("grant not resolved: %v", err)
		}
	} else if denied(t, err, core.NotFound).Current != nil || called {
		t.Fatal("disclosed revoked share")
	}
}

func TestShareAdmissionRejectsBeforeLoadingBookAndSkipsInvalidTokens(t *testing.T) {
	for _, state := range []string{"valid", "expired", "wrong key", "rotated", "malformed"} {
		t.Run(state, func(t *testing.T) {
			s := setup("Asia/Tokyo")
			expiry := s.Now.Add(time.Minute)
			token := s.put(t, 0, core.Data{"enabled": true, "expires_at": expiry.Format(time.RFC3339)}).String("token")
			want, calls := core.NotFound, 0
			switch state {
			case "valid":
				want, calls = core.RateLimited, 1
			case "expired":
				s.Now = expiry
			case "wrong key":
				s.link.Secret = rand.Text() + rand.Text()
			case "rotated":
				s.put(t, 1, core.Data{"rotate": true})
			case "malformed":
				token = "invalid"
			}
			s.Last.BookID = ""
			seen := 0
			err := s.link.Read(t.Context(), s.Engine, token, func() error { seen++; return &core.Error{Code: core.RateLimited} }, func(*changes.View, core.Data) error {
				t.Fatal("denied request reached projection")
				return nil
			})
			_ = denied(t, err, want)
			if seen != calls || s.Last.BookID != "" {
				t.Errorf("admission calls %d, want %d without a book read", seen, calls)
			}
		})
	}
}

func TestActivationMergeAndRotationKeepOnlyCurrentTokenUsable(t *testing.T) {
	s := setup("Asia/Tokyo")
	initial := s.get(t)
	none := core.Data{"stay_names": false, "tax_refunds": false, "ledger": false, "journals": false}
	if !reflect.DeepEqual(initial, core.Data{"enabled": false, "token": nil, "url": nil, "expires_on": nil, "expires_at": nil, "mode": "live", "include": none, "version": int64(0), "updated_by_member_id": nil, "updated_at": nil}) {
		t.Fatal("unsafe initial sharing settings")
	}
	on := s.put(t, 0, core.Data{"enabled": true})
	first := on.String("token")
	raw, err := base64.RawURLEncoding.Strict().DecodeString(first)
	if err != nil || len(raw) != 32 || on["url"] != "https://example.org/s/"+first || !reflect.DeepEqual(on["include"], none) {
		t.Fatal("invalid share URL or exposure by default")
	}
	s.check(t, first, true)
	before, err := json.Marshal([]any{s.Delta.Records, s.Delta.Ops, s.Delta.Groups, s.Delta.Memo})
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(before, []byte(first)) || bytes.Contains(before, []byte(s.link.Secret)) {
		t.Fatal("cleartext credentials in persisted state")
	}
	key := core.Key{Kind: "share", ID: s.BookID}
	grant := s.Image.Records[key]
	if len(grant.Data.String("_nonce")) != 64 || grant.Data.String("_digest") != companions.Digest(first) {
		t.Fatal("missing fresh nonce or digest")
	}
	invitation := companions.Service{Secret: s.link.Secret, PublicURL: s.link.PublicURL}
	s.Seed("invite", s.BookID, grant.Data)
	err = s.Engine.Read(t.Context(), s.Actor, s.BookID, func(v *changes.View) error {
		_, inviteErr := invitation.Invite(v)
		if !errors.Is(inviteErr, fs.ErrInvalid) {
			t.Fatal("an invitation with the same nonce could authenticate a share")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	s.put(t, 1, core.Data{"include": core.Data{"ledger": true, "tax_refunds": true}})
	next := s.put(t, 2, core.Data{"include": core.Data{"stay_names": true, "ledger": false, "journals": false}})
	if next["token"] != first || !reflect.DeepEqual(next["include"], core.Data{"ledger": false, "tax_refunds": true, "stay_names": true, "journals": false}) {
		t.Fatal("partial option edit replaced siblings or link")
	}
	second := s.put(t, 3, core.Data{"rotate": true}).String("token")
	if second == first {
		t.Fatal("rotation reused a token")
	}
	s.check(t, first, false)
	s.check(t, second, true)
	off := s.put(t, 4, core.Data{"enabled": false})
	if off["token"] != nil || off["url"] != nil || off["enabled"] != false || s.Image.Records[key].Data["_digest"] != nil || s.Image.Records[key].Data["_nonce"] != nil {
		t.Fatal("closed link retained a credential")
	}
	s.check(t, second, false)
	third := s.put(t, 5, core.Data{"enabled": true}).String("token")
	if third == first || third == second {
		t.Fatal("reopening reused a token")
	}
	s.check(t, third, true)
	s.check(t, second, false)
	if s.Image.Records[core.Key{Kind: "book", ID: s.BookID}].Version != 1 {
		t.Fatal("share setting changed the book revision")
	}
}

func TestShareRejectsStaleOrMissingVersionBeforeAnyEdit(t *testing.T) {
	s := setup("UTC")
	for _, v := range []int64{0, 1} {
		current := s.get(t)
		old := s.Image
		wrong := 1 - v
		cmd := changes.Command{Name: "setShare", Input: core.Data{"enabled": true}}
		_, err := s.Engine.Execute(t.Context(), s.Request(), cmd)
		if !reflect.DeepEqual(denied(t, err, core.InvalidRequest).Fields, []string{"If-Match"}) {
			t.Fatal("missing version field")
		}
		cmd.Version = &wrong
		_, err = s.Engine.Execute(t.Context(), s.Request(), cmd)
		if !reflect.DeepEqual(denied(t, err, core.VersionConflict).Current, current) || old != s.Image {
			t.Fatal("wrong conflict snapshot or stale write")
		}
		if v == 0 {
			s.put(t, 0, cmd.Input)
		}
	}
}

func TestShareManagementRequiresWebMembershipEvenInAIBatch(t *testing.T) {
	s := setup("UTC")
	token := s.put(t, 0, core.Data{"enabled": true}).String("token")
	ver := int64(1)
	cmd := changes.Command{Name: "setShare", Version: &ver, Input: core.Data{"enabled": false}}
	req := s.Request()
	req.Actor.Via = core.MCP
	req.Actor.AIConnectionID = core.NewID()
	req.Actor.Connection = &core.Connection{Write: true, BookIDs: []string{s.BookID}}
	check := func(want core.Code) {
		t.Helper()
		err := s.Engine.Read(t.Context(), req.Actor, s.BookID, func(v *changes.View) error { _, err := s.link.Settings(v); return err })
		_ = denied(t, err, want)
		_, err = s.Engine.Execute(t.Context(), req, cmd)
		_ = denied(t, err, want)
	}
	check(core.HumanOnly)
	// The gate must reject an AI before it can probe field validity or
	// the existence of a final snapshot, even on a failed mutation.
	_, authErr := s.Engine.Execute(t.Context(), req, changes.Command{Name: "setShare", Version: &ver, Input: core.Data{"mode": "final"}})
	_ = denied(t, authErr, core.HumanOnly)
	_, err := s.Engine.ApplyChanges(t.Context(), req, []changes.Command{cmd}, "")
	_ = denied(t, err, core.HumanOnly)
	req.Actor.UserID = core.NewID()
	check(core.NotFound)
	req.Actor = core.Actor{Via: core.Web, UserID: core.NewID(), MemberID: s.Actor.MemberID}
	check(core.NotFound)
	s.check(t, token, true)
	s.Seed("book", s.BookID, core.Data{"archived": true, "title": "示例之旅", "timezone": "UTC"})
	s.put(t, 1, cmd.Input)
	s.check(t, token, false)
}

func TestShareFinalRequiresSnapshotButNeverPreventsRevocation(t *testing.T) {
	s := setup("UTC")
	cmd := changes.Command{Name: "setShare", Input: core.Data{"enabled": true, "mode": "final"}, Version: new(int64)}
	_, err := s.Engine.Execute(t.Context(), s.Request(), cmd)
	if denied(t, err, core.RuleViolation).Rule != "no_final" {
		t.Fatal("wrong rule")
	}
	manual, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "雾川"}})
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.Engine.Execute(t.Context(), s.Request(), cmd)
	if denied(t, err, core.RuleViolation).Rule != "no_final" {
		t.Fatal("manual snapshot treated as final")
	}
	final, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setFinalSnapshot", Target: core.Object(manual.Body).String("id")})
	if err != nil {
		t.Fatal(err)
	}
	settings := s.put(t, 0, cmd.Input)
	if settings["mode"] != "final" {
		t.Fatal("lost mode")
	}
	s.check(t, settings.String("token"), true)
	delete(s.Image.Snapshots, core.Object(final.Body).String("id"))
	s.put(t, 1, core.Data{"enabled": false})
	s.check(t, settings.String("token"), false)
}

func TestShareRejectsExistingFinalWithoutBook(t *testing.T) {
	s := setup("UTC")
	manual, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "createSnapshot", Input: core.Data{"name": "星原"}})
	if err != nil {
		t.Fatal(err)
	}
	final, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setFinalSnapshot", Target: core.Object(manual.Body).String("id")})
	if err != nil {
		t.Fatal(err)
	}
	// An older binary could have promoted an AI's pre-opening snapshot.
	s.Image.Snapshots[core.Object(final.Body).String("id")].Records = map[core.Key]core.Record{}
	_, err = s.Engine.Execute(t.Context(), s.Request(), changes.Command{Name: "setShare", Input: core.Data{"mode": "final", "enabled": true}, Version: new(int64)})
	if denied(t, err, core.RuleViolation).Rule != "no_final" || s.get(t).Bool("enabled") {
		t.Fatal("published an unreadable final")
	}
}

func TestShareKeyChangeRevokesAndAllowsFreshActivation(t *testing.T) {
	s := setup("UTC")
	first := s.put(t, 0, core.Data{"enabled": true}).String("token")
	s.link.Secret = rand.Text() + rand.Text()
	s.Engine = changes.NewWithRepository(s.Fixture)
	s.link.Register(s.Engine)
	s.check(t, first, false)
	if got := s.get(t); got.Bool("enabled") || got["token"] != nil {
		t.Fatal("link still enabled with changed key")
	}
	fresh := s.put(t, 1, core.Data{"enabled": true}).String("token")
	s.check(t, fresh, true)
	s.check(t, first, false)
	s.Failure = fs.ErrPermission
	for _, bad := range []string{"", first + "a", first[:42], first[:42] + "%", first[:42] + "="} {
		s.check(t, bad, false)
	}
	err := s.link.Read(t.Context(), s.Engine, fresh, nil, nil)
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatal("lookup failure hidden")
	}
}

func TestRetiredExternalPhotoSwitchIsIgnoredOnReadAndRejectedOnWrite(t *testing.T) {
	s := setup("UTC")
	token := s.put(t, 0, core.Data{"enabled": true}).String("token")
	key := core.Key{Kind: "share", ID: s.BookID}
	core.Object(s.Image.Records[key].Data["include"])["external_photos"] = true
	if _, ok := core.Object(s.get(t)["include"])["external_photos"]; ok {
		t.Fatal("old opt-in appeared in share settings")
	}
	s.check(t, token, true)
	version := int64(1)
	for _, value := range []bool{false, true} {
		_, err := s.Engine.Execute(t.Context(), s.Request(), changes.Command{
			Name: "setShare", Version: &version, Input: core.Data{"include": core.Data{"external_photos": value}},
		})
		if !reflect.DeepEqual(denied(t, err, core.InvalidRequest).Fields, []string{"include"}) {
			t.Fatal("retired switch should be invalid")
		}
	}
	s.put(t, 1, core.Data{"include": core.Data{"ledger": true}})
	if _, ok := core.Object(s.Image.Records[key].Data["include"])["external_photos"]; ok {
		t.Fatal("old opt-in survived an edit")
	}
}
