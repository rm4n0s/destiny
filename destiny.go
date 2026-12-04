// Package destiny records what a program did as a tree of execution paths, so
// that tests can check not only that something happened but along which path.
//
// It is github.com/rm4n0s/errors for things that are not errors. A game has few
// errors, but it has many outcomes: an enemy fled, a chest dropped a rare item,
// a quest advanced. Each call to Tree.Grow adds a leaf that remembers the path
// that led to it. One run grows many leaves, and their paths together form a
// tree:
//
//	Game.Tick
//	├── EnemyAI.decide
//	│   └── EnemyAI.flee
//	│       └── [LowHealth] hp=12
//	└── Loot.roll
//	    └── [RareDrop] item=sword
//
// A route is one path of that tree, written from the root to the leaf:
//
//	Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth
//
// Tree.HasRoute reports whether the tree grew a given path.
//
// A path is made of the functions on the call stack. Four methods change what
// the call stack alone would give:
//
//   - Tree.Here starts the routes at the calling function, whatever an engine
//     or a test has on the stack above it.
//   - Tree.Branch gives a part of the tree a name where the call stack says
//     nothing useful: a scene graph or a behaviour tree walked by one function
//     that calls itself.
//   - Tree.Fork carries a path to another goroutine or to a later moment: an
//     event queue, a timer.
//   - Tree.Inline leaves the calling function out of the routes: a function
//     that only organizes code and decides nothing.
//
// A tree also holds a tape: what a game started from (Tree.Start) and what it
// was given in every tick (Tree.Input). Tree.Dump writes it with the leaves. A
// game with deterministic rules plays a recording again from its tape, up to
// any tick (Take.ReadStart, Take.ReadInput), and Take.Diverged checks that the
// replay took the paths of the recording.
package destiny

import (
	"slices"
	"sync"
)

// StackFrame is one step of a route: a function on the call stack, or a name
// given by Tree.Branch, which has only a FuncName.
type StackFrame struct {
	FuncName    string
	StructName  string `json:",omitempty"`
	PackageName string `json:",omitempty"`
}

// Tree collects the leaves that a program grows while it runs.
//
// The root of the tree is the function that called NewTree: routes start with
// the functions that it calls. When that function is no longer running, routes
// start below the deepest function that is on both the stack of NewTree and the
// stack of Grow. With nothing in common, a route is the whole stack of the
// goroutine.
//
// A nil *Tree is valid and does nothing, so a game can leave its tree nil when
// it does not record.
//
// A tree keeps every leaf until Dump writes them out, so a tree that records a
// long session has to be dumped from time to time.
//
// A Tree is safe for concurrent use. The handles that Here, Branch, Fork and
// Inline return grow leaves on the same tree, and the methods that read the tree (HasRoute,
// Routes, Leaves, String...) read all of it whichever handle they are called
// on.
type Tree struct {
	core *core
	at   *path // where the leaves grown through this handle continue from
}

// core is the state that all the handles of one tree share.
type core struct {
	mu     sync.Mutex
	leaves []*Leaf
	spare  []*Leaf // the slice that the last Dump emptied, to grow into again
	tick   int
	tape   tape // the start values and the inputs, for playing a session again

	paths  map[uint64]*path // every path that was taken, by its hash
	lastID uint32

	dumpMu sync.Mutex // one Dump at a time
}

// Leaf is one outcome grown on a Tree: a tag, optional metadata, the tick it
// grew in and the path that led to it.
type Leaf struct {
	Tag      string
	Metadata map[string]any
	// Tick is how many times Tree.Tick had been called when the leaf grew.
	Tick int

	path *path
}

// NewTree returns an empty tree whose root is the calling function.
func NewTree() *Tree {
	var buf [stackBuf]uintptr
	return newTree(callers(&buf, 1))
}

// newTree makes a tree whose root is the function with the given call stack.
func newTree(pcs []uintptr) *Tree {
	c := &core{paths: make(map[uint64]*path)}
	return &Tree{core: c, at: c.intern(kindRoot, nil, "", pcs)}
}

// Grow adds a leaf with the given tag at the end of the current path.
//
// The metadata is a list of key-value pairs, as in log/slog: Grow("LowHealth",
// "hp", 12). A value without a string key before it is stored as "arg<index>".
// Pass values, not pointers to things that change: the leaf keeps what it is
// given, and what a pointer points to may be different when the leaf is read.
//
// Whatever is different for each entity or each frame (an ID, a position)
// belongs in the metadata. The tag is part of the route, and the tree keeps
// every different path it has seen.
func (t *Tree) Grow(tag string, metadata ...any) {
	if t == nil {
		return
	}
	var buf [stackBuf]uintptr
	pcs := callers(&buf, 1)
	l := &Leaf{Tag: tag, Metadata: argsToMap(metadata)}

	c := t.core
	c.mu.Lock()
	l.path = c.intern(kindLeaf, t.at, "", pcs)
	l.Tick = c.tick
	c.leaves = append(c.leaves, l)
	c.mu.Unlock()
}

