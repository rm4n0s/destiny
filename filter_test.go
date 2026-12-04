package destiny_test

import (
	"bytes"
	"fmt"
	"maps"
	"math"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A small zoo: what happens in each tick is written down in a script.

type zoo struct{ fate *destiny.Tree }

type place struct{ Col, Row int }

func (z *zoo) step(events ...func(fate *destiny.Tree)) {
	fate := z.fate.Here()
	for _, e := range events {
		e(fate)
	}
	z.fate.Tick()
}

func unlatch(by string, col int) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { fate.Grow("Unlatched", "by", by, "col", col) }
}

func latch(seat, col int) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { fate.Grow("Latched", "seat", seat, "col", col) }
}

func escape(animal int, species string) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { fate.Grow("Escaped", "animal", animal, "species", species) }
}

func startle(animal int, by string) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { fate.Grow("Startled", "animal", animal, "by", by) }
}

func smash(at place) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { fate.Grow("Broken", "at", at) }
}

func idle(fate *destiny.Tree) { fate.Grow("Idle") }

// played is a tree of six ticks, and the same tree after Dump and Load.
func played(t *testing.T) (live, loaded *destiny.Tree) {
	t.Helper()
	live = destiny.NewTree()
	z := &zoo{fate: live}
	z.step(unlatch("monkey", 15), escape(1, "tiger"))     // tick 0
	z.step(latch(1, 15), idle)                            // 1
	z.step(idle)                                          // 2
	z.step(startle(7, "tiger"), smash(place{9, 3}), idle) // 3
	z.step(startle(7, "ostrich"), startle(13, "tiger"))   // 4
	z.step(escape(8, "tiger"), smash(place{9, 4}))        // 5

	var file bytes.Buffer
	copied := live.Filter(nil)
	if err := copied.Dump(&file); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	return live, loaded
}

// story is the tick and the tag of each leaf, in the order they grew.
func story(tree *destiny.Tree) string {
	var out []string
	for _, l := range tree.Leaves() {
		out = append(out, fmt.Sprintf("%d:%s", l.Tick, l.Tag))
	}
	return fmt.Sprint(out)
}

