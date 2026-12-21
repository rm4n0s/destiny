package routes

import (
	"fmt"
	"strings"
)

type inventory struct {
	rows         map[Route]bool
	possible     map[outcome]map[string]bool
	gaps         map[Gap]bool
	reached      map[location]bool
	mainObserved map[outcome]bool
	domains      map[location][]string
}

func (g *graph) inventory(limit int) *inventory {
	in := &inventory{
		rows:     map[Route]bool{},
		possible: map[outcome]map[string]bool{},
		gaps:     map[Gap]bool{},
		reached:  map[location]bool{},
		domains:  map[location][]string{},
	}
	// Mark backwards from Grow before walking forwards. This keeps unrelated
	// work (rendering, assertion helpers, etc.) out of the route search.
	parents := map[*function][]*function{}
	var live []*function
	for _, f := range g.funcs {
		for _, c := range f.calls {
			if len(c.tags) > 0 {
				in.domains[c.site] = c.tags
			}
			if c.tag != "" || c.problem != "" || len(c.tags) > 0 {
				live = append(live, f)
			}
			if callee := g.funcs[c.to]; callee != nil && !c.deferredCall {
				parents[callee] = append(parents[callee], f)
			}
		}
	}
	canGrow := map[*function]bool{}
	for len(live) > 0 {
		f := live[0]
		live = live[1:]
		if !canGrow[f] {
			canGrow[f] = true
			live = append(live, parents[f]...)
		}
	}
	g.relevantBoundaries(canGrow)
	for f := range canGrow {
		if f.root {
			w := walk{g: g, in: in, root: f, live: canGrow, active: map[*function]bool{}, remaining: limit}
			w.visit(f, "", "")
		}
	}
	// Inspect open calls from main even when no direct path reaches Grow.
	openSignatures := map[string]bool{}
	for _, fn := range g.funcs {
		if fn.root && !fn.test {
			g.mainBoundaries(in, fn, limit, openSignatures)
		}
	}
	for _, fn := range g.funcs {
		for _, c := range fn.calls {
			target := g.funcs[c.to]
			if c.deferredCall && canGrow[target] && !openSignatures[target.signature] {
				in.gaps[Gap{c.site, "returned callback with event paths has no resolved invocation"}] = true
			}
		}
	}
	// Runtime stack positions identify a source line, so two Grow calls on
	// one line cannot be attributed independently by the evidence protocol.
	sites := map[location]int{}
	for _, fn := range g.funcs {
		for _, c := range fn.calls {
			if c.tag != "" || c.problem == "dynamic Grow tag" || len(c.tags) > 0 {
				sites[c.site]++
			}
		}
	}
	for site, n := range sites {
		if n > 1 {
			in.gaps[Gap{site, "multiple Grow sites on one line; evidence cannot distinguish them"}] = true
		}
	}
	for _, fn := range g.funcs {
		if fn.test {
			continue
		}
		for _, c := range fn.calls {
			if c.tag != "" && !in.reached[c.site] {
				in.gaps[Gap{c.site, "no test reaches " + fn.name + "." + c.tag}] = true
			}
			if c.problem == "dynamic Grow tag" {
				in.gaps[Gap{c.site, c.problem}] = true
			}
		}
	}
	return in
}

// mainBoundaries follows direct calls even if none reaches a known event.
// An interface or function value can carry a tree in a receiver or closure.
func (g *graph) mainBoundaries(in *inventory, root *function, limit int, openSignatures map[string]bool) {
	const examples = 8
	seen := map[*function]bool{}
	boundaries := map[Gap]bool{}
	queue := []*function{root}
	for len(queue) > 0 {
		f := queue[0]
		queue = queue[1:]
		if seen[f] {
			continue
		}
		if len(seen) >= limit {
			in.gaps[Gap{root.site, "main boundary search limit reached"}] = true
			break
		}
		seen[f] = true
		for _, c := range f.calls {
			if c.open != "" {
				openSignatures[c.signature] = true
				gap := Gap{c.site, c.open}
				if !boundaries[gap] && len(boundaries) < examples {
					in.gaps[gap] = true
				}
				boundaries[gap] = true
			}
			if next := g.funcs[c.to]; next != nil && !c.deferredCall {
				queue = append(queue, next)
			}
		}
	}
	if len(boundaries) > examples {
		in.gaps[Gap{root.site, fmt.Sprintf("main has %d unresolved indirect or interface calls (%d nearest examples shown)", len(boundaries), examples)}] = true
	}
}

func step(path, name string) string {
	if path == "" {
		return name
	}
	return path + "->" + name
}

type walk struct {
	g            *graph
	in           *inventory
	root         *function
	live, active map[*function]bool
	remaining    int
}

func (w *walk) visit(fn *function, chain, path string) {
	if w.remaining == 0 {
		w.in.gaps[Gap{w.root.site, "search limit reached at " + w.root.name}] = true
		return
	}
	if w.active[fn] {
		w.in.gaps[Gap{fn.site, "recursive path through " + fn.name}] = true
		return
	}
	w.remaining--
	w.active[fn] = true
	defer delete(w.active, fn)
	chain = step(chain, fn.name)
	for _, c := range fn.calls {
		next := w.g.funcs[c.to]
		if len(c.tags) > 0 {
			continue
		} // finite domains are checked separately at the source site
		if c.tag == "" && c.problem == "" && !w.live[next] {
			continue
		}
		if c.deferredCall {
			continue
		}
		if c.problem != "" {
			w.in.gaps[Gap{c.site, c.problem}] = true
			continue
		}
		recorded := c.apply(fn, path)
		if next != nil {
			w.visit(next, chain, recorded)
			continue
		}
		if w.root.test {
			w.in.reached[c.site] = true
		}
		if strings.Contains(recorded, "*") {
			w.in.gaps[Gap{c.site, "dynamic Branch name"}] = true
			continue
		}
		if recorded == "" {
			recorded = fn.name
		}
		row := Route{location: c.site, Origin: "test", Route: recorded + "." + c.tag}
		if !w.root.test {
			row.Origin = "main"
			row.Entry = chain
		} else {
			key := outcome{row.location, row.Route}
			if w.in.possible[key] == nil {
				w.in.possible[key] = map[string]bool{}
			}
			w.in.possible[key][fmt.Sprintf("%s (%s:%d)", w.root.name, w.root.site.File, w.root.site.Line)] = true
		}
		w.in.rows[row] = true
	}
}

func (h handle) apply(fn *function, before string) string {
	path := before
	if !fn.root && !fn.scaffold || !fn.test {
		path = step(before, fn.name)
	}
	switch h.reset {
	case "here":
		before, path = fn.name, fn.name
	case "new":
		before, path = "", ""
	}
	if h.branch != "" {
		return step(before, h.branch)
	}
	return path
}
