// Package routes inventories Go calls and compares them with Destiny test evidence.
package routes

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/rm4n0s/errors"
)

const library = "github.com/rm4n0s/destiny"
const buildTag = "-tags=destiny_routes"

type goPackage struct {
	Dir, ImportPath, Name, Export, ForTest       string
	GoFiles, CgoFiles, TestGoFiles, XTestGoFiles []string
	Deps                                         []string
	DepOnly                                      bool
	Module                                       *struct{ Main bool }
}

// Use go list for build constraints, module replacements and the same export
// data that the tests will see. Never try to infer types from import spellings.
func load(ctx context.Context, dir string, patterns []string, stderr io.Writer) (*graph, error) {
	const fields = "-json=Dir,ImportPath,Name,Export,ForTest,GoFiles,CgoFiles,TestGoFiles,XTestGoFiles,DepOnly,Module,Deps"
	cmd := exec.CommandContext(ctx, "go", append([]string{"list", buildTag, "-deps", "-test", "-export", fields, "--"}, patterns...)...)
	cmd.Dir, cmd.Stderr = dir, stderr
	b, err := cmd.Output()
	if err != nil {
		return nil, errors.NewErr("RoutesListFailed", err)
	}
	var selected []goPackage
	exports := map[string]string{}
	found := false
	dec := json.NewDecoder(bytes.NewReader(b))
	for dec.More() {
		var p goPackage
		if err := dec.Decode(&p); err != nil {
			return nil, errors.NewErr("RoutesListInvalid", err)
		}
		if p.ForTest != "" || strings.HasSuffix(p.ImportPath, ".test") && p.Name == "main" {
			continue
		}
		exports[p.ImportPath] = p.Export
		if p.ImportPath == library {
			found = true
			if !slices.Contains(p.GoFiles, "routes_on.go") {
				return nil, errors.New("RoutesVersion", "update the target's Destiny dependency to a version with destiny routes support")
			}
		}
		if !p.DepOnly || p.Module != nil && p.Module.Main && p.ImportPath != library {
			selected = append(selected, p)
		}
	}
	if !found {
		return nil, errors.New("RoutesNoDestiny", "no selected package or test imports "+library)
	}
	g := &graph{dir: dir, funcs: map[string]*function{}, files: token.NewFileSet()}
	imp := importer.ForCompiler(g.files, "gc", func(path string) (io.ReadCloser, error) {
		return os.Open(exports[path])
	})
	for _, p := range selected {
		files := slices.Concat(p.GoFiles, p.CgoFiles)
		if !p.DepOnly {
			files = append(files, p.TestGoFiles...)
		}
		if err := g.parse(imp, p.Dir, p.ImportPath, files, !p.DepOnly && p.Name == "main" && (p.ImportPath == library || slices.Contains(p.Deps, library))); err != nil {
			return nil, err
		}
		if !p.DepOnly {
			if err := g.parse(imp, p.Dir, p.ImportPath+"_test", p.XTestGoFiles, false); err != nil {
				return nil, err
			}
		}
	}
	return g, nil
}

func (g *graph) parse(imp types.Importer, dir, path string, names []string, main bool) error {
	if len(names) == 0 {
		return nil
	}
	var files []*ast.File
	for _, name := range names {
		f, err := parser.ParseFile(g.files, filepath.Join(dir, name), nil, parser.SkipObjectResolution)
		if err != nil {
			return errors.NewErr("RoutesParseFailed", err)
		}
		files = append(files, f)
	}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Uses: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	cfg := types.Config{Importer: imp, FakeImportC: true}
	if _, err := cfg.Check(path, g.files, files, info); err != nil {
		return errors.NewErr("RoutesTypesFailed", err)
	}
	domains := findTagDomains(info, files)
	var production []*ast.File
	for i, f := range files {
		if !strings.HasSuffix(names[i], "_test.go") {
			production = append(production, f)
		}
	}
	callables := findCallableValues(info, production)
	testCallables := findCallableValues(info, files)
	for i, f := range files {
		test := strings.HasSuffix(names[i], "_test.go")
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == "_" {
				continue
			}
			obj, ok := info.Defs[fn.Name].(*types.Func)
			if !ok {
				continue
			}
			id, name := identity(obj)
			root := fn.Recv == nil && (main && name == "main" || test && isTest(obj))
			node := &function{name: name, test: test, site: g.site(fn.Pos()), root: root, signature: canonicalSignature(obj.Signature()), params: parameterIndex(obj.Signature())}
			if fn.Recv != nil {
				node.method = fn.Name.Name
			}
			g.funcs[id] = node
			if test {
				g.scan(info, domains, testCallables, node, fn.Body)
			} else {
				g.scan(info, domains, callables, node, fn.Body)
			}
		}
	}
	return nil
}
