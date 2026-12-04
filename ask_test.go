package destiny_test

import (
	"bytes"
	"fmt"
	"maps"
	"slices"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A small museum: guards spot thieves, and catch them or lose them.

type museum struct{ fate *destiny.Tree }

func (m *museum) step(events ...func(fate *destiny.Tree)) {
	fate := m.fate.Here()
	for _, e := range events {
		e(fate)
	}
	m.fate.Tick()
}

type guard struct{}

func (guard) look(fate *destiny.Tree, thief int)  { fate.Grow("Spotted", "thief", thief) }
func (guard) grab(fate *destiny.Tree, thief int)  { fate.Grow("Caught", "thief", thief) }
func (guard) chase(fate *destiny.Tree, thief int) { fate.Grow("LostSight", "thief", thief) }

func spot(thief int) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { guard{}.look(fate, thief) }
}

func catch(thief int) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { guard{}.grab(fate, thief) }
}

func lose(thief int) func(*destiny.Tree) {
	return func(fate *destiny.Tree) { guard{}.chase(fate, thief) }
}

func alarm(fate *destiny.Tree) { fate.Grow("Alarm") }

func steal(fate *destiny.Tree) { fate.Grow("Stolen", "thief", 1) }

// heists is a tree of two heists, and the same tree after Dump and Load.
func heists(t *testing.T) (live, loaded *destiny.Tree) {
	t.Helper()
	live = destiny.NewTree()
	m := &museum{fate: live}
	live.Start("first")
	m.step(spot(1), alarm)                                    // tick 0
	m.step(spot(2), steal)                                    // 1
	m.step(catch(2))                                          // 2
	m.step(spot(1))                                           // 3: spotted again before anything came of the first time
	m.step()                                                  // 4
	m.step(lose(1), spot(2))                                  // 5: the second time for thief 2, and nothing comes of it in this heist
	live.Start("second")                                      // the next heist begins in tick 6
	m.step(catch(2), spot(3))                                 // 6: this catch is not what came of tick 5
	m.step(catch(3), catch(3))                                // 7
	m.step(func(fate *destiny.Tree) { fate.Grow("Spotted") }) // 8: no thief

	var file bytes.Buffer
	if err := live.Dump(&file); err != nil {
		t.Fatal(err)
	}
	loaded, err := destiny.Load(bytes.NewReader(file.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	live, err = destiny.Load(bytes.NewReader(file.Bytes())) // Dump emptied the tree
	if err != nil {
		t.Fatal(err)
	}
	return live, loaded
}

// told writes sequels as "tick>tick:To", with "-" for none.
func told(sequels []destiny.Sequel) string {
	var out []string
	for _, s := range sequels {
		if s.Next == nil {
			out = append(out, fmt.Sprintf("%d>-", s.Leaf.Tick))
			continue
		}
		out = append(out, fmt.Sprintf("%d>%d:%s", s.Leaf.Tick, s.Next.Tick, s.To))
	}
	return fmt.Sprint(out)
}

func TestSequels_SayWhatCameOfEachLeaf(t *testing.T) {
	tree, _ := heists(t)
	for _, c := range []struct {
		name, from, same string
		to               []string
		want             string
	}{
		{"for the same thief", "Spotted", "thief", []string{"Caught", "LostSight"},
			"[0>5:LostSight 1>2:Caught 3>5:LostSight 5>- 6>7:Caught]"},
		{"a route for a tag", "guard.look", "thief", []string{"guard.grab.Caught", "guard.chase"},
			"[0>5:guard.chase 1>2:guard.grab.Caught 3>5:guard.chase 5>- 6>7:guard.grab.Caught]"},
		{"for anybody", "Spotted", "", []string{"Caught", "LostSight"},
			"[0>2:Caught 1>2:Caught 3>5:LostSight 5>- 6>7:Caught 8>-]"},
		{"only one answer asked for", "Spotted", "thief", []string{"Caught"}, "[0>- 1>2:Caught 3>- 5>- 6>7:Caught]"},
		{"whatever comes next", "Spotted", "thief", nil, "[0>1:Stolen 1>2:Caught 3>5:LostSight 5>- 6>7:Caught]"},
		{"whatever comes next for anybody", "Alarm", "", nil, "[0>1:Spotted]"},
		{"the first of the answers that fits names it", "Spotted", "thief", []string{"guard", "Caught"},
			"[0>3:guard 1>2:guard 3>5:guard 5>- 6>7:guard]"},
		{"a leaf is not what came of itself", "Caught", "thief", []string{"Caught"}, "[2>- 6>- 7>7:Caught 7>-]"},
		{"a route that nothing took", "Vanished", "thief", []string{"Caught"}, "[]"},
		{"a key that no leaf has", "Spotted", "seat", []string{"Caught"}, "[]"},
		{"no route", "", "thief", []string{"Caught"}, "[]"},
	} {
		if got := told(tree.Sequels(c.from, c.same, c.to...)); got != c.want {
			t.Errorf("%s: got %s, want %s", c.name, got, c.want)
		}
	}
}

func TestSequels_CountAndMeasure(t *testing.T) {
	live, loaded := heists(t)
	for name, tree := range map[string]*destiny.Tree{"live": live, "loaded": loaded} {
		counts := tree.SequelCounts("Spotted", "thief", "Caught", "LostSight")
		if want := map[string]int{"Caught": 2, "LostSight": 2, "": 1}; !maps.Equal(counts, want) {
			t.Errorf("%s: counts %v, want %v", name, counts, want)
		}
		var ticks []int
		for _, s := range tree.Sequels("Spotted", "thief", "Caught", "LostSight") {
			ticks = append(ticks, s.Ticks())
		}
		if want := []int{5, 1, 2, -1, 1}; !slices.Equal(ticks, want) {
			t.Errorf("%s: ticks %v, want %v", name, ticks, want)
		}
	}
	if got := (destiny.Sequel{}).Ticks(); got != -1 {
		t.Errorf("a sequel of nothing took %d ticks", got)
	}
}

func TestSequels_OfATreeWithoutTakes(t *testing.T) {
	tree, _ := heists(t)
	// A filter keeps no tape, so nothing says where the second heist began: the catch of tick 6 follows the spot of tick 5.
	got := told(tree.Filter(nil).Sequels("Spotted", "thief", "Caught", "LostSight"))
	if want := "[0>5:LostSight 1>2:Caught 3>5:LostSight 5>6:Caught 6>7:Caught]"; got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	// The values of a key are compared as JSON, as Where compares them.
	plain := destiny.NewTree()
	plain.Grow("Spotted", "thief", int64(4))
	plain.Grow("Caught", "thief", 4.0)
	plain.Grow("Spotted", "thief", "4")
	if got := told(plain.Sequels("Spotted", "thief", "Caught")); got != "[0>0:Caught 0>-]" {
		t.Errorf("got %s", got)
	}
}

func TestNever_ListsWhatDidNotHappen(t *testing.T) {
	tree, _ := heists(t)
	for _, c := range []struct {
		routes []string
		want   []string
	}{
		{[]string{"Spotted", "Hidden", "Caught", "CoinThrown"}, []string{"Hidden", "CoinThrown"}},
		{[]string{"guard.look.Spotted", "guard.look.Caught", "museum.step->steal"}, []string{"guard.look.Caught"}},
		{[]string{"Spotted", "Caught"}, nil},
		{[]string{"", "Spot"}, []string{"", "Spot"}}, // no route, and half a name
		{nil, nil},
	} {
		if got := tree.Never(c.routes...); !slices.Equal(got, c.want) {
			t.Errorf("%q: got %q, want %q", c.routes, got, c.want)
		}
	}
	if got := destiny.NewTree().Never("Spotted"); !slices.Equal(got, []string{"Spotted"}) {
		t.Errorf("an empty tree: %q", got)
	}
}

func TestEnds_CompareTheEndsOfRoutes(t *testing.T) {
	tree, _ := heists(t)
	const step = "museum.step->"
	for _, c := range []struct {
		name           string
		part           string
		ends           []string
		missing, extra []string
	}{
		{"these and no others", "guard", []string{"guard.look.Spotted", "guard.grab.Caught", "guard.chase.LostSight"}, nil, nil},
		{"from the root", "guard.grab", []string{step + "catch.func1->guard.grab.Caught"}, nil, nil},
		{"the tag alone", "guard.grab", []string{"Caught"}, nil, nil},
		{"one end for several routes", "Spotted", []string{"Spotted"}, nil, nil},
		{"one is missing and one is extra", "guard", []string{"guard.look.Spotted", "guard.grab.Caught", "guard.hide.Hidden"},
			[]string{"guard.hide.Hidden"}, []string{step + "lose.func1->guard.chase.LostSight"}},
		{"half a name is no end", "guard.grab", []string{"rab.Caught", "aught"}, []string{"rab.Caught", "aught"},
			[]string{step + "catch.func1->guard.grab.Caught"}},
		{"the middle of a route is no end", "guard.grab", []string{"guard.grab"}, []string{"guard.grab"}, []string{step + "catch.func1->guard.grab.Caught"}},
		{"an end that begins with what joins names", "guard.grab", []string{"->guard.grab.Caught"}, nil, nil},
		{"no ends", "guard.grab", nil, nil, []string{step + "catch.func1->guard.grab.Caught"}},
		{"no end", "guard.grab", []string{""}, []string{""}, []string{step + "catch.func1->guard.grab.Caught"}},
		{"nothing grew there", "Vanished", []string{"Caught"}, []string{"Caught"}, nil},
	} {
		missing, extra := tree.Only(c.part).Ends(c.ends...)
		if !slices.Equal(missing, c.missing) || !slices.Equal(extra, c.extra) {
			t.Errorf("%s: missing %q and extra %q, want %q and %q", c.name, missing, extra, c.missing, c.extra)
		}
	}
}

func TestQuestions_OfANilTree(t *testing.T) {
	var tree *destiny.Tree
	if got := tree.Sequels("Spotted", "thief", "Caught"); got != nil {
		t.Errorf("sequels: %v", got)
	}
	if got := tree.SequelCounts("Spotted", "thief", "Caught"); len(got) != 0 {
		t.Errorf("counts: %v", got)
	}
	if got := tree.Never("Spotted", "Caught"); !slices.Equal(got, []string{"Spotted", "Caught"}) {
		t.Errorf("never: %v", got)
	}
	if missing, extra := tree.Ends("Caught"); !slices.Equal(missing, []string{"Caught"}) || extra != nil {
		t.Errorf("ends: %v, %v", missing, extra)
	}
}

func TestSequels_WhileTheTreeGrows(t *testing.T) {
	tree := destiny.NewTree()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 500 {
			tree.Grow("Spotted", "thief", i%3)
			tree.Grow("Caught", "thief", i%3)
			tree.Tick()
		}
	}()
	for range 50 {
		for _, s := range tree.Sequels("Spotted", "thief", "Caught") {
			if s.Next != nil && s.Next.Tick < s.Leaf.Tick {
				t.Fatalf("a sequel of tick %d grew in tick %d", s.Leaf.Tick, s.Next.Tick)
			}
		}
		tree.Never("Spotted", "Hidden")
		tree.Ends("Spotted")
	}
	<-done
}