func TestFilters_CutATreeTheSameBeforeAndAfterLoad(t *testing.T) {
	live, loaded := played(t)
	for name, c := range map[string]struct {
		cut  func(*destiny.Tree) *destiny.Tree
		want string
	}{
		"Where, a number":                 {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("animal", 7) }, "[3:Startled 4:Startled]"},
		"Where, another kind of number":   {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("animal", int64(7)) }, "[3:Startled 4:Startled]"},
		"Where, a float":                  {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("animal", 7.0) }, "[3:Startled 4:Startled]"},
		"Where, a string is not a number": {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("animal", "7") }, "[]"},
		"Where, a string":                 {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("by", "monkey") }, "[0:Unlatched]"},
		"Where, one of several":           {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("by", "monkey", "ostrich") }, "[0:Unlatched 4:Startled]"},
		"Where, the key alone":            {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("col") }, "[0:Unlatched 1:Latched]"},
		"Where, a key that nobody has":    {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("nothing") }, "[]"},
		"Where, a struct":                 {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("at", place{9, 4}) }, "[5:Broken]"},
		"Where, the map of a struct":      {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("at", map[string]any{"Row": 3, "Col": 9}) }, "[3:Broken]"},
		"Where twice":                     {func(tr *destiny.Tree) *destiny.Tree { return tr.Where("by", "tiger").Where("animal", 13) }, "[4:Startled]"},

		"Tagged":         {func(tr *destiny.Tree) *destiny.Tree { return tr.Tagged("Latched", "Unlatched", "Escaped") }, "[0:Unlatched 0:Escaped 1:Latched 5:Escaped]"},
		"Tagged, no tag": {func(tr *destiny.Tree) *destiny.Tree { return tr.Tagged() }, "[]"},

		"Only":                    {func(tr *destiny.Tree) *destiny.Tree { return tr.Only("zoo.step->startle") }, "[3:Startled 4:Startled 4:Startled]"},
		"Without":                 {func(tr *destiny.Tree) *destiny.Tree { return tr.Without("Idle").Without("startle").Without("smash") }, "[0:Unlatched 0:Escaped 1:Latched 5:Escaped]"},
		"Without, an empty route": {func(tr *destiny.Tree) *destiny.Tree { return tr.Without("").During(1, 2) }, "[1:Latched 1:Idle 2:Idle]"},

		"Around, the same tick":           {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Latched", 0, 0) }, "[1:Latched 1:Idle]"},
		"Around, before":                  {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Latched", 1, 0) }, "[0:Unlatched 0:Escaped 1:Latched 1:Idle]"},
		"Around, after":                   {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Latched", 0, 1) }, "[1:Latched 1:Idle 2:Idle]"},
		"Around, a route that grew twice": {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Escaped", 0, 1).Without("Idle") }, "[0:Unlatched 0:Escaped 1:Latched 5:Escaped 5:Broken]"},
		"Around, spans that meet": {func(tr *destiny.Tree) *destiny.Tree {
			return tr.Around("Broken", 1, 0).Tagged("Startled", "Broken", "Idle")
		}, "[2:Idle 3:Startled 3:Broken 3:Idle 4:Startled 4:Startled 5:Broken]"},
		"Around, numbers below zero":      {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Latched", -5, -5) }, "[1:Latched 1:Idle]"},
		"Around, a route that never grew": {func(tr *destiny.Tree) *destiny.Tree { return tr.Around("Nothing", 9, 9) }, "[]"},

		"First":                      {func(tr *destiny.Tree) *destiny.Tree { return tr.First(3) }, "[0:Unlatched 0:Escaped 1:Latched]"},
		"First, more than there are": {func(tr *destiny.Tree) *destiny.Tree { return tr.Tagged("Latched").First(9) }, "[1:Latched]"},
		"First, none":                {func(tr *destiny.Tree) *destiny.Tree { return tr.First(-1) }, "[]"},
		"Last":                       {func(tr *destiny.Tree) *destiny.Tree { return tr.Last(2) }, "[5:Escaped 5:Broken]"},
		"Last, more than there are":  {func(tr *destiny.Tree) *destiny.Tree { return tr.Tagged("Latched").Last(9) }, "[1:Latched]"},
		"Last, none":                 {func(tr *destiny.Tree) *destiny.Tree { return tr.Last(0) }, "[]"},

		"Filter": {func(tr *destiny.Tree) *destiny.Tree {
			return tr.Filter(func(l *destiny.Leaf) bool { return l.Tick%2 == 1 && l.Tag != "Idle" })
		}, "[1:Latched 3:Startled 3:Broken 5:Escaped 5:Broken]"},
		"Filter, nil": {func(tr *destiny.Tree) *destiny.Tree { return tr.Filter(nil).First(1) }, "[0:Unlatched]"},

		"all of them": {func(tr *destiny.Tree) *destiny.Tree {
			return tr.Around("Broken", 1, 0).Only("startle").Where("by", "tiger").Without("Idle").During(4, 9).Last(1)
		}, "[4:Startled]"},
	} {
		for kind, tree := range map[string]*destiny.Tree{"recorded": live, "loaded": loaded} {
			if got := story(c.cut(tree)); got != c.want {
				t.Errorf("%s, on the %s tree:\n  got  %s\n  want %s", name, kind, got, c.want)
			}
		}
	}
}

func TestCountsBy_CountsTheValuesOfAKey(t *testing.T) {
	live, loaded := played(t)
	for kind, tree := range map[string]*destiny.Tree{"recorded": live, "loaded": loaded} {
		for name, c := range map[string]struct {
			got  map[string]int
			want map[string]int
		}{
			"a string":         {tree.CountsBy("by"), map[string]int{"monkey": 1, "tiger": 2, "ostrich": 1}},
			"of a part":        {tree.Only("Startled").CountsBy("by"), map[string]int{"tiger": 2, "ostrich": 1}},
			"a number":         {tree.CountsBy("animal"), map[string]int{"1": 1, "7": 2, "8": 1, "13": 1}},
			"a struct":         {tree.CountsBy("at"), map[string]int{`{"Col":9,"Row":3}`: 1, `{"Col":9,"Row":4}`: 1}},
			"a key nobody has": {tree.CountsBy("nothing"), map[string]int{}},
		} {
			if !maps.Equal(c.got, c.want) {
				t.Errorf("%s, on the %s tree: %v, want %v", name, kind, c.got, c.want)
			}
		}
	}
}

// What JSON cannot hold is compared as the text that Dump writes for it.
func TestWhere_ComparesWhatJSONCannotHoldAsItsText(t *testing.T) {
	tree := destiny.NewTree()
	tree.Grow("Odd", "speed", math.NaN(), "far", math.Inf(1), "ch", make(chan int), "small", float32(0.1), "kind", fmt.Stringer(nil), "big", 1e21, "ok", true)
	var file bytes.Buffer
	if err := tree.Filter(nil).Dump(&file); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	for kind, tr := range map[string]*destiny.Tree{"recorded": tree, "loaded": loaded} {
		for key, value := range map[string]any{"speed": math.NaN(), "far": math.Inf(1), "small": float32(0.1), "kind": nil, "big": 1e21, "ok": true} {
			if tr.Where(key, value).Len() != 1 {
				t.Errorf("on the %s tree, Where(%q, %v) found nothing", kind, key, value)
			}
		}
		if tr.Where("speed", "NaN").Len() != 1 || tr.Where("ok", false).Len() != 0 || tr.Where("kind", "").Len() != 0 || tr.Where("ch").Len() != 1 {
			t.Errorf("on the %s tree, a value was taken for another", kind)
		}
		if got := tr.CountsBy("small"); !maps.Equal(got, map[string]int{"0.1": 1}) {
			t.Errorf("on the %s tree, CountsBy of a float32 is %v", kind, got)
		}
	}
}

func TestFilters_ReturnACopyWithoutATape(t *testing.T) {
	tree := destiny.NewTree()
	tree.Start("level 1")
	tree.Input("left")
	tree.Grow("One", "n", 1)
	tree.Tick()

	parts := map[string]*destiny.Tree{
		"Filter": tree.Filter(nil), "Where": tree.Where("n"), "Tagged": tree.Tagged("One"), "Without": tree.Without("Two"),
		"Around": tree.Around("One", 0, 0), "First": tree.First(1), "Last": tree.Last(1),
	}
	tree.Grow("Two", "n", 2)
	for name, part := range parts {
		if part.Len() != 1 || len(part.Takes()) != 0 {
			t.Errorf("%s: %d leaves and %d takes, want 1 and 0", name, part.Len(), len(part.Takes()))
		}
		part.Grow("Three")
	}
	if got := tree.TagCounts(); !maps.Equal(got, map[string]int{"One": 1, "Two": 1}) {
		t.Errorf("a leaf grown on a part is on the tree: %v", got)
	}
	// A leaf that grows on a part grows in the tick that the tree was in.
	if l := parts["Last"].Leaves(); len(l) != 2 || l[1].Tick != 1 {
		t.Errorf("the part did not go on from tick 1: %v", story(parts["Last"]))
	}
}

func TestFilters_OfANilTree(t *testing.T) {
	var tree *destiny.Tree
	keep := func(*destiny.Leaf) bool { return true }
	for name, part := range map[string]*destiny.Tree{
		"Filter": tree.Filter(keep), "Where": tree.Where("n", 1), "Tagged": tree.Tagged("One"), "Without": tree.Without("Two"),
		"Around": tree.Around("One", 1, 1), "First": tree.First(1), "Last": tree.Last(1),
	} {
		if part != nil {
			t.Errorf("%s of a nil tree is not nil", name)
		}
	}
	if got := tree.CountsBy("n"); got == nil || len(got) != 0 {
		t.Errorf("CountsBy of a nil tree is %v", got)
	}
}

// A filter may be asked while the game grows the tree.
func TestFilters_WhileTheTreeGrows(t *testing.T) {
	tree := destiny.NewTree()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 2000 {
			tree.Grow("Grew", "n", i%7)
			tree.Tick()
		}
	}()
	for range 200 {
		part := tree.Where("n", 3).Last(5)
		if got := part.CountsBy("n"); part.Len() > 5 || got["3"] != part.Len() {
			t.Fatalf("a part with %d leaves: %v", part.Len(), got)
		}
	}
	<-done
	if got := tree.Where("n", 3).Len(); got != 286 {
		t.Errorf("%d leaves with n=3, want 286", got)
	}
}