// Branch returns a handle for a named part of the tree. In the routes of what
// grows through the handle, the function that called Branch appears under the
// given name:
//
//	func (n *Node) update(t *destiny.Tree) {
//	    t = t.Branch(n.Name)
//	    for _, child := range n.Children {
//	        child.update(t)
//	    }
//	}
//
// Without Branch every route of this scene graph would read
// Node.update->Node.update->Node.update. With it they read
// World->Level1->Door3.
//
// Calling Branch again in the same function, on the handle it returned, adds a
// name below the first one.
//
// A name is part of the route, so it has to come from a small, fixed set (the
// names of nodes, states or scripts) and must not contain "." or "->". What
// changes for each entity or frame belongs in the metadata of a leaf.
func (t *Tree) Branch(name string) *Tree {
	if t == nil {
		return nil
	}
	var buf [stackBuf]uintptr
	pcs := callers(&buf, 1)

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.intern(kindBranch, t.at, name, pcs).handle
}

// Fork returns a handle that continues the current path somewhere else: in
// another goroutine, or at a later moment in the same one.
//
// A goroutine's call stack does not contain the function that started it. Call
// Fork in the goroutine that hands the work off and use the handle in the new
// one:
//
//	go ai.think(tree.Fork()) // the arguments of a go statement run in the parent
//
// An event that is queued and handled later has the same problem: when the
// handler runs, the function that sent the event has returned. Store a fork in
// the event and grow through it in the handler:
//
//	queue.push(event{kind: doorOpened, fate: tree.Fork()})
//
// The routes of the leaves grown through the handle start with the path of the
// Fork call and continue with the functions of the stack of Grow that were not
// already running when Fork was called.
func (t *Tree) Fork() *Tree {
	if t == nil {
		return nil
	}
	var buf [stackBuf]uintptr
	pcs := callers(&buf, 1)

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.intern(kindFork, t.at, "", pcs).handle
}

// Here returns a handle whose routes continue with the calling function alone,
// and leave out everything else that is on the call stack above it.
//
// A game engine calls the frame function of a game through many functions of
// its own, and a test calls it through others. Call Here at the top of the
// frame function and grow through the handle: the routes then start with that
// function wherever it was called from.
//
//	func (w *World) Step(in Input) {
//	    fate := w.fate.Here()
//	    w.player.act(fate, in) // World.Step->Player.act...
//	}
//
// On a handle of Fork or Branch, Here keeps the path of the handle and adds the
// calling function to it.
func (t *Tree) Here() *Tree {
	if t == nil {
		return nil
	}
	var buf [stackBuf]uintptr
	pcs := callers(&buf, 1)

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.intern(kindHere, t.at, "", pcs).handle
}

// Inline returns a handle in whose routes the calling function does not appear:
// it counts as part of the function that called it.
//
// Every function between the frame function and a Grow line is in the route.
// That is wanted for a function that decides something. A function that only
// organizes code (the body of a frame function that was moved into its own
// function, a loop over entities, a closure) calls Inline first and goes on
// with the handle, so that the routes are what they were without it:
//
//	func (w *World) play(fate *destiny.Tree, in Input) {
//	    fate = fate.Inline()
//	    w.player.act(fate, in) // World.Step->Player.act, not World.Step->World.play->Player.act
//	}
//
// Only what grows through the handle leaves the function out. A leaf grown in
// the function itself, through the handle, has the path of the caller.
//
// Inline is Branch without a name. It does nothing about a function that was
// renamed: give that one a name that stays, with Branch.
func (t *Tree) Inline() *Tree {
	if t == nil {
		return nil
	}
	var buf [stackBuf]uintptr
	pcs := callers(&buf, 1)

	c := t.core
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.intern(kindInline, t.at, "", pcs).handle
}

// Tick ends the current tick and starts the next one. It returns the number of
// the tick that starts. Call it at the end of each frame: every leaf then knows
// in which frame it grew (Leaf.Tick), counted from 0.
func (t *Tree) Tick() int {
	if t == nil {
		return 0
	}
	t.core.mu.Lock()
	defer t.core.mu.Unlock()
	t.core.tick++
	return t.core.tick
}

