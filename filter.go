package destiny

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strconv"
)

// cut returns a tree with the leaves that choose returns. choose gets a copy of
// the slice of leaves and may change it.
func (t *Tree) cut(choose func([]*Leaf) []*Leaf) *Tree {
	if t == nil {
		return nil
	}
	c := &core{paths: make(map[uint64]*path)}
	t.core.mu.Lock()
	leaves := slices.Clone(t.core.leaves)
	c.tick = t.core.tick
	t.core.mu.Unlock()
	c.leaves = choose(leaves)
	return &Tree{core: c, at: t.at}
}

// Filter returns a tree with the leaves that keep accepts. It is what the other
// filters (Only, Without, Tagged, Where, During, Around, First, Last) are made
// of: use it for a question that none of them asks.
//
// What a filter returns is a copy: leaves grown later on either tree do not
// appear on the other. It has no tape: call Takes on the tree that recorded or
// loaded it. Filters combine, each one cutting what the one before it left.
//
//	tree.Filter(func(l *destiny.Leaf) bool { hp, _ := l.Metadata["hp"].(int); return hp < 10 })
//
// Numbers in the metadata of a tree that Load returned are float64. A nil keep
// accepts every leaf.
func (t *Tree) Filter(keep func(*Leaf) bool) *Tree {
	return t.cut(func(leaves []*Leaf) []*Leaf {
		if keep == nil {
			return leaves
		}
		return slices.DeleteFunc(leaves, func(l *Leaf) bool { return !keep(l) })
	})
}

// During returns a tree with the leaves that grew in the ticks from first to
// last, both included.
func (t *Tree) During(first, last int) *Tree {
	return t.Filter(func(l *Leaf) bool { return l.Tick >= first && l.Tick <= last })
}

// Around returns a tree with the leaves that grew near a leaf of the given
// route (see Leaf.HasRoute): at most before ticks before it, in its own tick, or
// at most after ticks after it. It answers what led to something and what came
// of it:
//
//	tree.Around("Barrel.explode", 60, 0) // the second before each explosion, and its tick
//
// Around(route, 0, 0) is everything that grew in the same ticks as the route.
func (t *Tree) Around(route string, before, after int) *Tree {
	if t == nil {
		return nil
	}
	before, after = max(before, 0), max(after, 0)
	var ticks []int
	for _, l := range t.Find(route) {
		ticks = append(ticks, l.Tick)
	}
	slices.Sort(ticks)
	ticks = slices.Compact(ticks)
	return t.Filter(func(l *Leaf) bool {
		// The first tick of the route that is not too early for this leaf.
		i, _ := slices.BinarySearch(ticks, l.Tick-after)
		return i < len(ticks) && ticks[i] <= l.Tick+before
	})
}

// routeMatcher answers Leaf.HasRoute(route), working it out once for each line
// of the tree.
func routeMatcher(route string) func(*Leaf) bool {
	matches := make(map[leafKey]bool)
	return func(l *Leaf) bool {
		k := l.key()
		ok, known := matches[k]
		if !known {
			ok = l.HasRoute(route)
			matches[k] = ok
		}
		return ok
	}
}

// Only returns a tree with the leaves whose route has the given route (see
// Leaf.HasRoute). Use it to look at one part of a tree: the routes below one
// function, or the leaves with one tag.
func (t *Tree) Only(route string) *Tree {
	out := t.Filter(routeMatcher(route))
	routesSelected(out, route)
	return out
}

// Without returns a tree without the leaves whose route has the given route: the
// opposite of Only. Use it to take the noise out of a tree before reading it.
//
//	tree.Without("Physics.step").Without("Idle")
func (t *Tree) Without(route string) *Tree {
	has := routeMatcher(route)
	return t.Filter(func(l *Leaf) bool { return !has(l) })
}

// Tagged returns a tree with the leaves that have one of the given tags,
// whatever their route. With the leaves in the order they grew, a few tags tell
// a story:
//
//	tree.Tagged("Latched", "Unlatched", "Escaped").Leaves()
func (t *Tree) Tagged(tags ...string) *Tree {
	return t.Filter(func(l *Leaf) bool { return slices.Contains(tags, l.Tag) })
}

// Where returns a tree with the leaves whose metadata has the given key and,
// when values are given, one of these values under it.
//
//	tree.Where("orc", 3)               // what happened to orc 3, and what it did
//	tree.Where("by", "tiger", "crowd") // by either of them
//	tree.Where("target")               // every leaf that names a target
//
// Values are compared as the JSON that Dump writes, so that a tree which
// recorded and the tree which Load made of it answer the same: 3, int64(3) and
// 3.0 are equal, a struct equals the map that it loads as, and "3" is not 3.
func (t *Tree) Where(key string, values ...any) *Tree {
	want := make([]string, len(values))
	for i, v := range values {
		want[i] = canonical(v)
	}
	return t.Filter(func(l *Leaf) bool {
		v, ok := l.Metadata[key]
		return ok && (len(want) == 0 || slices.Contains(want, canonical(v)))
	})
}

// First returns a tree with the first n leaves.
func (t *Tree) First(n int) *Tree {
	return t.cut(func(leaves []*Leaf) []*Leaf { return leaves[:min(max(n, 0), len(leaves))] })
}

// Last returns a tree with the last n leaves: how a game that went wrong ended.
func (t *Tree) Last(n int) *Tree {
	return t.cut(func(leaves []*Leaf) []*Leaf { return leaves[len(leaves)-min(max(n, 0), len(leaves)):] })
}

// CountsBy returns how often each value stands under the given key in the
// metadata of the leaves: by whom, of which kind, at which place. Leaves without
// the key are not counted. Cut the tree first to ask about one outcome:
//
//	tree.Only("Elephant.startle.Startled").CountsBy("by") // map[crowd:4 ostrich:79 tiger:86]
//
// A key of the result is the value as text: a string as it is, anything else as
// the JSON that Dump writes, so 3 and 3.0 are both "3".
func (t *Tree) CountsBy(key string) map[string]int {
	counts := make(map[string]int)
	for _, l := range t.Leaves() {
		v, ok := l.Metadata[key]
		if !ok {
			continue
		}
		if text, ok := plain(v).(string); ok {
			counts[text]++
			continue
		}
		counts[canonical(v)]++
	}
	return counts
}

// plain returns a metadata value as Load gives it back after Dump wrote it: a
// string, a float64, a bool, nil, or a map or a slice of those.
func plain(v any) any {
	switch x := v.(type) {
	case nil, string, bool:
		return x
	case int:
		return float64(x)
	case float64:
		if !math.IsNaN(x) && !math.IsInf(x, 0) {
			return x
		}
	}
	text, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v) // as Dump writes what JSON cannot hold
	}
	var back any
	if err := json.Unmarshal(text, &back); err != nil {
		return fmt.Sprint(v)
	}
	return back
}

// canonical returns a text that is the same for two metadata values exactly
// when they are equal as JSON.
func canonical(v any) string {
	switch x := plain(v).(type) {
	case nil:
		return "null"
	case string:
		return strconv.Quote(x)
	case bool:
		return strconv.FormatBool(x)
	case float64:
		return strconv.FormatFloat(x, 'g', -1, 64)
	default:
		text, _ := json.Marshal(x) // a map or a slice that came out of JSON goes back into it
		return string(text)
	}
}
