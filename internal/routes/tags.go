package routes

import (
	"go/ast"
	"go/constant"
	"go/types"
	"slices"
)

// tagDomains recognizes fixed private string arrays and functions which
// return only constants or entries from those arrays. Unfamiliar expressions
// retain the dynamic-tag diagnostic.
type tagDomains struct {
	info    *types.Info
	tables  map[types.Object][]string
	returns map[string][]string
}

func findTagDomains(info *types.Info, files []*ast.File) tagDomains {
	d := tagDomains{info: info, tables: map[types.Object][]string{}, returns: map[string][]string{}}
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
					for _, elt := range lit.Elts {
						expr := elt
						if kv, ok := elt.(*ast.KeyValueExpr); ok {
							expr = kv.Value
						}
						str := d.constant(expr)
						if str == "" {
							tags = nil
							break
						}
						tags = append(tags, str)
					}
					if len(tags) > 0 {
						slices.Sort(tags)
						d.tables[obj] = slices.Compact(tags)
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
