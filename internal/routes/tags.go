package routes

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
)

// tagDomains recognizes fixed private string arrays and functions which
// return only constants or entries from those arrays. Unfamiliar expressions
// retain the dynamic-tag diagnostic.
type tagDomains struct {
	info      *types.Info
	tables    map[types.Object][]string
	returns   map[string][]string
	indexed   map[types.Object]map[int64]string
	selectors map[string]tagSelection
}

func findTagDomains(info *types.Info, files []*ast.File) tagDomains {
	d := tagDomains{info: info, tables: map[types.Object][]string{}, returns: map[string][]string{}, indexed: map[types.Object]map[int64]string{}, selectors: map[string]tagSelection{}}
	for _, f := range files {
		for _, decl := range f.Decls {
			gen, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			for _, spec := range gen.Specs {
				v, ok := spec.(*ast.ValueSpec)
				if !ok || len(v.Names) != len(v.Values) {
					continue
				}
				for i, name := range v.Names {
					obj, ok := info.Defs[name].(*types.Var)
					if !ok || obj.Exported() {
						continue
					}
					lit, ok := v.Values[i].(*ast.CompositeLit)
					if !ok {
						continue
					}
					array, ok := obj.Type().Underlying().(*types.Array)
					if !ok || int64(len(lit.Elts)) != array.Len() {
						continue
					}
					if array.Elem().String() != "string" {
						continue
					}
					var tags []string
					indexed := map[int64]string{}
					var next int64
					for _, elt := range lit.Elts {
						expr := elt
						if kv, ok := elt.(*ast.KeyValueExpr); ok {
							expr = kv.Value
							index, ok := constant.Int64Val(info.Types[kv.Key].Value)
							if !ok {
								tags = nil
								break
							}
							next = index
						}
						str := d.constant(expr)
						if str == "" {
							tags = nil
							break
						}
						tags = append(tags, str)
						indexed[next] = str
						next++
					}
					if len(tags) > 0 {
						slices.Sort(tags)
						d.tables[obj] = slices.Compact(tags)
						d.indexed[obj] = indexed
					}
				}
			}
		}
	}
	// A table is finite only if every use is a read of an element or len.
	// Taking an address, slicing, assigning or passing the table could mutate it.
	for _, f := range files {
		var stack []ast.Node
		ast.Inspect(f, func(n ast.Node) bool {
			if n == nil {
				stack = stack[:len(stack)-1]
				return true
			}
			if id, ok := n.(*ast.Ident); ok {
				obj := info.Uses[id]
				if _, ok := d.tables[obj]; ok && !readOnlyTableUse(stack, id) {
					delete(d.tables, obj)
					delete(d.indexed, obj)
				}
			}
			stack = append(stack, n)
			return true
		})
	}
	for _, f := range files {
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			obj, ok := info.Defs[fn.Name].(*types.Func)
			if !ok || obj.Signature().Results().Len() != 1 || obj.Signature().Results().At(0).Type().String() != "string" {
				continue
			}
			possible := true
			var tags []string
			var selection tagSelection
			var fallback string
			selectionOK := true
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					return false
				}
				r, ok := n.(*ast.ReturnStmt)
				if !ok {
					return true
				}
				if len(r.Results) != 1 {
					possible = false
					return false
				}
				if idx, ok := r.Results[0].(*ast.IndexExpr); ok {
					table, ok := idx.X.(*ast.Ident)
					key, okKey := idx.Index.(*ast.Ident)
					if ok && okKey && obj.Signature().Recv() != nil && info.ObjectOf(key) == obj.Signature().Recv() && d.indexed[info.ObjectOf(table)] != nil && selection.table == nil {
						selection.table = d.indexed[info.ObjectOf(table)]
					} else {
						selectionOK = false
					}
				} else if tag := d.constant(r.Results[0]); tag != "" && fallback == "" {
					fallback = tag
				} else {
					selectionOK = false
				}
				values := d.values(r.Results[0])
				if len(values) == 0 {
					possible = false
				} else {
					tags = append(tags, values...)
				}
				return false
			})
			if possible && len(tags) > 0 {
				id, _ := identity(obj)
				slices.Sort(tags)
				d.returns[id] = slices.Compact(tags)
				if selectionOK && selection.table != nil && validIndexedMapper(info, fn, obj) {
					selection.fallback = fallback
					d.selectors[id] = selection
				}
			}
		}
	}
	return d
}

func readOnlyTableUse(stack []ast.Node, id *ast.Ident) bool {
	if len(stack) == 0 {
		return false
	}
	parent := stack[len(stack)-1]
	if call, ok := parent.(*ast.CallExpr); ok {
		name, ok := call.Fun.(*ast.Ident)
		return ok && name.Name == "len" && len(call.Args) == 1 && call.Args[0] == id
	}
	index, ok := parent.(*ast.IndexExpr)
	if !ok || index.X != id {
		return false
	}
	outerIndex := len(stack) - 2
	for outerIndex >= 0 {
		if _, ok := stack[outerIndex].(*ast.ParenExpr); !ok {
			break
		}
		outerIndex--
	}
	if outerIndex < 0 {
		return true
	}
	switch outer := stack[outerIndex].(type) {
	case *ast.AssignStmt:
		for _, lhs := range outer.Lhs {
			if ast.Unparen(lhs) == index {
				return false
			}
		}
		return true
	case *ast.IncDecStmt:
		return false
	case *ast.UnaryExpr:
		return false
	}
	return true
}

