package routes

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strconv"
)

// callableValues follows enumerated local bindings, direct callers of private
// functions, and fields of values ranged over literal registries. An unknown
// alternative leaves the original indirect-call diagnostic in place.
type callableValues struct {
	info       *types.Info
	bindings   map[types.Object][]ast.Expr
	ranges     map[types.Object]ast.Expr
	returns    map[*types.Func][]ast.Expr
	parameters map[types.Object][]ast.Expr
	escaped    map[*types.Func]bool
	owners     map[types.Object]*types.Func
	unknown    map[types.Object]bool
	functions  map[string]*types.Func
}

func findCallableValues(info *types.Info, files []*ast.File) *callableValues {
	v := &callableValues{info: info, bindings: map[types.Object][]ast.Expr{}, ranges: map[types.Object]ast.Expr{}, returns: map[*types.Func][]ast.Expr{}, parameters: map[types.Object][]ast.Expr{}, escaped: map[*types.Func]bool{}, owners: map[types.Object]*types.Func{}, unknown: map[types.Object]bool{}, functions: map[string]*types.Func{}}
	direct := map[*ast.Ident]bool{}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncDecl:
				fn, ok := info.Defs[x.Name].(*types.Func)
				if !ok || x.Body == nil {
					break
				}
				id, _ := identity(fn)
				v.functions[id] = fn
				for i := 0; i < fn.Signature().Params().Len(); i++ {
					v.owners[fn.Signature().Params().At(i)] = fn
				}
				ast.Inspect(x.Body, func(n ast.Node) bool {
					switch r := n.(type) {
					case *ast.FuncLit:
						return false
					case *ast.ReturnStmt:
						if len(r.Results) > 0 {
							v.returns[fn] = append(v.returns[fn], r.Results[0])
						} else {
							v.returns[fn] = append(v.returns[fn], nil)
						}
					}
					return true
				})
			case *ast.ValueSpec:
				for i, id := range x.Names {
					if i < len(x.Values) {
						v.bindings[info.ObjectOf(id)] = append(v.bindings[info.ObjectOf(id)], x.Values[i])
					} else if len(x.Values) > 0 {
						v.bindings[info.ObjectOf(id)] = append(v.bindings[info.ObjectOf(id)], nil)
					}
				}
			case *ast.AssignStmt:
				for i, lhs := range x.Lhs {
					id, ok := lhs.(*ast.Ident)
					if !ok {
						v.markUnknown(lhs)
						continue
					}
					obj := info.ObjectOf(id)
					var rhs ast.Expr
					if i < len(x.Rhs) {
						rhs = x.Rhs[i]
					}
					if x.Tok != token.DEFINE && x.Tok != token.ASSIGN {
						rhs = nil
					}
					v.bindings[obj] = append(v.bindings[obj], rhs)
				}
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					v.markUnknown(x.X)
				}
			case *ast.RangeStmt:
				if id, ok := x.Value.(*ast.Ident); ok {
					if x.Tok == token.DEFINE {
						v.ranges[info.ObjectOf(id)] = x.X
					} else {
						v.unknown[info.ObjectOf(id)] = true
					}
				}
			case *ast.CallExpr:
				fn := callee(info, x.Fun)
				if fn == nil {
					break
				}
				if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
					direct[id] = true
				}
				if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok {
					direct[sel.Sel] = true
				}
				params := fn.Signature().Params()
				for i, arg := range x.Args {
					if fn.Signature().Variadic() && i >= params.Len()-1 {
						i = params.Len() - 1
					}
					if i < params.Len() {
						p := params.At(i)
						v.parameters[p] = append(v.parameters[p], arg)
					}
				}
			}
			return true
		})
	}
	for _, file := range files {
		ast.Inspect(file, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && !direct[id] {
				if fn, ok := info.Uses[id].(*types.Func); ok {
					v.escaped[fn] = true
				}
			}
			return true
		})
	}
	return v
}

// targets resolves a function-valued expression to direct functions or
// closures, including a factory's first return value. The active expressions
// prevent cycles in bindings and recursive factories.
func (v *callableValues) targets(expr ast.Expr) ([]string, bool) {
	ids, ok := v.resolve(expr, map[ast.Expr]bool{})
	slices.Sort(ids)
	return slices.Compact(ids), ok && len(ids) > 0
}

