package routes

import (
	"fmt"
	"strings"
)

type inventory struct {
	rows     map[Route]bool
	possible map[outcome]map[string]bool
	gaps     map[Gap]bool
	reached  map[location]bool
}

func (g *graph) inventory(limit int) *inventory {
	in := &inventory{
		rows:     map[Route]bool{},
		possible: map[outcome]map[string]bool{},
		gaps:     map[Gap]bool{},
		reached:  map[location]bool{},
	}
	// Mark backwards from Grow before walking forwards. This keeps unrelated
	// work (rendering, assertion helpers, etc.) out of the route search.
	parents := map[*function][]*function{}
	var live []*function
	for _, f := range g.funcs {
		for _, c := range f.calls {
			if c.tag != "" || c.problem != "" {
				live = append(live, f)
			}
			if callee := g.funcs[c.to]; callee != nil {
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
	for f := range canGrow {
		if f.root {
			w := walk{g: g, in: in, root: f, live: canGrow, active: map[*function]bool{}, remaining: limit}
			w.visit(f, "", "")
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
		if c.tag == "" && c.problem == "" && !w.live[next] {
			continue
		}
		if c.deferredCall {
			w.in.gaps[Gap{c.site, "returned callback with event paths"}] = true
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
