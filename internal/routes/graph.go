package routes

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"path/filepath"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

type graph struct {
	dir   string
	files *token.FileSet
	funcs map[string]*function
}

type function struct {
	name                 string
	signature, method    string
	test, root, scaffold bool
	site                 location
	calls                []call
	params               map[types.Object]int
}

type call struct {
	to, tag, problem  string
	tags              []string
	targets           []string
	selection         *tagSelection
	args              map[int]map[string]int64
	open              string
	signature, method string
	treeCarrier       bool
	deferredCall      bool
	site              location
	// A handle made before this call changes the path of its leaves.
	handle
}

type handle struct {
	reset, branch string
}

type location struct {
	File string `json:"file"`
	Line int    `json:"line"`
}

func (g *graph) site(pos token.Pos) location {
	p := g.files.Position(pos)
	return relative(g.dir, p.Filename, p.Line)
}

func relative(dir, file string, line int) location {
	if name, err := filepath.Rel(dir, file); err == nil {
		file = name
	}
	return location{filepath.ToSlash(file), line}
}

func isTest(fn *types.Func) bool {
	name, ok := strings.CutPrefix(fn.Name(), "Test")
	r, _ := utf8.DecodeRuneInString(name)
	args := fn.Signature().Params()
	return ok && !unicode.IsLower(r) && args.Len() == 1 && args.At(0).Type().String() == "*testing.T"
}

func named(t types.Type) *types.Named {
	if t == nil {
		return nil
	}
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	n, _ := t.(*types.Named)
	return n
}

func identity(fn *types.Func) (string, string) {
	name := fn.Name()
	if r := fn.Signature().Recv(); r != nil {
		if n := named(r.Type()); n != nil {
			name = n.Obj().Name() + "." + name
		}
	}
	return fn.Pkg().Path() + "." + name, name
}

func callee(info *types.Info, expr ast.Expr) *types.Func {
	for {
		switch v := ast.Unparen(expr).(type) {
		case *ast.IndexExpr:
			expr = v.X
		case *ast.IndexListExpr:
			expr = v.X
		case *ast.SelectorExpr:
			expr = v.Sel
		case *ast.Ident:
			fn, _ := info.Uses[v].(*types.Func)
			return fn
		default:
			return nil
		}
	}
}

func literal(info *types.Info, c *ast.CallExpr) string {
	if len(c.Args) > 0 {
		if v := info.Types[c.Args[0]].Value; v != nil && v.Kind() == constant.String {
			return constant.StringVal(v)
		}
	}
	return ""
}

// Follow simple local handles, including t.Here().Grow and independent
// branches in one function. A handle stored in an object can also carry a
// prefix from an earlier frame. Only the test run knows that prefix.
type handles map[types.Object]handle

func (h handles) lookup(info *types.Info, expr ast.Expr) handle {
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		return h[info.ObjectOf(e)]
	case *ast.CallExpr:
		target := callee(info, e.Fun)
		if target == nil || target.Pkg() == nil {
			return handle{}
		}
		id, _ := identity(target)
		if id == library+".NewTree" {
			return handle{reset: "new"}
		}
		sel, ok := e.Fun.(*ast.SelectorExpr)
		if !ok {
			return handle{}
		}
		base := h.lookup(info, sel.X)
		switch id {
		case library + ".Tree.Here":
			return handle{reset: "here"}
		case library + ".Tree.Branch":
			name := literal(info, e)
			if name == "" {
				name = "*"
			}
			base.branch = step(base.branch, name)
			return base
		case library + ".Tree.Fork":
			return base
		}
	}
	return handle{}
}

func (h handles) assign(info *types.Info, lhs ast.Expr, rhs ast.Expr) {
	if id, ok := lhs.(*ast.Ident); ok && isTree(info.TypeOf(rhs)) {
		h[info.ObjectOf(id)] = h.lookup(info, rhs)
	}
}

