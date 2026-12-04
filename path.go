package destiny

import (
	"runtime"
	"slices"
	"strings"
	"sync"
)

// stackBuf is how many frames a call stack may have before capturing it needs
// an allocation.
const stackBuf = 64

type pathKind uint8

const (
	kindRoot   pathKind = iota // NewTree: only a stack to measure the others against
	kindLeaf                   // Grow
	kindFork                   // Fork
	kindBranch                 // Branch
	kindHere                   // Here
	kindInline                 // Inline
	kindLoaded                 // FromJson and Load: the steps are given
)

// path is one place of the tree: where a leaf grew, or where a handle was made.
// Paths are stored once and never change, so many leaves share one.
//
// A path is its parent's path followed by the functions of its own stack that
// are not on the stack of its parent.
type path struct {
	id     uint32
	kind   pathKind
	parent *path
	name   string    // of a branch
	pcs    []uintptr // the call stack
	handle *Tree     // the handle of a fork, a branch, a here or an inline, made once
	next   *path     // the next path with the same hash

	once  sync.Once
	names []string     // the functions of pcs, outermost first; not kept for a leaf
	steps []StackFrame // root first
	route string       // steps as text, without a tag
}

// callers returns the call stack, starting skip frames above its caller. It
// uses buf when the stack fits in it.
func callers(buf *[stackBuf]uintptr, skip int) []uintptr {
	// skip: 0=Callers, 1=callers, 2=the caller of callers
	n := runtime.Callers(skip+2, buf[:])
	if n < len(buf) {
		return buf[:n]
	}
	pcs := make([]uintptr, 4*stackBuf)
	for {
		n = runtime.Callers(skip+2, pcs)
		if n < len(pcs) {
			return pcs[:n]
		}
		pcs = make([]uintptr, 2*len(pcs))
	}
}

// intern returns the stored path with these properties, and stores it first
// when it is new. pcs is copied. The caller holds c.mu, or c is not shared yet.
func (c *core) intern(kind pathKind, parent *path, name string, pcs []uintptr) *path {
	// FNV-1a over everything that makes a path what it is.
	const prime = 1099511628211
	h := uint64(14695981039346656037)
	h = (h ^ uint64(kind)) * prime
	if parent != nil {
		h = (h ^ uint64(parent.id)) * prime
	}
	for i := 0; i < len(name); i++ {
		h = (h ^ uint64(name[i])) * prime
	}
	for _, pc := range pcs {
		h = (h ^ uint64(pc)) * prime
	}

	for p := c.paths[h]; p != nil; p = p.next {
		if p.kind == kind && p.parent == parent && p.name == name && slices.Equal(p.pcs, pcs) {
			return p
		}
	}
	c.lastID++
	p := &path{id: c.lastID, kind: kind, parent: parent, name: name, pcs: slices.Clone(pcs), next: c.paths[h]}
	if kind == kindFork || kind == kindBranch || kind == kindHere || kind == kindInline {
		p.handle = &Tree{core: c, at: p}
	}
	c.paths[h] = p
	return p
}

// resolve works out the steps of the path, once.
func (p *path) resolve() {
	p.once.Do(func() {
		if p.kind == kindLoaded {
			p.route = joinSteps(p.steps)
			return
		}
		names, frames := symbolize(p.pcs)
		if p.kind != kindLeaf {
			p.names = names
		}
		if p.parent == nil {
			return // a root has no steps
		}
		p.parent.resolve()
		base := p.parent.steps

		// What this stack adds to the stack of the parent.
		cut := 0
		for cut < len(names) && cut < len(p.parent.names) && names[cut] == p.parent.names[cut] {
			cut++
		}
		added := frames[cut:]

		switch p.kind {
		case kindBranch:
			// The name stands for the function that called Branch.
			if len(added) > 0 {
				added = added[:len(added)-1]
			}
			p.steps = append(slices.Concat(base, added), StackFrame{FuncName: p.name})
		case kindInline:
			// The function that called Inline counts as part of its caller.
			if len(added) > 0 {
				added = added[:len(added)-1]
			}
			p.steps = slices.Concat(base, added)
		case kindHere:
			// Only the function that called Here follows the path of the parent.
			p.steps = slices.Clone(base)
			if len(frames) > 0 {
				p.steps = append(p.steps, frames[len(frames)-1])
			}
		case kindLeaf:
			// A leaf always has a step: with nothing else, the function that grew it.
			if len(added) == 0 && len(base) == 0 && len(frames) > 0 {
				added = frames[len(frames)-1:]
			}
			p.steps = slices.Concat(base, added)
		default:
			p.steps = slices.Concat(base, added)
		}
		p.route = joinSteps(p.steps)
	})
}

// symbolize turns a call stack into function names and frames, outermost
// first. Functions of the Go runtime (goexit, main, gopanic...) and of package
// sync (WaitGroup.Go, Once.Do...) are left out: they only start or guard the
// functions of the program.
func symbolize(pcs []uintptr) ([]string, []StackFrame) {
	if len(pcs) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(pcs))
	frames := make([]StackFrame, 0, len(pcs))
	it := runtime.CallersFrames(pcs)
	for {
		f, more := it.Next()
		if f.Function != "" && !strings.HasPrefix(f.Function, "runtime.") && !strings.HasPrefix(f.Function, "sync.") {
			names = append(names, f.Function)
			frames = append(frames, frameFromFunction(f.Function))
		}
		if !more {
			break
		}
	}
	slices.Reverse(names)
	slices.Reverse(frames)
	return names, frames
}
