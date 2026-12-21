package store

import (
	"errors"
	"slices"
	"testing"
	"testing/fstest"

	"github.com/Nanako1900/TravelPaper/backend/internal/diagnostic"
	"github.com/Nanako1900/TravelPaper/backend/migrations"
)

func requireStep(t *testing.T, err error, step, file string, version int64) {
	t.Helper()
	var got *diagnostic.StepError
	if !errors.As(err, &got) || got.Err == nil {
		t.Fatalf("want a StepError with cause, got %T", err)
	}
	if got.Step != step || got.Migration != file || got.Version != version {
		t.Fatalf("step=%q migration=%q version=%d, want %q %q %d",
			got.Step, got.Migration, got.Version, step, file, version)
	}
	want := step
	if file != "" {
		want += ": " + file
	}
	if err.Error() != want {
		t.Fatal("error exposed data beyond the operation and embedded file name")
	}
}

func testMigrations() fstest.MapFS {
	return fstest.MapFS{
		"0001_first.up.sql":    {Data: []byte("CREATE TABLE tp_first (id int)")},
		"0001_first.down.sql":  {Data: []byte("DROP TABLE tp_first")},
		"0002_second.up.sql":   {Data: []byte("CREATE TABLE tp_second (id int)")},
		"0002_second.down.sql": {Data: []byte("DROP TABLE tp_second")},
	}
}

func TestMigrationChain(t *testing.T) {
	chain, err := migrationChain(testMigrations())
	if err != nil {
		t.Fatal(err)
	}
	if want := []migration{{1, "0001_first"}, {2, "0002_second"}}; !slices.Equal(chain, want) {
		t.Fatalf("got %v, want %v", chain, want)
	}
}

func TestMigrationChainRejectsIncompleteOrAmbiguousVersions(t *testing.T) {
	for _, tc := range []struct {
		name, step, file string
		version          int64
		change           func(fstest.MapFS)
	}{
		{"missing up", "missing migration pair", "0001_first.down.sql", 1, func(f fstest.MapFS) {
			delete(f, "0001_first.up.sql")
		}},
		{"missing down", "missing migration pair", "0002_second.up.sql", 2, func(f fstest.MapFS) {
			delete(f, "0002_second.down.sql")
		}},
		{"gap", "invalid migration sequence", "0002_second.down.sql", 2, func(f fstest.MapFS) {
			delete(f, "0001_first.up.sql")
			delete(f, "0001_first.down.sql")
		}},
		{"duplicate", "invalid migration sequence", "0001_other.down.sql", 1, func(f fstest.MapFS) {
			f["0001_other.up.sql"] = f["0001_first.up.sql"]
			f["0001_other.down.sql"] = f["0001_first.down.sql"]
		}},
		{"bad filename", "invalid migration filename", "", 0, func(f fstest.MapFS) {
			f["unsafe name.sql"] = f["0001_first.up.sql"]
		}},
		{"empty", "missing migration files", "", 0, func(f fstest.MapFS) { clear(f) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			files := testMigrations()
			tc.change(files)
			_, err := migrationChain(files)
			requireStep(t, err, tc.step, tc.file, tc.version)
		})
	}
}

func TestEmbeddedMigrationPairOutsideWorkingDirectory(t *testing.T) {
	t.Chdir(t.TempDir())
	chain, err := migrationChain(migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	if len(chain) == 0 || chain[0] != (migration{1, "0001_infrastructure"}) {
		t.Fatalf("unexpected migration chain %v", chain)
	}
}

func TestEmbeddedAlbumMigrationPrecedesPhotoSourcesAndCandidates(t *testing.T) {
	chain, err := migrationChain(migrations.Files)
	if err != nil {
		t.Fatal(err)
	}
	// A database already running the album release has applied version 13.
	// Pin this interval only, so later releases can append new migrations.
	want := []migration{
		{13, "0013_album"},
		{14, "0014_photo_sources_and_leg_modes"},
		{15, "0015_candidate_photos"},
	}
	if len(chain) < 15 || !slices.Equal(chain[12:15], want) {
		t.Fatalf("unexpected migration order %v, want versions 13–15 to be %v", chain, want)
	}
}

func TestMigrateRejectsUnknownDirectionBeforeConnecting(t *testing.T) {
	pool, err := Open(t.Context(), testURL)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	requireStep(t, Migrate(t.Context(), pool, "sideways"), "invalid migration direction", "", 0)
	if pool.Stat().NewConnsCount() != 0 {
		t.Fatal("invalid direction reached PostgreSQL")
	}
}