// A call graph gives possible calls, including both arms of a conditional.
// Closures are separate steps. Test helpers and subtests are entry scaffolding.
func (g *graph) scan(info *types.Info, domains tagDomains, callables *callableValues, fn *function, body *ast.BlockStmt) {
	local := handles{}
	returned := map[*ast.FuncLit]bool{}
	closures := 0
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.ReturnStmt:
			// A returned callback executes at its eventual call site.
			for _, result := range x.Results {
				if lit, ok := result.(*ast.FuncLit); ok {
					returned[lit] = true
				}
			}
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, v := range x.Rhs {
					local.assign(info, x.Lhs[i], v)
				}
			}
		case *ast.ValueSpec:
			if len(x.Names) == len(x.Values) {
				for i, v := range x.Values {
					local.assign(info, x.Names[i], v)
				}
			}
		case *ast.FuncLit:
			closures++
			name := fn.name + ".func" + strconv.Itoa(closures)
			key := "closure:" + strconv.Itoa(int(x.Pos()))
			child := &function{name: name, test: fn.test, site: g.site(x.Pos())}
			if sig, ok := info.TypeOf(x).(*types.Signature); ok {
				child.signature = canonicalSignature(sig)
				child.params = parameterIndex(sig)
			}
			// A subtest starts a new testing goroutine.
			if sig, ok := info.TypeOf(x).(*types.Signature); ok && fn.test && sig.Params().Len() == 1 {
				child.scaffold = sig.Params().At(0).Type().String() == "*testing.T"
			}
			g.funcs[key] = child
			g.scan(info, domains, callables, child, x.Body)
			fn.calls = append(fn.calls, call{to: key, site: child.site, deferredCall: returned[x]})
			return false
		case *ast.CallExpr:
			c := call{site: g.site(x.Pos()), args: constantArguments(info, x.Args)}
			treeArg := false
			for _, arg := range x.Args {
				if carriesTree(info.TypeOf(arg), map[types.Type]bool{}) {
					c.treeCarrier = true
				}
				if isTree(info.TypeOf(arg)) {
					treeArg = true
					c.handle = local.lookup(info, arg)
				}
			}
			target := callee(info, x.Fun)
			if target == nil || target.Pkg() == nil {
				tv := info.Types[x.Fun]
				_, literalFunction := ast.Unparen(x.Fun).(*ast.FuncLit)
				if sig := callableSignature(tv.Type); sig != nil && tv.IsValue() && !tv.IsBuiltin() && !literalFunction {
					if targets, ok := callables.targets(x.Fun); ok {
						c.targets = targets
						fn.calls = append(fn.calls, c)
						return true
					}
					c.open = "indirect call can hide event paths from main"
					c.signature = canonicalSignature(sig)
					if treeArg {
						c.problem = "indirect call with a tree"
					}
					fn.calls = append(fn.calls, c)
				}
				return true
			}
			id, _ := identity(target)
			if id == library+".Tree.Grow" {
				if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
					c.handle = local.lookup(info, sel.X)
				}
				c.tag = literal(info, x)
				if c.tag == "" {
					if len(x.Args) > 0 {
						c.tags = domains.values(x.Args[0])
						if selection, ok := domains.selection(x.Args[0], fn.params); ok && stableTagParameter(info, body, fn.params, selection) {
							c.selection = &selection
						}
					}
					if len(c.tags) == 0 {
						c.problem = "dynamic Grow tag"
					}
				}
			} else {
				c.to = id
				if r := target.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
					c.open = "interface call can hide event paths from main"
					c.signature = canonicalSignature(target.Signature())
					c.method = target.Name()
					if treeArg {
						c.problem = "interface call with a tree"
					}
				}
			}
			fn.calls = append(fn.calls, c)
		}
		return true
	})
}

func isTree(t types.Type) bool {
	n := named(t)
	return n != nil && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == library && n.Obj().Name() == "Tree"
}

func parameterIndex(sig *types.Signature) map[types.Object]int {
	out := map[types.Object]int{}
	for i := 0; i < sig.Params().Len(); i++ {
		out[sig.Params().At(i)] = i
	}
	return out
}

func constantArguments(info *types.Info, args []ast.Expr) map[int]map[string]int64 {
	var out map[int]map[string]int64
	for i, arg := range args {
		fields := map[string]int64{}
		if v := info.Types[arg].Value; v != nil && v.Kind() == constant.Int {
			if n, ok := constant.Int64Val(v); ok {
				fields[""] = n
			}
		}
		if lit, ok := ast.Unparen(arg).(*ast.CompositeLit); ok {
			for _, element := range lit.Elts {
				kv, ok := element.(*ast.KeyValueExpr)
				if !ok {
					continue
				}
				id, ok := kv.Key.(*ast.Ident)
				if !ok {
					continue
				}
				v := info.Types[kv.Value].Value
				if v != nil && v.Kind() == constant.Int {
					if n, ok := constant.Int64Val(v); ok {
						fields[id.Name] = n
					}
				}
			}
		}
		if len(fields) > 0 {
			if out == nil {
				out = map[int]map[string]int64{}
			}
			out[i] = fields
		}
	}
	return out
}

func callableSignature(t types.Type) *types.Signature {
	if t == nil {
		return nil
	}
	sig, _ := t.Underlying().(*types.Signature)
	return sig
}

// A caller constant can identify a tag only if the dispatcher retains the
// parameter (or field) through its body. Reject address escapes and writes.
func stableTagParameter(info *types.Info, body *ast.BlockStmt, params map[types.Object]int, s tagSelection) bool {
	var param types.Object
	for obj, i := range params {
		if i == s.parameter {
			param = obj
			break
		}
	}
	if param == nil {
		return false
	}
	switch param.Type().Underlying().(type) {
	case *types.Basic, *types.Struct:
	default:
		return false
	}
	isParam := func(expr ast.Expr) bool {
		id, ok := ast.Unparen(expr).(*ast.Ident)
		return ok && info.ObjectOf(id) == param
	}
	isIndex := func(expr ast.Expr) bool {
		if isParam(expr) {
			return true
		}
		sel, ok := ast.Unparen(expr).(*ast.SelectorExpr)
		return ok && sel.Sel.Name == s.field && isParam(sel.X)
	}
	stable := true
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.AssignStmt:
			for _, lhs := range x.Lhs {
				if isIndex(lhs) {
					stable = false
				}
			}
		case *ast.IncDecStmt:
			if isIndex(x.X) {
				stable = false
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND && isIndex(x.X) {
				stable = false
			}
		case *ast.CallExpr:
			if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && (isParam(sel.X) || isIndex(sel.X)) {
				if f := callee(info, x.Fun); f != nil && f.Signature().Recv() != nil {
					if _, ok := f.Signature().Recv().Type().(*types.Pointer); ok {
						stable = false
					}
				}
			}
		}
		return stable
	})
	return stable
}
