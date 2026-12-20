package companions

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"reflect"
	"strings"
	"testing"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes"
	"github.com/Nanako1900/TravelPaper/backend/internal/changes/testkit"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
)

func accept(token, id string) changes.Command {
	cmd := changes.Command{Name: "acceptInvite", Target: Digest(token)}
	if id != "" {
		cmd.Input = core.Data{"member_id": id}
	}
	return cmd
}

func (b *book) invite(t *testing.T, a core.Actor, want core.Data) error {
	t.Helper()
	return b.Engine.Read(t.Context(), a, b.BookID, func(v *changes.View) error {
		got, err := b.service.Invite(v)
		if !reflect.DeepEqual(got, want) {
			t.Fatal("unexpected invitation state or URL")
		}
		return err
	})
}

func (b *book) enable(t *testing.T, a core.Actor, rotate bool) string {
	t.Helper()
	cmd := changes.Command{Name: "setInvite", Input: core.Data{"enabled": true, "rotate": rotate}}
	res := b.write(t, b.request(a), cmd, 200)
	state := core.Object(res.Body)
	token, ok := strings.CutPrefix(state.String("url"), "https://travel.example.org/join/")
	if !ok || Digest(token) == "" || len(state) != 2 || !state.Bool("enabled") {
		t.Fatal("enabled link missing configured origin or valid token")
	}
	if err := b.invite(t, a, state); err != nil {
		t.Fatal(err)
	}
	return token
}

func (b *book) invalidLink(t *testing.T, token string) {
	t.Helper()
	i, err := b.Engine.InviteCover(t.Context(), Digest(token), b.Actor)
	problem, ok := errors.AsType[*core.Error](err)
	if !ok || problem.Code != core.NotFound || !reflect.DeepEqual(i, changes.Invitation{}) {
		t.Fatal("invalid link returned a cover or a distinguishable error")
	}
	b.reject(t, changes.Request{Actor: account("团团")}, accept(token, ""), &core.Error{Code: core.NotFound})
}

func TestDigestChecksTheContractAlphabetAndLength(t *testing.T) {
	for _, invalid := range []string{"", "a/b", "?", "\n", " ", "雾川", strings.Repeat("a", 257)} {
		if Digest(invalid) != "" {
			t.Fatal("invalid token accepted")
		}
	}
	for _, valid := range []string{"a", "AZaz09._~-", strings.Repeat("a", 256)} {
		sum := sha256.Sum256([]byte(valid))
		if Digest(valid) != hex.EncodeToString(sum[:]) {
			t.Fatal("lookup key does not match the token bytes")
		}
	}
}

func TestSetInviteValidatesFlagsAndRestrictsURLReads(t *testing.T) {
	b := newBook()
	for _, tc := range []struct {
		input core.Data
		field string
	}{
		{nil, "enabled"}, {core.Data{"enabled": nil}, "enabled"}, {core.Data{"enabled": 1}, "enabled"},
		{core.Data{"enabled": true, "rotate": nil}, "rotate"}, {core.Data{"enabled": true, "rotate": "true"}, "rotate"},
		{core.Data{"enabled": false, "rotate": true}, "rotate"}, {core.Data{"enabled": true, "_nonce": "x"}, "body"},
	} {
		b.reject(t, b.Request(), changes.Command{Name: "setInvite", Input: tc.input}, core.Invalid(tc.field))
	}
	if err := b.invite(t, b.Actor, core.Data{"enabled": false, "url": nil}); err != nil {
		t.Fatal(err)
	}
	b.enable(t, b.Actor, false)
	mcp := b.Actor
	mcp.Via, mcp.AIConnectionID = core.MCP, core.NewID()
	mcp.Connection = &core.Connection{BookIDs: []string{b.BookID}, Write: true}
	for _, tc := range []struct {
		actor core.Actor
		code  core.Code
	}{{testkit.New().Actor, core.NotFound}, {mcp, core.HumanOnly}, {core.Actor{}, core.Unauthenticated}} {
		err := b.invite(t, tc.actor, nil)
		if got, ok := errors.AsType[*core.Error](err); !ok || got.Code != tc.code {
			t.Fatalf("invite read error = %v, want %s", err, tc.code)
		}
	}
}