// During returns a tree with the leaves that grew in the ticks from first to
// last, both included. It is a copy: leaves grown later on either tree do not
// appear on the other.
func (t *Tree) During(first, last int) *Tree {
	return t.filter(func(l *Leaf) bool { return l.Tick >= first && l.Tick <= last })
}

// Only returns a tree with the leaves whose route has the given route (see
// Leaf.HasRoute). Use it to look at one part of a tree: the routes below one
// function, or the leaves with one tag. It is a copy, as with During.
func (t *Tree) Only(route string) *Tree {
	matches := make(map[leafKey]bool)
	return t.filter(func(l *Leaf) bool {
		k := l.key()
		ok, known := matches[k]
		if !known {
			ok = l.HasRoute(route)
			matches[k] = ok
		}
		return ok
	})
}

// filter returns a tree with the leaves that keep accepts.
func (t *Tree) filter(keep func(*Leaf) bool) *Tree {
	if t == nil {
		return nil
	}
	c := &core{paths: make(map[uint64]*path)}
	for _, l := range t.Leaves() {
		if keep(l) {
			c.leaves = append(c.leaves, l)
		}
	}
	t.core.mu.Lock()
	c.tick = t.core.tick
	t.core.mu.Unlock()
	return &Tree{core: c, at: t.at}
}

// Leaves returns the leaves that the tree holds, in the order they grew. A path
// that was taken twice has two leaves.
func (t *Tree) Leaves() []*Leaf {
	if t == nil {
		return nil
	}
	t.core.mu.Lock()
	defer t.core.mu.Unlock()
	return slices.Clone(t.core.leaves)
}

// Len returns the number of leaves that the tree holds.
func (t *Tree) Len() int {
	if t == nil {
		return 0
	}
	t.core.mu.Lock()
	defer t.core.mu.Unlock()
	return len(t.core.leaves)
}

// Routes returns the different routes of the tree, in the order they first
// grew. A path that was taken many times appears once, so the result describes
// the shape of the tree: comparing it with a list of expected routes checks
// both what happened and that nothing else did.
func (t *Tree) Routes() []string {
	var routes []string
	seenLeaf := make(map[leafKey]struct{})
	seenRoute := make(map[string]struct{})
	for _, l := range t.Leaves() {
		k := l.key()
		if _, ok := seenLeaf[k]; ok {
			continue
		}
		seenLeaf[k] = struct{}{}
		// Two call sites in one function give two paths with the same route.
		r := l.Route()
		if _, ok := seenRoute[r]; ok {
			continue
		}
		seenRoute[r] = struct{}{}
		routes = append(routes, r)
	}
	return routes
}

// HasRoute reports whether the tree grew a leaf along the given route. See
// Leaf.HasRoute for what a route may leave out.
func (t *Tree) HasRoute(route string) bool {
	seen := make(map[leafKey]struct{})
	for _, l := range t.Leaves() {
		k := l.key()
		if _, ok := seen[k]; ok {
			continue
		}
		seen[k] = struct{}{}
		if l.HasRoute(route) {
			return true
		}
	}
	return false
}

// Find returns the leaves whose route has the given route, in the order they
// grew. Use it to count how often a path was taken, to read the metadata of its
// leaves, or to compare the ticks of two outcomes.
func (t *Tree) Find(route string) []*Leaf {
	return t.Only(route).Leaves()
}

// leafKey is what makes two leaves the same line of the tree.
type leafKey struct {
	path *path
	tag  string
}

func (l *Leaf) key() leafKey { return leafKey{l.path, l.Tag} }

// Route returns the path of the leaf from the root of its tree, followed by its
// tag: "Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth".
func (l *Leaf) Route() string {
	if l.path == nil {
		return l.Tag
	}
	l.path.resolve()
	return joinTag(l.path.route, l.Tag)
}

// HasRoute reports whether the route of the leaf contains the given route. The
// given route may leave out the start or the end of the path, but not part of a
// name: "EnemyAI.flee.LowHealth", "decide->EnemyAI.flee" and "LowHealth" all
// match "Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth", while "flee.Low"
// and "Tick->Enemy" do not. An empty route matches nothing.
func (l *Leaf) HasRoute(route string) bool {
	return matchRoute(l.Route(), route)
}

// StackFrames returns the steps on the path of the leaf, from the root of the
// tree to the function that grew the leaf.
func (l *Leaf) StackFrames() []StackFrame {
	if l.path == nil {
		return nil
	}
	l.path.resolve()
	return slices.Clone(l.path.steps)
}
