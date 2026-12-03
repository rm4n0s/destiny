package destiny

import (
	"fmt"
	"strings"
)

// frameFromFunction splits a function name of the runtime, such as
// "github.com/myapp/ai.(*Enemy).decide", into its parts.
func frameFromFunction(fn string) StackFrame {
	fn = stripTypeArgs(fn)

	// The package is the last path segment, up to its first dot.
	short := fn
	if i := strings.LastIndex(fn, "/"); i >= 0 {
		short = fn[i+1:]
	}
	i := strings.Index(short, ".")
	if i < 0 {
		return StackFrame{FuncName: short}
	}
	sf := StackFrame{PackageName: short[:i]}
	rest := short[i+1:] // "(*Enemy).decide", "Enemy.decide" or "decide"

	if strings.HasPrefix(rest, "(") {
		// A pointer receiver: "(*Enemy).decide".
		if end := strings.Index(rest, ")"); end >= 0 {
			sf.StructName = strings.TrimLeft(rest[1:end], "*")
			sf.FuncName = strings.TrimPrefix(rest[end+1:], ".")
			return sf
		}
	}
	// A plain function, a closure ("Tick.func1") or a value receiver
	// ("Enemy.decide"). The name alone does not tell the last two apart, and
	// the route reads the same either way.
	sf.FuncName = rest
	return sf
}

// stripTypeArgs removes the type arguments of generic functions and types,
// such as the "[...]" of "pkg.Map[...]" and "pkg.(*List[go.shape.int]).Push".
func stripTypeArgs(fn string) string {
	if !strings.Contains(fn, "[") {
		return fn
	}
	var sb strings.Builder
	depth := 0
	for _, r := range fn {
		switch {
		case r == '[':
			depth++
		case r == ']' && depth > 0:
			depth--
		case depth == 0:
			sb.WriteRune(r)
		}
	}
	return sb.String()
}

func (f StackFrame) qualifiedName() string {
	if f.StructName != "" {
		return f.StructName + "." + f.FuncName
	}
	return f.FuncName
}

// joinSteps writes steps, ordered from the root of the tree to the leaf, as the
// text of a route without its tag.
func joinSteps(steps []StackFrame) string {
	names := make([]string, len(steps))
	for i, f := range steps {
		names[i] = f.qualifiedName()
	}
	return strings.Join(names, "->")
}

// joinTag adds the tag of a leaf to the text of its path.
func joinTag(route, tag string) string {
	switch {
	case route == "":
		return tag
	case tag == "":
		return route
	}
	return route + "." + tag
}

// matchRoute reports whether route contains part at the boundaries of names:
// part has to start at the start of route or after a "." or "->", and end at
// the end of route or before a "." or "->".
func matchRoute(route, part string) bool {
	if part == "" {
		return false
	}
	startsOpen := strings.HasPrefix(part, ".") || strings.HasPrefix(part, "->")
	endsOpen := strings.HasSuffix(part, ".") || strings.HasSuffix(part, "->")

	for from := 0; from <= len(route)-len(part); {
		i := strings.Index(route[from:], part)
		if i < 0 {
			return false
		}
		start := from + i
		end := start + len(part)

		before := startsOpen || start == 0 || route[start-1] == '.' ||
			strings.HasSuffix(route[:start], "->")
		after := endsOpen || end == len(route) || route[end] == '.' ||
			strings.HasPrefix(route[end:], "->")
		if before && after {
			return true
		}
		from = start + 1
	}
	return false
}

// argsToMap turns key-value pairs into a map. It returns nil without pairs, so
// that a leaf without metadata does not allocate a map.
func argsToMap(args []any) map[string]any {
	if len(args) == 0 {
		return nil
	}
	result := make(map[string]any, (len(args)+1)/2)
	for i := 0; i < len(args); i++ {
		switch v := args[i].(type) {
		case string:
			// A key followed by its value, or a dangling key without one.
			if i+1 < len(args) {
				result[v] = args[i+1]
				i++
			} else {
				result[v] = nil
			}
		default:
			result[fmt.Sprintf("arg%d", i)] = v
		}
	}
	return result
}
