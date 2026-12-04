package destiny

import (
	"slices"
	"sort"
	"strings"
)

// Sequel is a leaf and what came of it: the next leaf that Sequels looked for.
type Sequel struct {
	Leaf *Leaf
	// Next is the leaf that followed, or nil when none did.
	Next *Leaf
	// To says which of the routes that Sequels was given Next is along. When
	// Sequels was given none, it is the tag of Next. It is "" when Next is nil.
	To string
}

// Ticks returns how many ticks passed between the leaf and the one that
// followed, or -1 when none did.
func (s Sequel) Ticks() int {
	if s.Leaf == nil || s.Next == nil {
		return -1
	}
	return s.Next.Tick - s.Leaf.Tick
}

// Sequels asks what came of each leaf along the route from (see Leaf.HasRoute):
// for each of them, in the order they grew, the first leaf that grew after it
// along one of the routes to.
//
//	// A guard spots a thief. Is the thief caught, or does it get away?
//	tree.Sequels("Spotted", "thief", "Caught", "LostSight")
//
// same is a key of the metadata: the leaf that follows has the same value under
// it, so that the answer is about the same thief. Values are compared as Where
// compares them. A leaf along from that has no such key is left out. With same
// "" any leaf follows.
//
// Without routes to, the next leaf of any kind follows, and To is its tag: use
// it to find out what there is to ask for.
//
// A sequel does not cross the start of a take (Tree.Start): what happened in
// the next game did not come of this one. A tree that a filter returned has no
// takes, so ask the tree that recorded or loaded.
//
// Each leaf is answered by itself: two leaves along from that the same leaf
// follows both have it as their Next.
func (t *Tree) Sequels(from, same string, to ...string) []Sequel {
	if t == nil {
		return nil
	}
	c := t.core
	c.mu.Lock()
	leaves := slices.Clone(c.leaves)
	starts := make([]int, len(c.tape.starts))
	for i, s := range c.tape.starts {
		starts[i] = s.tick
	}
	c.mu.Unlock()

	isFrom := routeMatcher(from)
	isTo := make([]func(*Leaf) bool, len(to))
	for i, route := range to {
		isTo[i] = routeMatcher(route)
	}
	type answer struct {
		leaf *Leaf
		to   string
	}
	// From the last leaf to the first, remembering the latest answer for each
	// value: it is the first one after every leaf that is still to come.
	latest := make(map[string]answer)
	take := -1
	var out []Sequel
	for i := len(leaves) - 1; i >= 0; i-- {
		l := leaves[i]
		if k := sort.SearchInts(starts, l.Tick+1); k != take {
			take = k
			clear(latest)
		}
		value := ""
		if same != "" {
			v, ok := l.Metadata[same]
			if !ok {
				continue
			}
			value = canonical(v)
		}
		if isFrom(l) {
			a := latest[value]
			out = append(out, Sequel{Leaf: l, Next: a.leaf, To: a.to})
		}
		if len(to) == 0 {
			latest[value] = answer{l, l.Tag}
			continue
		}
		for j, matches := range isTo {
			if matches(l) {
				latest[value] = answer{l, to[j]}
				break
			}
		}
	}
	slices.Reverse(out)
	return out
}

// SequelCounts returns how often each answer of Sequels came: its keys are the
// routes to (or tags, when none were given), and "" counts the leaves that
// nothing followed.
//
//	tree.SequelCounts("Spotted", "thief", "Caught", "LostSight")
//	// map[Caught:411 LostSight:3 :1]: whoever is spotted is caught
func (t *Tree) SequelCounts(from, same string, to ...string) map[string]int {
	counts := make(map[string]int)
	for _, s := range t.Sequels(from, same, to...) {
		counts[s.To]++
	}
	return counts
}

// Never returns those of the given routes along which no leaf grew, in the order
// they were given (see Leaf.HasRoute: a tag is a route). Give it every tag that
// the game can grow, after bots have played: what it returns is what their
// games never tried.
//
//	if never := tree.Never(sim.Tags...); len(never) > 0 {
//	    t.Errorf("the bots' games never had: %v", never)
//	}
func (t *Tree) Never(routes ...string) []string {
	var never []string
	for _, route := range routes {
		if !t.HasRoute(route) {
			never = append(never, route)
		}
	}
	return never
}

// Ends compares the routes of the tree with the ends that they should have. It
// returns the ends that no route has, and the routes that have none of the
// ends. Both are empty when the tree took these ways and no others:
//
//	missing, extra := tree.Only("Door.toggle").Ends("Door.toggle.Opened", "Door.toggle.Closed")
//
// An end is the last part of a route, cut at the start of a name:
// "Door.toggle.Opened" is an end of "World.Step->Thief.use->Door.toggle.Opened".
// What stands before it does not matter, so a function that is added or renamed
// above breaks nothing: that is what Ends is for. Routes compares whole routes.
func (t *Tree) Ends(ends ...string) (missing, extra []string) {
	found := make([]bool, len(ends))
	for _, route := range t.Routes() {
		any := false
		for i, end := range ends {
			if endsRoute(route, end) {
				found[i], any = true, true
			}
		}
		if !any {
			extra = append(extra, route)
		}
	}
	for i, end := range ends {
		if !found[i] {
			missing = append(missing, end)
		}
	}
	return missing, extra
}

// endsRoute reports whether route ends with end at the start of a name.
func endsRoute(route, end string) bool {
	if end == "" || !strings.HasSuffix(route, end) {
		return false
	}
	before := route[:len(route)-len(end)]
	return before == "" || strings.HasPrefix(end, ".") || strings.HasPrefix(end, "->") ||
		strings.HasSuffix(before, ".") || strings.HasSuffix(before, "->")
}
