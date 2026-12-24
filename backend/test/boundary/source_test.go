// Package boundary_test checks the production paths into the change engine.
package boundary_test

import (
	"crypto/sha256"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

const (
	module      = "github.com/Nanako1900/TravelPaper/backend/"
	storage     = "internal/changes/internal/storage"
	constructor = "internal/changes/postgres.go"
	command     = "cmd/travelpaper"
	store       = "internal/store"
	session     = "internal/session"
	feedback    = "internal/feedback"
	pgx         = "github.com/jackc/pgx/v5"
)

// Walk the source tree so a new command, script or build-tagged file cannot
// silently escape the checks by being absent from the current build.
func TestProductionDatabaseBoundary(t *testing.T) {
	root := os.DirFS("../..")
	if _, err := fs.Stat(root, "go.mod"); err != nil {
		t.Fatal(err)
	}
	err := fs.WalkDir(root, ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			switch entry.Name() {
			case "vendor", "testdata", "bin", ".git":
				return fs.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(name, ".go") && !strings.HasSuffix(name, ".sql") {
			return nil
		}
		data, err := fs.ReadFile(root, name)
		if err != nil {
			return err
		}
		for _, violation := range inspectSource(t, name, data) {
			t.Errorf("%s: %s", name, violation)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func inspectSource(t *testing.T, name string, data []byte) []string {
	t.Helper()
	dir := path.Dir(name)
	if strings.HasSuffix(name, "_test.go") || dir == "internal/testdb" || dir == "internal/changes/testkit" {
		return nil
	}
	if strings.HasSuffix(name, ".sql") {
		if reviewed, ok := dataMigrations[name]; ok {
			source := strings.ReplaceAll(string(data), "\r\n", "\n")
			if fmt.Sprintf("%x", sha256.Sum256([]byte(source))) != reviewed {
				return []string{"data migration changed; review the SQL and update its digest"}
			}
			return nil
		}
		return sqlViolations(dir, string(data))
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, data, parser.SkipObjectResolution)
	if err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, spec := range file.Imports {
		dep, err := strconv.Unquote(spec.Path.Value)
		if err != nil {
			t.Fatal(err)
		}
		if !allowedImport(name, dep) {
			problems = append(problems, "forbidden import "+dep)
		}
	}
	if dir != storage {
		ast.Inspect(file, func(n ast.Node) bool {
			if s, ok := literal(n); ok {
				problems = append(problems, sqlViolations(dir, s)...)
				return false
			}
			return true
		})
	}
	return problems
}

func allowedImport(name, dep string) bool {
	dir := path.Dir(name)
	switch dep {
	case module + "internal/testdb", module + "internal/changes/testkit":
		return false
	case module + store:
		return dir == command
	case module + "migrations":
		return dir == store
	case module + storage:
		return name == constructor
	case module + session:
		return dir == command || dir == "internal/web"
	case pgx, pgx + "/pgxpool", pgx + "/pgconn":
		return dir == storage || dir == store || dir == session || dir == feedback && dep != pgx+"/pgconn" ||
			dir == "internal/diagnostic" && dep == pgx+"/pgconn" ||
			name == constructor && dep == pgx+"/pgxpool"
	}
	// Reject alternate paths including side-effect imports and older pgx versions.
	for _, root := range []string{"database/sql", "github.com/jackc", "github.com/lib/pq", "github.com/jmoiron/sqlx", "gorm.io", "github.com/go-pg/pg", "github.com/uptrace/bun"} {
		if dep == root || strings.HasPrefix(dep, root+"/") {
			return false
		}
	}
	return true
}

// Combine adjacent string literals so formatting a long statement over several
// lines does not hide its target. Dynamic SQL is covered separately by restricting
// who can hold a database handle.
func literal(n ast.Node) (string, bool) {
	switch v := n.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING {
			s, err := strconv.Unquote(v.Value)
			return s, err == nil
		}
	case *ast.ParenExpr:
		return literal(v.X)
	case *ast.BinaryExpr:
		if v.Op == token.ADD {
			left, a := literal(v.X)
			right, b := literal(v.Y)
			return left + right, a && b
		}
	}
	return "", false
}

// Recognize static SQL targets, including writable CTEs and schema-qualified
// partitions. This is an extra check for the infrastructure packages that do
// need a connection. It is not a PostgreSQL parser.
var (
	sqlComments = regexp.MustCompile(`(?s)/\*.*?\*/|--[^\n]*`)
	sqlTarget   = regexp.MustCompile(`(?i)\b(?:(?:insert|merge)\s+into|update|from|join|truncate(?:\s+table)?|copy)\s+(?:only\s+)?(?:"?\w+"?\s*\.\s*)?"?(tp_\w+)\b`)
)

func sqlViolations(dir, s string) []string {
	if dir == storage {
		return nil
	}
	var problems []string
	for _, match := range sqlTarget.FindAllStringSubmatch(sqlComments.ReplaceAllString(s, " "), -1) {
		table := strings.ToLower(match[1])
		if dir == store && table == "tp_schema_migrations" {
			continue
		}
		if dir == feedback {
			switch table {
			case "tp_feedback", "tp_feedback_images", "tp_feedback_events", "tp_feedback_replies", "tp_feedback_keys", "tp_feedback_rate", "tp_feedback_withdrawn":
				continue
			case "tp_users":
				if strings.EqualFold(match[0], "JOIN tp_users") {
					continue
				}
			}
		}
		if dir == session {
			switch table {
			case "tp_users", "tp_sessions", "tp_login_states", "tp_session_replays",
				"tp_app_codes", "tp_app_sessions",
				"tp_oauth_clients", "tp_oauth_codes", "tp_oauth_tokens", "tp_ai_connections":
				continue
			}
		}
		problems = append(problems, "forbidden SQL target "+table)
	}
	return problems
}

// These embedded data conversions run only in the migration transaction.
// Pin the reviewed file as well as its path. Neither a new migration, an
// application query, nor a new statement on an existing table inherits this.
var dataMigrations = map[string]string{
	"migrations/0020_feedback.down.sql":                    "26e771a3c934167e14834ffcc761e5983ab4a325fadb4b70c89855262be51414",
	"migrations/0014_photo_sources_and_leg_modes.up.sql":   "6ff422542cb45bcd7186ade1e8c1dfab283c8ead17f6f087d2c7eaee18fd8cb9",
	"migrations/0014_photo_sources_and_leg_modes.down.sql": "9b9e54cf662054f4042dbf676b9bacb30bb45736651c0eb3353435e63794d25d",
	"migrations/0015_candidate_photos.down.sql":            "a3dc979249172eb1ac4d547499ef3851504feb904bba85ca0b4d9afec53cb42d",
}

func TestDataMigrationBoundaryChecksBothPathAndContents(t *testing.T) {
	for name := range dataMigrations {
		t.Run(name, func(t *testing.T) {
			source, err := fs.ReadFile(os.DirFS("../.."), name)
			if err != nil {
				t.Fatal(err)
			}
			if problems := inspectSource(t, name, source); len(problems) != 0 {
				t.Fatalf("reviewed migration rejected: %v", problems)
			}
			for _, p := range []string{"scripts/seed.sql", "migrations/0015_copy.up.sql", "migrations/copy/" + path.Base(name)} {
				if len(inspectSource(t, p, source)) == 0 {
					t.Errorf("accepted a copy at %s", p)
				}
			}
			for _, q := range []string{"DELETE FROM tp_operations;", "UPDATE tp_books SET version = 1;", "SELECT * FROM tp_users;"} {
				if len(inspectSource(t, name, []byte(string(source)+"\n"+q))) == 0 || len(inspectSource(t, name, []byte(q))) == 0 {
					t.Fatalf("unreviewed statement accepted at %s", name)
				}
			}
		})
	}
}