func (d tagDomains) constant(expr ast.Expr) string {
	v := d.info.Types[expr].Value
	if v != nil && v.Kind() == constant.String {
		return constant.StringVal(v)
	}
	return ""
}

func (d tagDomains) values(expr ast.Expr) []string {
	if tag := d.constant(expr); tag != "" {
		return []string{tag}
	}
	switch x := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return d.tables[d.info.ObjectOf(id)]
		}
	case *ast.CallExpr:
		if target := callee(d.info, x.Fun); target != nil && target.Pkg() != nil {
			id, _ := identity(target)
			return d.returns[id]
		}
	}
	return nil
}

// tagSelection describes a finite lookup by a constant parameter or one of
// its fields. A fallback is the mapper's explicit out-of-range tag.
type tagSelection struct {
	table     map[int64]string
	fallback  string
	parameter int
	field     string
}

func (d tagDomains) selection(expr ast.Expr, params map[types.Object]int) (tagSelection, bool) {
	var s tagSelection
	var index ast.Expr
	switch x := ast.Unparen(expr).(type) {
	case *ast.IndexExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			s.table = d.indexed[d.info.ObjectOf(id)]
			index = x.Index
		}
	case *ast.CallExpr:
		if f := callee(d.info, x.Fun); f != nil && f.Pkg() != nil {
			id, _ := identity(f)
			s = d.selectors[id]
			if sel, ok := x.Fun.(*ast.SelectorExpr); ok {
				index = sel.X
			}
		}
	}
	if s.table == nil || index == nil {
		return s, false
	}
	if field, ok := ast.Unparen(index).(*ast.SelectorExpr); ok {
		s.field = field.Sel.Name
		index = field.X
	}
	id, ok := ast.Unparen(index).(*ast.Ident)
	if !ok {
		return s, false
	}
	n, ok := params[d.info.ObjectOf(id)]
	s.parameter = n
	return s, ok
}

// Only correlate a mapper with a direct array lookup and the conventional
// explicit bounds guard. A finite set of returns alone cannot establish
// which particular input selects a tag.
func validIndexedMapper(info *types.Info, decl *ast.FuncDecl, fn *types.Func) bool {
	body := decl.Body.List
	indexedReturn := func(stmt ast.Stmt) *ast.IndexExpr {
		r, ok := stmt.(*ast.ReturnStmt)
		if !ok || len(r.Results) != 1 {
			return nil
		}
		idx, _ := ast.Unparen(r.Results[0]).(*ast.IndexExpr)
		return idx
	}
	if len(body) == 1 {
		return indexedReturn(body[0]) != nil
	}
	if len(body) != 2 {
		return false
	}
	guard, ok := body[0].(*ast.IfStmt)
	if !ok || guard.Init != nil || guard.Else != nil || len(guard.Body.List) != 1 {
		return false
	}
	index := indexedReturn(guard.Body.List[0])
	if index == nil {
		return false
	}
	if _, ok := body[1].(*ast.ReturnStmt); !ok {
		return false
	}
	cond, ok := ast.Unparen(guard.Cond).(*ast.BinaryExpr)
	if !ok || cond.Op != token.LAND {
		return false
	}
	lower, ok := ast.Unparen(cond.X).(*ast.BinaryExpr)
	if !ok || lower.Op != token.GEQ {
		return false
	}
	upper, ok := ast.Unparen(cond.Y).(*ast.BinaryExpr)
	if !ok || upper.Op != token.LSS {
		return false
	}
	receiver := fn.Signature().Recv()
	isReceiver := func(expr ast.Expr) bool {
		id, ok := ast.Unparen(expr).(*ast.Ident)
		return ok && info.ObjectOf(id) == receiver
	}
	zero := info.Types[lower.Y].Value
	if !isReceiver(lower.X) || zero == nil || zero.Kind() != constant.Int || constant.Sign(zero) != 0 {
		return false
	}
	upperIndex := ast.Unparen(upper.X)
	if convert, ok := upperIndex.(*ast.CallExpr); ok && len(convert.Args) == 1 {
		// In the active build the receiver has the same underlying int
		// type; this conversion cannot change its value.
		if info.TypeOf(convert).Underlying().String() != "int" || receiver.Type().Underlying().String() != "int" || !info.Types[convert.Fun].IsType() {
			return false
		}
		upperIndex = convert.Args[0]
	}
	length, ok := ast.Unparen(upper.Y).(*ast.CallExpr)
	if !ok || len(length.Args) != 1 || !isReceiver(upperIndex) {
		return false
	}
	builtin, ok := length.Fun.(*ast.Ident)
	if !ok || info.ObjectOf(builtin) != types.Universe.Lookup("len") {
		return false
	}
	arr, ok := index.X.(*ast.Ident)
	arg, okArg := length.Args[0].(*ast.Ident)
	return ok && okArg && info.ObjectOf(arr) == info.ObjectOf(arg)
}
