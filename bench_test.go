package destiny_test

import (
	"io"
	"testing"

	"github.com/rm4n0s/destiny"
)

// frame grows one leaf ten calls below its caller, the depth of a small game's frame.
func frame(tree *destiny.Tree, depth, hp int) {
	if depth > 0 {
		frame(tree, depth-1, hp)
		return
	}
	tree.Grow("LowHealth", "hp", hp)
}

func plain(tree *destiny.Tree, depth int) {
	if depth > 0 {
		plain(tree, depth-1)
		return
	}
	tree.Grow("Grounded")
}

// drain empties the tree now and then, as a game that records does, so that a long benchmark does not fill the memory.
func drain(b *testing.B, tree *destiny.Tree, i int) {
	if i%8192 == 8191 {
		b.StopTimer()
		if err := tree.Dump(io.Discard); err != nil {
			b.Fatal(err)
		}
		b.StartTimer()
	}
}

func BenchmarkGrow(b *testing.B) {
	tree := destiny.NewTree()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		plain(tree, 10)
		drain(b, tree, i)
	}
}

func BenchmarkGrowWithMetadata(b *testing.B) {
	tree := destiny.NewTree()
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		frame(tree, 10, 1000+i)
		drain(b, tree, i)
	}
}

func BenchmarkGrowOnANilTree(b *testing.B) {
	var tree *destiny.Tree
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		frame(tree, 10, 1000+i)
	}
}

func BenchmarkBranch(b *testing.B) {
	tree := destiny.NewTree()
	b.ReportAllocs()
	for b.Loop() {
		tree.Branch("Node")
	}
}

func BenchmarkInline(b *testing.B) {
	tree := destiny.NewTree()
	b.ReportAllocs()
	for b.Loop() {
		tree.Inline()
	}
}

// BenchmarkInput is a tick of a game for two players that records its inputs: an input that changes in every tick, and one that is
// held.
func BenchmarkInput(b *testing.B) {
	type pad struct {
		X, Y        float64
		Sneak, Use  bool
		Throw, Menu bool
	}
	for name, moves := range map[string]float64{"held": 0, "changing": 1} {
		b.Run(name, func(b *testing.B) {
			tree := destiny.NewTree()
			in := []pad{{X: 0.25, Y: -0.5, Sneak: true}, {X: 1}}
			b.ReportAllocs()
			for i := 0; b.Loop(); i++ {
				in[0].X += moves * 0.001
				tree.Input(in)
				tree.Tick()
				drain(b, tree, i)
			}
		})
	}
}

func BenchmarkFork(b *testing.B) {
	tree := destiny.NewTree()
	b.ReportAllocs()
	for b.Loop() {
		tree.Fork()
	}
}

// A second of a game at 60 frames with 100 leaves a frame on 20 paths: what a test asks of it.
func session() *destiny.Tree {
	tree := destiny.NewTree()
	for range 60 {
		for i := range 100 {
			plain(tree.Branch("system"), i%20)
		}
		tree.Tick()
	}
	return tree
}

func BenchmarkHasRoute(b *testing.B) {
	tree := session()
	tree.HasRoute("plain") // the names of the paths are looked up once
	b.ReportAllocs()
	for b.Loop() {
		if tree.HasRoute("system->plain->plain->NoSuchThing") {
			b.Fatal("found")
		}
	}
}

func BenchmarkDump(b *testing.B) {
	b.ReportAllocs()
	for b.Loop() {
		b.StopTimer()
		tree := session()
		b.StartTimer()
		if err := tree.Dump(io.Discard); err != nil {
			b.Fatal(err)
		}
	}
}

func TestAKnownPlaceAllocatesLittle(t *testing.T) {
	if raceEnabled {
		t.Skip("the race detector changes what a call allocates")
	}
	tree := destiny.NewTree()
	branch := func() { tree.Branch("Node") }
	fork := func() { tree.Fork() }
	inline := func() { tree.Inline() }
	branch()
	fork()
	inline()
	plain(tree, 10)

	if n := testing.AllocsPerRun(1000, branch); n != 0 {
		t.Errorf("Branch at a place the tree knows allocates %v times, want 0", n)
	}
	if n := testing.AllocsPerRun(1000, fork); n != 0 {
		t.Errorf("Fork at a place the tree knows allocates %v times, want 0", n)
	}
	if n := testing.AllocsPerRun(1000, inline); n != 0 {
		t.Errorf("Inline at a place the tree knows allocates %v times, want 0", n)
	}
	// One leaf, and now and then a longer slice of leaves.
	if n := testing.AllocsPerRun(1000, func() { plain(tree, 10) }); n > 1 {
		t.Errorf("Grow without metadata on a path the tree knows allocates %v times, want 1", n)
	}
	var off *destiny.Tree
	if n := testing.AllocsPerRun(1000, func() { plain(off, 10) }); n != 0 {
		t.Errorf("Grow without metadata on a nil tree allocates %v times, want 0", n)
	}
}