func TestInviteLifecycleNeverRevivesOldLinksOrChangesBookVersion(t *testing.T) {
	b := newBook()
	peer := b.addActor("小禾", 2)
	before := b.record("book", b.BookID)
	first := b.enable(t, b.Actor, false)
	repeat := b.enable(t, peer, false)
	row := b.record("invite", b.BookID)
	if first != repeat || row.Data["_invited_by_member_id"] != b.Actor.MemberID || row.Version != 2 {
		t.Fatal("repeat replaced link or original inviter")
	}
	second := b.enable(t, peer, true)
	if second == first || b.record("invite", b.BookID).Data["_invited_by_member_id"] != peer.MemberID {
		t.Fatal("rotation failed to issue a link for the new inviter")
	}
	b.invalidLink(t, first)
	off := core.Data{"enabled": false, "url": nil}
	closed := b.write(t, b.Request(), changes.Command{Name: "setInvite", Input: core.Data{"enabled": false}}, 200)
	if !reflect.DeepEqual(closed.Body, off) || b.invite(t, peer, off) != nil ||
		!reflect.DeepEqual(b.record("invite", b.BookID).Data, core.Data{"enabled": false}) {
		t.Fatal("close did not clear the link and stored material")
	}
	b.cannotUndo(t, closed.GroupID)
	b.invalidLink(t, second)
	third := b.enable(t, peer, false)
	if third == second || third == first || !reflect.DeepEqual(before, b.record("book", b.BookID)) {
		t.Fatal("reopening revived an old link or changed the book")
	}
	b.invalidLink(t, first)
	b.invalidLink(t, second)
	b.invalidLink(t, "")
}

func TestInviteStoresNoTokenAndShowsOnlyStateInHistory(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	r := b.record("invite", b.BookID)
	nonce, digest := r.Data.String("_nonce"), r.Data.String("_digest")
	if nonce == "" || digest != Digest(token) || r.Data["_invited_by_member_id"] != b.Actor.MemberID ||
		!r.Data.Bool("enabled") || len(r.Data) != 4 || b.service.token(core.NewID(), nonce) == token {
		t.Fatal("unexpected invitation storage or token scope")
	}
	other := newBook()
	if other.service.token(b.BookID, nonce) == token {
		t.Fatal("different application secrets produced the same link")
	}
	private, err := json.Marshal(b.Image.Groups)
	if err != nil || bytes.Contains(private, []byte(token)) || bytes.Contains(private, []byte(b.service.Secret)) {
		t.Fatal("history unexpectedly contains plaintext link material")
	}
	err = b.Engine.ReadHistory(t.Context(), b.Actor, b.BookID, func(v *changes.View) error {
		change, readErr := v.Change(b.Delta.Ops[0].GroupID)
		if readErr != nil {
			return readErr
		}
		pub, marshalErr := json.Marshal(change)
		if marshalErr != nil || bytes.Contains(pub, []byte(nonce)) || bytes.Contains(pub, []byte(digest)) {
			t.Fatal("invitation storage was exposed in public history")
		}
		ops, ok := change["ops"].([]core.Data)
		want := []core.Data{{"name": "invite_enabled", "before": nil, "after": true}}
		if !ok || len(ops) != 1 || ops[0]["entity"] != "book" || ops[0]["entity_id"] != b.BookID ||
			ops[0]["action"] != "update" || !reflect.DeepEqual(ops[0]["fields"], want) {
			t.Fatal("history did not project the invitation as a book setting")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestBrokenInvitationFailsWithRedactedDiagnostics(t *testing.T) {
	b := newBook()
	token := b.enable(t, b.Actor, false)
	data := b.record("invite", b.BookID).Data
	data["_digest"] = Digest("x")
	err := b.invite(t, b.Actor, nil)
	if !errors.Is(err, fs.ErrInvalid) {
		t.Fatalf("expected invalid stored digest, got %v", err)
	}
	var logs bytes.Buffer
	diagnostic.Failure(diagnostic.New(&logs, slog.LevelInfo, "", ""), "handle request", err)
	var line struct {
		Modules, Steps []string
		Reason         string
	}
	if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(line.Modules, []string{"changes", "companions"}) ||
		!reflect.DeepEqual(line.Steps, []string{"read book", "verify invitation"}) || line.Reason != "invalid argument" {
		t.Fatal("missing invitation failure context")
	}
	for _, private := range []string{token, b.service.Secret, data.String("_nonce"), data.String("_digest"), b.BookID, b.Actor.UserID} {
		if strings.Contains(logs.String(), private) {
			t.Fatal("invitation data leaked into diagnostics")
		}
	}
	t.Log(logs.String())
}
