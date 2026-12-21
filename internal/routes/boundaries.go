package routes

import (
	"fmt"
	"go/types"
	"slices"
	"strings"
)

// canonicalSignature identifies the callable type without local parameter
// names. Function values with the same signature can be possible callbacks.
func canonicalSignature(sig *types.Signature) string {
	if sig == nil {
		return ""
	}
	q := func(p *types.Package) string { return p.Path() }
	var b strings.Builder
	for _, tuple := range []*types.Tuple{sig.Params(), sig.Results()} {
		b.WriteByte('(')
		for i := 0; i < tuple.Len(); i++ {
			if i > 0 {
				b.WriteByte(',')
			}
			b.WriteString(types.TypeString(tuple.At(i).Type(), q))
		}
		b.WriteByte(')')
	}
	if sig.Variadic() {
		b.WriteString("...")
	}
	return b.String()
}

func carriesTree(t types.Type, seen map[types.Type]bool) bool {
	if t == nil || seen[t] {
		return false
	}
	seen[t] = true
	if isTree(t) {
		return true
	}
	switch x := types.Unalias(t).Underlying().(type) {
	case *types.Pointer:
		return carriesTree(x.Elem(), seen)
	case *types.Array:
		return carriesTree(x.Elem(), seen)
	case *types.Slice:
		return carriesTree(x.Elem(), seen)
	case *types.Map:
		return carriesTree(x.Key(), seen) || carriesTree(x.Elem(), seen)
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if carriesTree(x.Field(i).Type(), seen) {
				return true
			}
		}
	}
	return false
}

// A boundary may also lead to a local callback through a closure or an
// interface receiver even if its parameter types never mention Destiny.
func (g *graph) relevantBoundaries(live map[*function]bool) {
	signatures := map[string]bool{}
	returned := map[string][]string{}
	methods := map[string]bool{}
	for f := range live {
		if f.signature != "" {
			signatures[f.signature] = true
			if f.method != "" {
				methods[f.method+" "+f.signature] = true
			}
		}
	}
	for _, f := range g.funcs {
		for _, c := range f.calls {
			if child := g.funcs[c.to]; c.deferredCall && live[child] {
				returned[child.signature] = append(returned[child.signature], fmt.Sprintf("%s (%s:%d)", child.name, child.site.File, child.site.Line))
			}
		}
	}
	for _, names := range returned {
		slices.Sort(names)
	}

	for _, f := range g.funcs {
		for i := range f.calls {
			c := &f.calls[i]
			if c.open == "" {
				continue
			}
			relevant := signatures[c.signature]
			if c.method != "" {
				relevant = methods[c.method+" "+c.signature]
			}
			if !relevant && !c.treeCarrier {
				c.open = ""
				continue
			}
			if c.method == "" && len(returned[c.signature]) > 0 {
				names := returned[c.signature]
				c.open += fmt.Sprintf("; %d possible returned callbacks: %s", len(names), strings.Join(names, ", "))
			}
		}
	}
}
