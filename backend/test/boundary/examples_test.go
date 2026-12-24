package boundary_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"path"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestImportExamples(t *testing.T) {
	const domain = "internal/members/edit.go"
	for _, tc := range []struct {
		file, alias, dep string
		allowed          bool
	}{
		{domain, "engine", module + "internal/changes", true},
		{domain, "db", pgx + "/pgxpool", false},
		{domain, ".", pgx, false},
		{domain, "db", module + store, false},
		{domain, "_", "database/sql", false},
		{"scripts/seed.go", "_", "github.com/lib/pq", false},
		{"cmd/cleanup/main.go", "_", "github.com/jackc/pgconn", false},
		{"internal/changes/write.go", "", module + storage, false},
		{constructor, "", module + storage, true},
		{"internal/web/api.go", "", module + "internal/testdb", false},
		{"cmd/travelpaper/seed.go", "", module + "internal/changes/testkit", false},
		{"internal/members/edit_test.go", "", module + "internal/changes/testkit", true},
		{"internal/web/api_test.go", "", module + "internal/testdb", true},
	} {
		t.Run(tc.file+"/"+tc.dep, func(t *testing.T) {
			src := "//go:build integration\n\npackage p\nimport " + tc.alias + " " + strconv.Quote(tc.dep)
			var want []string
			if !tc.allowed {
				want = []string{"forbidden import " + tc.dep}
			}
			if got := inspectSource(t, tc.file, []byte(src)); !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestSQLExamples(t *testing.T) {
	const domain = "internal/members/edit.go"
	for _, tc := range []struct {
		file, statement, forbiddenTable string
	}{
		{domain, "`update member` // DELETE FROM tp_entities", ""},
		{domain, `"UP" + "DATE " + "tp_members SET version = 1"`, "tp_members"},
		{"internal/feedback/store.go", `"INSERT INTO tp_feedback (id) VALUES ($1)"`, ""},
		{"internal/feedback/store.go", `"UPDATE tp_users SET display_name = $1"`, "tp_users"},
		{"internal/feedback/store.go", `"DELETE FROM tp_change_sets"`, "tp_change_sets"},
		{"internal/feedback/store.go", `"SELECT * FROM tp_books"`, "tp_books"},
		{"internal/mcp/tools.go", `"SELECT * FROM tp_feedback"`, "tp_feedback"},
		{"internal/store/migrate.go", `"INSERT INTO tp_schema_migrations VALUES ($1)"`, ""},
		{"internal/store/migrate.go", `"insert into tp_change_sets values ($1)"`, "tp_change_sets"},
		{"internal/session/login.go", `"UPDATE tp_users SET display_name=$1"`, ""},
		{"internal/session/login.go", `"DELETE FROM tp_session_replays WHERE expires_at <= now()"`, ""},
		{"internal/session/oauth.go", `"UPDATE tp_ai_connections SET version = version + 1"`, ""},
		{"internal/session/oauth.go", `"SELECT * FROM tp_oauth_codes JOIN tp_oauth_clients USING (id)"`, ""},
		{"internal/session/oauth.go", `"DELETE FROM tp_oauth_tokens WHERE expires_at <= now()"`, ""},
		{"internal/session/oauth.go", `"DELETE FROM tp_snapshots"`, "tp_snapshots"},
		{"internal/session/oauth.go", `"DELETE FROM tp_oauth_unknown"`, "tp_oauth_unknown"},
		{"internal/oauth/token.go", `"SELECT * FROM tp_oauth_tokens"`, "tp_oauth_tokens"},
		{"internal/mcp/tools.go", `"INSERT INTO tp_operations VALUES ($1)"`, "tp_operations"},
		{"internal/mcp/tools.go", `"UPDATE tp_pages SET data = $1"`, "tp_pages"},
		{"internal/session/login.go", `"DELETE FROM tp_idempotency_keys WHERE expires_at <= now()"`, "tp_idempotency_keys"},
		{"internal/session/login.go", `"SELECT * FROM tp_users JOIN tp_members USING (id)"`, "tp_members"},
		{"internal/session/login.go", "`DELETE FROM tp_sessions; DELETE FROM ONLY public.\"tp_books\"`", "tp_books"},
		{"internal/session/login.go", "`WITH x AS (DELETE /* expired */ FROM\n tp_trash RETURNING id) SELECT * FROM x`", "tp_trash"},
		{"cmd/travelpaper/cleanup.go", `"DELETE FROM tp_entities WHERE deleted_at < now()"`, "tp_entities"},
		{storage + "/purge.go", `"DELETE FROM tp_entities WHERE deleted_at < now()"`, ""},
		{"scripts/seed.sql", "COPY tp_days FROM STDIN", "tp_days"},
	} {
		t.Run(tc.file+"/"+tc.forbiddenTable, func(t *testing.T) {
			src := tc.statement
			if path.Ext(tc.file) == ".go" {
				src = "package p\nconst q = " + tc.statement
			}
			var want []string
			if tc.forbiddenTable != "" {
				want = []string{"forbidden SQL target " + tc.forbiddenTable}
			}
			if got := inspectSource(t, tc.file, []byte(src)); !slices.Equal(got, want) {
				t.Errorf("got %v, want %v", got, want)
			}
		})
	}
}

func TestHandleExamples(t *testing.T) {
	fset := token.NewFileSet()
	_, deps := backendPackages(t, fset)
	config := types.Config{Importer: deps}
	const open = `import ("context"; db "` + module + store + `")
func take(any) {}
func run() {
    link, _ := db.Open(context.Background(), "")
`
	const query = `import p "` + pgx + `/pgxpool"
func run(pool *p.Pool, input string) {
	const table = "tp_entities"
	pool.QueryRow(nil, `
	for _, tc := range []struct {
		name, dir, source, rejected string
	}{
		{"account", session, query + `"SELECT id FROM tp_users") }`, ""},
		{"computed", session, query + `"UPDATE " + table + " SET version=1") }`, "pool.QueryRow"},
		{"dynamic", session, query + `input) }`, "pool.QueryRow"},
		{"dynamicMigration", store, query + `input) }`, "pool.QueryRow"},
		{"close", command, open + "link.Close() }", ""},
		{"interface", command, open + "take(link) }", "link"},
		{"method", command, open + "take(link.Exec) }", "link"},
		{"reader", "internal/web", `import p "` + pgx + `/pgxpool"
type reader struct { Pool *p.Pool }
func leak(r reader) any { return r.Pool }`, "r.Pool"},
		{"classify", "internal/diagnostic", `import c "` + pgx + `/pgconn"
func code(e *c.PgError) string { return e.Code }`, ""},
		{"connect", "internal/diagnostic", `import c "` + pgx + `/pgconn"
var open = c.Connect`, "Connect"},
		{"secondPool", "internal/changes", `import p "` + pgx + `/pgxpool"
var open = p.New`, "New"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := "package p\n" + tc.source
			file, err := parser.ParseFile(fset, tc.name+".go", src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			got := checkHandles(t, &config, fset, tc.dir, []*ast.File{file})
			if tc.rejected == "" && len(got) == 0 {
				return
			}
			if tc.rejected == "" || len(got) != 1 || got[0].Offset != strings.LastIndex(src, tc.rejected) {
				t.Errorf("violations %v, want rejection at %q", got, tc.rejected)
			}
		})
	}
}
