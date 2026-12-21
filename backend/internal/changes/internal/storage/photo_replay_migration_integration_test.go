//go:build integration

package storage

import (
	"reflect"
	"strings"
	"testing"
	"unicode"

	"github.com/Nanako1900/TravelPaper/backend/internal/changes/internal/state"
	"github.com/Nanako1900/TravelPaper/backend/internal/core"
	"github.com/Nanako1900/TravelPaper/backend/internal/fields"
	"github.com/Nanako1900/TravelPaper/backend/internal/store"
	"github.com/Nanako1900/TravelPaper/backend/internal/testdb"
)

const rollbackLicense = "Unknown license. No permission granted."

// B6 requires every field to exist for public photos and history replay.
// Only own photos may have null URLs and licenses. Even own needs an author.
func requireB6Credit(t *testing.T, credit core.Data) {
	t.Helper()
	if len(credit) != 5 || !fields.Only(credit, "source_name", "source_url", "origin", "author", "license") {
		t.Fatal("rollback left an incomplete B6 credit")
	}
	own := credit.String("origin") == "own"
	for _, key := range []string{"source_name", "author", "license"} {
		if own && key == "license" && credit[key] == nil {
			continue
		}
		if !fields.Text(credit[key], 200) || strings.IndexFunc(credit.String(key), unicode.IsControl) >= 0 {
			t.Fatalf("B6 rejects %s in rollback credit", key)
		}
	}
	if !own || credit["source_url"] != nil {
		url := credit.String("source_url")
		if !strings.HasPrefix(url, "https://") || !fields.URL(url) {
			t.Fatal("B6 rejects rollback URL")
		}
	}
}

func TestPhotoRollbackMakesNewCreditsReadableByB6(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	f.History, f.Snapshots = true, true
	var records []core.Record
	g := f.group()
	for _, origin := range []string{"own", "external", "ai_generated"} {
		r := f.photoRecord(f.stage(t, repo))
		credit := core.Object(r.Data["photo"])
		credit["origin"] = origin
		if origin != "own" {
			credit["source_url"] = "https://example.org/photo.png"
		}
		records = append(records, r)
		operation(g, "create", nil, r)
	}
	snap := f.snapshot("final", records...)
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{
		Records: records, Groups: []*state.Group{g}, Ops: g.Ops, AddSnapshots: []*state.Snapshot{snap},
	}))
	downgradeTo(t, pool, 13)
	img := read(t, repo, f.Scope)
	for i, r := range records {
		want := core.Clone(r)
		credit := core.Object(want.Data["photo"])
		credit["author"], credit["license"] = credit["source_name"], nil
		if credit.String("origin") != "own" {
			credit["license"] = rollbackLicense
		}
		for _, got := range []core.Record{img.Records[r.Key], img.Snapshots[snap.ID].Records[r.Key], img.Groups[g.ID].Ops[i].After} {
			requireB6Credit(t, core.Object(got.Data["photo"]))
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("B6 rollback lost %s photo data or disagreed with history", credit.String("origin"))
			}
		}
	}
}

func TestPhotoMigrationSkipsUnchangedLegsAndShares(t *testing.T) {
	pool := testdb.New(t)
	repo := New(pool)
	f := newBook(t, repo)
	downgradeTo(t, pool, 13)
	share := f.share()
	testdb.Require(t, write(t, repo, f.Scope, &state.Delta{Records: []core.Record{f.routeRecord("walk"), share}}))
	// Values alone cannot detect an unnecessary UPDATE. Check the row versions
	// assigned by PostgreSQL, independently of the application's version field.
	rowVersions := func() [2]string {
		t.Helper()
		var xs [2]string
		testdb.Require(t, pool.QueryRow(t.Context(),
			"SELECT (SELECT xmin::text FROM tp_legs), (SELECT xmin::text FROM tp_shares)").Scan(&xs[0], &xs[1]))
		return xs
	}
	before := rowVersions()
	testdb.Require(t, store.Migrate(t.Context(), pool, "up"))
	if rowVersions() != before {
		t.Error("upgrade rewrote a walk or a share without an external photo setting")
	}
	share.Version++
	core.Object(share.Data["include"])["external_photos"] = false
	testdb.Require(t, putShareRecord(t, repo, f, share))
	before = rowVersions()
	downgradeTo(t, pool, 13)
	if rowVersions() != before {
		t.Error("rollback rewrote a walk or a share already excluding external photos")
	}
}