func (v *callableValues) resolve(expr ast.Expr, active map[ast.Expr]bool) ([]string, bool) {
	if expr == nil || active[expr] {
		return nil, false
	}
	active[expr] = true
	defer delete(active, expr)
	if id, ok := ast.Unparen(expr).(*ast.Ident); ok && id.Name == "nil" {
		return nil, true
	}
	if fn := callee(v.info, expr); fn != nil && fn.Pkg() != nil {
		if r := fn.Signature().Recv(); r != nil && types.IsInterface(r.Type()) {
			return nil, false
		}
		id, _ := identity(fn)
		return []string{id}, true
	}
	switch x := ast.Unparen(expr).(type) {
	case *ast.FuncLit:
		return []string{"closure:" + strconv.Itoa(int(x.Pos()))}, true
	case *ast.Ident:
		obj := v.info.ObjectOf(x)
		if v.unknown[obj] || obj == nil || obj.Exported() && obj.Pkg() != nil && obj.Parent() == obj.Pkg().Scope() {
			return nil, false
		}
		if vals := v.bindings[obj]; len(vals) > 0 && v.owners[obj] == nil {
			return v.alternatives(vals, active)
		}
		if source := v.ranges[obj]; source != nil && len(v.bindings[obj]) == 0 {
			return v.resolve(source, active)
		}
		if fn := v.owners[obj]; fn != nil && !fn.Exported() && !v.escaped[fn] && len(v.bindings[obj]) == 0 {
			return v.alternatives(v.parameters[obj], active)
		}
	case *ast.CallExpr:
		if fn := callee(v.info, x.Fun); fn != nil {
			return v.alternatives(v.returns[fn], active)
		}
		called, ok := v.resolve(x.Fun, active)
		if !ok {
			return nil, false
		}
		var returns []ast.Expr
		for _, id := range called {
			values := v.returns[v.functions[id]]
			if len(values) == 0 {
				return nil, false
			}
			returns = append(returns, values...)
		}
		return v.alternatives(returns, active)
	case *ast.CompositeLit:
		switch v.info.TypeOf(x).Underlying().(type) {
		case *types.Array, *types.Slice:
			var values []ast.Expr
			for _, element := range x.Elts {
				if kv, ok := element.(*ast.KeyValueExpr); ok {
					element = kv.Value
				}
				values = append(values, element)
			}
			return v.alternatives(values, active)
		}
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			obj := v.info.ObjectOf(id)
			if source := v.ranges[obj]; source != nil && len(v.bindings[obj]) == 0 && !v.unknown[obj] {
				fields, ok := v.registryFields(source, x.Sel.Name)
				if ok {
					return v.alternatives(fields, active)
				}
			}
		}
	}
	return nil, false
}

func (v *callableValues) alternatives(exprs []ast.Expr, active map[ast.Expr]bool) ([]string, bool) {
	var ids []string
	if len(exprs) == 0 {
		return nil, false
	}
	for _, expr := range exprs {
		targets, ok := v.resolve(expr, active)
		if !ok {
			return nil, false
		}
		ids = append(ids, targets...)
	}
	return ids, true
}

func (v *callableValues) registryFields(source ast.Expr, field string) ([]ast.Expr, bool) {
	call, ok := source.(*ast.CallExpr)
	if !ok {
		return nil, false
	}
	fn := callee(v.info, call.Fun)
	if fn == nil {
		return nil, false
	}
	var fields []ast.Expr
	for _, ret := range v.returns[fn] {
		list, ok := ret.(*ast.CompositeLit)
		if !ok {
			return nil, false
		}
		for _, element := range list.Elts {
			entry, ok := element.(*ast.CompositeLit)
			if !ok {
				return nil, false
			}
			st, ok := v.info.TypeOf(entry).Underlying().(*types.Struct)
			if !ok {
				return nil, false
			}
			var value ast.Expr
			for i, e := range entry.Elts {
				if kv, ok := e.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == field {
						value = kv.Value
					}
				} else if i < st.NumFields() && st.Field(i).Name() == field {
					value = e
				}
			}
			if value == nil {
				return nil, false
			}
			fields = append(fields, value)
		}
	}
	return fields, len(fields) > 0
}

// An address or field mutation can hide a new value through an alias.
func (v *callableValues) markUnknown(expr ast.Expr) {
	switch x := ast.Unparen(expr).(type) {
	case *ast.Ident:
		v.unknown[v.info.ObjectOf(x)] = true
	case *ast.SelectorExpr:
		v.markUnknown(x.X)
	case *ast.IndexExpr:
		v.markUnknown(x.X)
	}
}
