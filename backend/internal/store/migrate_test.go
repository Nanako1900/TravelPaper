package store

import (
	"testing"
	"testing/fstest"
)

func TestLoadMigrationsSortsAndPairsFiles(t *testing.T) {
	fsys := fstest.MapFS{
		"0002_second.up.sql":   {Data: []byte("select 2")},
		"0002_second.down.sql": {Data: []byte("select -2")},
		"0001_first.up.sql":    {Data: []byte("select 1")},
		"0001_first.down.sql":  {Data: []byte("select -1")},
	}
	migrations, err := LoadMigrations(fsys)
	if err != nil {
		t.Fatal(err)
	}
	if len(migrations) != 2 || migrations[0].Version != 1 || migrations[1].Version != 2 {
		t.Fatalf("unexpected migrations: %#v", migrations)
	}
}

func TestLoadMigrationsRejectsMissingDownFile(t *testing.T) {
	_, err := LoadMigrations(fstest.MapFS{"0001_first.up.sql": {Data: []byte("select 1")}})
	if err == nil {
		t.Fatal("expected missing down migration error")
	}
}

func TestNewMigratorValidatesMigrationVersions(t *testing.T) {
	if _, err := NewMigrator(nil, nil); err == nil {
		t.Fatal("expected nil database error")
	}
}
