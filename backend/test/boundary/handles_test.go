package boundary_test

import (
	"bytes"
	"encoding/json"
	"go/ast"
	"go/constant"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path"
	"strings"
	"testing"
)

type buildPackage struct {
	ImportPath, Export string
	GoFiles            []string
}

// Ask the Go toolchain for compiled dependencies so go/types sees inferred
// values such as the first return of store.Open, including local aliases.
func backendPackages(t *testing.T, fset *token.FileSet) ([]buildPackage, types.Importer) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "go", "list", "-deps", "-export", "-json=ImportPath,Export,GoFiles", "./...")
	cmd.Dir, cmd.Stderr = "../..", os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var packages []buildPackage
	exports := make(map[string]string)
	dec := json.NewDecoder(bytes.NewReader(out))
	for dec.More() {
		var p buildPackage
		if err := dec.Decode(&p); err != nil {
			t.Fatal(err)
		}
		exports[p.ImportPath] = p.Export
		if strings.HasPrefix(p.ImportPath, module) && len(p.GoFiles) != 0 {
			packages = append(packages, p)
		}
	}
	if len(packages) == 0 {
		t.Fatal("no backend packages found")
	}
	return packages, importer.ForCompiler(fset, "gc", func(dep string) (io.ReadCloser, error) {
		return os.Open(exports[dep])
	})
}

func TestProductionDatabaseHandles(t *testing.T) {
	fset := token.NewFileSet()
	packages, deps := backendPackages(t, fset)
	config := types.Config{Importer: deps}
	for _, p := range packages {
		dir := strings.TrimPrefix(p.ImportPath, module)
		switch dir {
		case storage, "internal/testdb", "internal/changes/testkit":
			continue
		}
		var files []*ast.File
		for _, name := range p.GoFiles {
			file, err := parser.ParseFile(fset, path.Join("../..", dir, name), nil, parser.SkipObjectResolution)
			if err != nil {
				t.Fatal(err)
			}
			files = append(files, file)
		}
		for _, pos := range checkHandles(t, &config, fset, dir, files) {
			t.Errorf("%s: database access outside approved boundary", pos)
		}
	}
}

func checkHandles(t *testing.T, config *types.Config, fset *token.FileSet, dir string, files []*ast.File) []token.Position {
	t.Helper()
	info := &types.Info{Types: make(map[ast.Expr]types.TypeAndValue), Uses: make(map[*ast.Ident]types.Object)}
	if _, err := config.Check(module+dir, fset, files, info); err != nil {
		t.Fatal(err)
	}
	var violations []token.Position
	for id, obj := range info.Uses {
		if !allowedSymbol(dir, obj) {
			violations = append(violations, fset.Position(id.Pos()))
		}
	}
	for _, file := range files {
		ast.PreorderStack(file, nil, func(n ast.Node, stack []ast.Node) bool {
			expr, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			if dir == store || dir == session || dir == feedback {
				if sel, ok := expr.(*ast.SelectorExpr); ok && !allowedQuery(dir, sel, stack, info) {
					violations = append(violations, fset.Position(sel.Pos()))
				}
				return true
			}
			v := info.Types[expr]
			if v.IsValue() && isPool(v.Type) && !poolDestination(dir, stack, info) {
				violations = append(violations, fset.Position(expr.Pos()))
			}
			return true
		})
	}
	return violations
}

// Pool-owning infrastructure must use inspectable SQL, including queries
// assembled from named constants. Only the migrator executes embedded files.
func allowedQuery(dir string, sel *ast.SelectorExpr, stack []ast.Node, info *types.Info) bool {
	obj := info.Uses[sel.Sel]
	if obj == nil || obj.Pkg() == nil || !strings.HasPrefix(obj.Pkg().Path(), pgx) {
		return true
	}
	switch obj.Name() {
	case "SendBatch", "CopyFrom", "PgConn", "Prepare":
		return false
	case "Exec", "Query", "QueryRow":
		call, ok := stack[len(stack)-1].(*ast.CallExpr)
		if !ok || call.Fun != sel || len(call.Args) < 2 {
			return false
		}
		query := info.Types[call.Args[1]].Value
		if query == nil {
			fn, ok := stack[1].(*ast.FuncDecl)
			if dir != store || !ok || fn.Recv == nil || fn.Name.Name != "apply" || obj.Name() != "Exec" {
				return false
			}
			receiver, ok := fn.Recv.List[0].Type.(*ast.Ident)
			return ok && receiver.Name == "migration"
		}
		return query.Kind() == constant.String && len(sqlViolations(dir, constant.StringVal(query))) == 0
	}
	return true
}

// An import exception for diagnostics permits error types and their fields,
// never connection constructors. The engine only needs the pool type.
func allowedSymbol(dir string, obj types.Object) bool {
	if obj.Pkg() == nil {
		return true
	}
	switch obj.Pkg().Path() {
	case pgx + "/pgconn":
		if dir == "internal/diagnostic" {
			field, ok := obj.(*types.Var)
			return ok && field.IsField() || obj.Name() == "PgError" || obj.Name() == "ConnectError" || obj.Name() == "ParseConfigError"
		}
	case pgx + "/pgxpool":
		if dir == "internal/changes" {
			return obj.Name() == "Pool"
		}
	}
	return true
}

func isPool(typ types.Type) bool {
	ptr, ok := types.Unalias(typ).(*types.Pointer)
	if !ok {
		return false
	}
	n, ok := types.Unalias(ptr.Elem()).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == pgx+"/pgxpool" && n.Obj().Name() == "Pool"
}

// Check the consuming API, even if its parameter type is any or an interface.
// A call to Pool.Exec or a method value must not slip through the wiring layer.
func poolDestination(dir string, stack []ast.Node, info *types.Info) bool {
	switch use := stack[len(stack)-1].(type) {
	case *ast.SelectorExpr:
		return dir == command && use.Sel.Name == "Close"
	case *ast.CallExpr:
		sel, ok := use.Fun.(*ast.SelectorExpr)
		if !ok {
			return false
		}
		target := qualified(info.Uses[sel.Sel])
		if dir == "internal/changes" {
			return target == module+storage+".New"
		}
		if dir == command {
			switch target {
			case module + "internal/changes.New", module + "internal/server.New", module + session + ".New",
				module + feedback + ".New", module + store + ".Migrate", module + store + ".MigrateVersions":
				return true
			}
		}
	}
	return false
}

func qualified(obj types.Object) string {
	if obj == nil || obj.Pkg() == nil {
		return ""
	}
	return obj.Pkg().Path() + "." + obj.Name()
}
