package destiny_test

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A small game: an enemy that decides what to do and a chest that drops loot.

type Game struct {
	fate  *destiny.Tree
	enemy *EnemyAI
	loot  *Loot
}

type EnemyAI struct{ hp int }

type Loot struct{ rare bool }

func NewGame(fate *destiny.Tree, hp int, rare bool) *Game {
	return &Game{fate: fate, enemy: &EnemyAI{hp: hp}, loot: &Loot{rare: rare}}
}

func (g *Game) Tick() {
	g.enemy.decide(g)
	g.loot.roll(g)
	g.fate.Tick()
}

func (ai *EnemyAI) decide(g *Game) {
	if ai.hp < 20 {
		ai.flee(g)
		return
	}
	ai.attack(g)
}

func (ai *EnemyAI) flee(g *Game)   { g.fate.Grow("LowHealth", "hp", ai.hp) }
func (ai *EnemyAI) attack(g *Game) { g.fate.Grow("Attacked", "hp", ai.hp) }

func (l *Loot) roll(g *Game) {
	if l.rare {
		g.fate.Grow("RareDrop", "item", "sword")
		return
	}
	g.fate.Grow("CommonDrop", "item", "apple")
}

func wantRoutes(t *testing.T, tree *destiny.Tree, want ...string) {
	t.Helper()
	if got := tree.Routes(); !slices.Equal(got, want) {
		t.Errorf("routes:\n  got  %q\n  want %q\ntree:\n%s", got, want, tree)
	}
}

func TestATreeGrowsManyBranches(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 12, true)

	g.Tick()

	wantRoutes(t, tree,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.RareDrop",
	)
	if !tree.HasRoute("Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth") {
		t.Error("HasRoute did not find the path of the enemy that fled")
	}
	if tree.HasRoute("EnemyAI.attack.Attacked") {
		t.Error("HasRoute found an attack that did not happen")
	}
	if got := tree.Len(); got != 2 {
		t.Errorf("Len() = %d, want 2", got)
	}
}

func TestString_DrawsTheTree(t *testing.T) {
	tree := destiny.NewTree()
	NewGame(tree, 12, true).Tick()

	want := strings.Join([]string{
		"Game.Tick",
		"├── EnemyAI.decide",
		"│   └── EnemyAI.flee",
		"│       └── [LowHealth] hp=12",
		"└── Loot.roll",
		"    └── [RareDrop] item=sword",
	}, "\n")
	if got := tree.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
}

func TestString_CountsRepeatedLeaves(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 50, false)
	for range 3 {
		g.Tick()
	}

	want := strings.Join([]string{
		"Game.Tick",
		"├── EnemyAI.decide",
		"│   └── EnemyAI.attack",
		"│       └── [Attacked] x3",
		"└── Loot.roll",
		"    └── [CommonDrop] x3",
	}, "\n")
	if got := tree.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
	if got := destiny.NewTree().String(); got != "(empty tree)" {
		t.Errorf("String() of an empty tree = %q", got)
	}
}

func TestRoutes_ListEachPathOnce_LeavesKeepEveryOne(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 50, false)
	for range 5 {
		g.Tick()
	}

	wantRoutes(t, tree,
		"Game.Tick->EnemyAI.decide->EnemyAI.attack.Attacked",
		"Game.Tick->Loot.roll.CommonDrop",
	)
	if got := tree.Len(); got != 10 {
		t.Errorf("Len() = %d, want 10", got)
	}
	attacks := tree.Find("EnemyAI.attack.Attacked")
	if len(attacks) != 5 {
		t.Fatalf("Find returned %d leaves, want 5", len(attacks))
	}
	for i, l := range attacks {
		if l.Tick != i {
			t.Errorf("attack %d grew in tick %d, want %d", i, l.Tick, i)
		}
		if l.Metadata["hp"] != 50 {
			t.Errorf("attack %d has metadata %v", i, l.Metadata)
		}
	}
}

func TestLeaf_RouteAndStackFrames(t *testing.T) {
	tree := destiny.NewTree()
	NewGame(tree, 12, true).Tick()

	l := tree.Leaves()[0]
	if got, want := l.Route(), "Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth"; got != want {
		t.Errorf("Route() = %q, want %q", got, want)
	}
	frames := l.StackFrames()
	want := []destiny.StackFrame{
		{FuncName: "Tick", StructName: "Game", PackageName: "destiny_test"},
		{FuncName: "decide", StructName: "EnemyAI", PackageName: "destiny_test"},
		{FuncName: "flee", StructName: "EnemyAI", PackageName: "destiny_test"},
	}
	if !slices.Equal(frames, want) {
		t.Errorf("StackFrames() = %+v, want %+v", frames, want)
	}
}

func TestHasRoute_MatchesWholeNamesOnly(t *testing.T) {
	tree := destiny.NewTree()
	NewGame(tree, 12, true).Tick()
	// The leaf: Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth

	for route, want := range map[string]bool{
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth": true,
		"EnemyAI.decide->EnemyAI.flee.LowHealth":            true,
		"EnemyAI.flee.LowHealth":                            true,
		"flee.LowHealth":                                    true,
		"LowHealth":                                         true,
		".LowHealth":                                        true,
		"Game.Tick":                                         true,
		"decide->EnemyAI.flee":                              true,
		"Tick->EnemyAI":                                     true,
		"Game.Tick->":                                       true,
		"flee.Low":                                          false,
		"Tick->Enemy":                                       false,
		"ame.Tick":                                          false,
		"Health":                                            false,
		"Game.Tick->EnemyAI.flee":                           false, // decide is not left out in the middle
		"EnemyAI.flee.RareDrop":                             false,
		"":                                                  false,
	} {
		if got := tree.HasRoute(route); got != want {
			t.Errorf("HasRoute(%q) = %v, want %v", route, got, want)
		}
	}
}

// newGameWithTree makes the tree in a function that returns before the game runs.
func newGameWithTree() *Game { return NewGame(destiny.NewTree(), 12, true) }

func TestRoot_IsTheDeepestFunctionSharedWithNewTree(t *testing.T) {
	g := newGameWithTree() // the tree is made one call below the test

	g.Tick()

	wantRoutes(t, g.fate,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.RareDrop",
	)
}

func TestRoot_IsTheSameWhoeverAsks(t *testing.T) {
	tree := destiny.NewTree()
	NewGame(tree, 12, true).Tick()

	// wantRoutes is a helper that is not on the stack of any leaf: the routes do not change with who reads them.
	wantRoutes(t, tree,
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
		"Game.Tick->Loot.roll.RareDrop",
	)
	func() {
		wantRoutes(t, tree,
			"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth",
			"Game.Tick->Loot.roll.RareDrop",
		)
	}()
}

func TestGrow_InTheFunctionThatMadeTheTree(t *testing.T) {
	tree := destiny.NewTree()
	tree.Grow("Started")

	wantRoutes(t, tree, "TestGrow_InTheFunctionThatMadeTheTree.Started")
}

func TestGrow_InAClosure(t *testing.T) {
	tree := destiny.NewTree()
	func() { tree.Grow("Clicked") }()

	wantRoutes(t, tree, "TestGrow_InAClosure.func1.Clicked")
}

func TestGrow_TwoCallSitesInOneFunctionAreOneRoute(t *testing.T) {
	tree := destiny.NewTree()
	twice := func() {
		tree.Grow("Step", "n", 1)
		tree.Grow("Step", "n", 2)
	}
	twice()

	wantRoutes(t, tree, "TestGrow_TwoCallSitesInOneFunctionAreOneRoute.func1.Step")
	want := "TestGrow_TwoCallSitesInOneFunctionAreOneRoute.func1\n└── [Step] x2"
	if got := tree.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
}

func TestGrow_Metadata(t *testing.T) {
	tree := destiny.NewTree()
	tree.Grow("NoMetadata")
	tree.Grow("Pairs", "hp", 12, "name", "orc")
	tree.Grow("DanglingKey", "hp")
	tree.Grow("NoKey", 42)

	leaves := tree.Leaves()
	if leaves[0].Metadata != nil {
		t.Errorf("a leaf without metadata has %v", leaves[0].Metadata)
	}
	if m := leaves[1].Metadata; len(m) != 2 || m["hp"] != 12 || m["name"] != "orc" {
		t.Errorf("pairs: %v", m)
	}
	if m := leaves[2].Metadata; len(m) != 1 || m["hp"] != nil {
		t.Errorf("a key without a value: %v", m)
	}
	if m := leaves[3].Metadata; len(m) != 1 || m["arg0"] != 42 {
		t.Errorf("a value without a key: %v", m)
	}
}

func TestNilTree_DoesNothing(t *testing.T) {
	var tree *destiny.Tree

	NewGame(tree, 12, true).Tick() // Grow and Tick on a nil tree
	if tree.Branch("x") != nil || tree.Fork() != nil || tree.Here() != nil || tree.During(0, 9) != nil || tree.Only("x") != nil {
		t.Error("a handle of a nil tree is not nil")
	}
	tree.Branch("x").Grow("Still nothing")
	if tree.Len() != 0 || len(tree.Leaves()) != 0 || len(tree.Routes()) != 0 || len(tree.Counts()) != 0 || len(tree.TagCounts()) != 0 || tree.HasRoute("x") || len(tree.Find("x")) != 0 {
		t.Error("a nil tree has leaves")
	}
	if got := tree.String(); got != "(empty tree)" {
		t.Errorf("String() = %q", got)
	}
	if tj := tree.ToJson(); len(tj.Leaves) != 0 || len(tj.Paths) != 0 {
		t.Errorf("ToJson() = %+v", tj)
	}
	if err := tree.Dump(&strings.Builder{}); err != nil {
		t.Errorf("Dump() = %v", err)
	}
}

func dive(tree *destiny.Tree, depth int) {
	if depth == 0 {
		tree.Grow("Bottom")
		return
	}
	dive(tree, depth-1)
}

func TestGrow_KeepsAStackDeeperThanTheBuffer(t *testing.T) {
	tree := destiny.NewTree()
	dive(tree, 299)

	route := tree.Routes()[0]
	if got := strings.Count(route, "dive"); got != 300 {
		t.Errorf("the route has %d dives, want 300", got)
	}
	if !strings.HasPrefix(route, "dive->dive") || !strings.HasSuffix(route, "dive.Bottom") {
		t.Errorf("the route starts or ends wrong: %.40s ... %s", route, route[len(route)-20:])
	}
}

func pick[T any](tree *destiny.Tree, _ T) { tree.Grow("Picked") }

type Chest[T any] struct{ Item T }

func (c *Chest[T]) open(tree *destiny.Tree) { tree.Grow("Opened") }

func TestRoute_OfGenericFunctionsHasNoTypeArguments(t *testing.T) {
	tree := destiny.NewTree()
	pick(tree, 1)
	pick(tree, "two")
	(&Chest[int]{}).open(tree)
	(&Chest[struct{ a, b string }]{}).open(tree)

	wantRoutes(t, tree, "pick.Picked", "Chest.open.Opened")
}

func TestTree_IsSafeForConcurrentUse(t *testing.T) {
	tree := destiny.NewTree()
	var wg sync.WaitGroup
	for i := range 8 {
		fork := tree.Fork()
		wg.Go(func() {
			for n := range 200 {
				fork.Branch("worker").Grow("Worked", "i", i, "n", n)
				tree.Tick()
				_ = tree.HasRoute("worker.Worked")
				_ = tree.String()
			}
		})
	}
	wg.Wait()

	if got := tree.Len(); got != 1600 {
		t.Errorf("Len() = %d, want 1600", got)
	}
	// The fork was made in the root function, so it adds nothing; the closure that sync.WaitGroup runs is the branch.
	wantRoutes(t, tree, "worker.Worked")
}

func TestCounts_HowOftenEachRouteAndEachTagGrew(t *testing.T) {
	tree := destiny.NewTree()
	hurt, healthy := NewGame(tree, 12, true), NewGame(tree, 50, true)
	for range 3 {
		hurt.Tick()
	}
	for range 2 {
		healthy.Tick()
	}

	want := map[string]int{
		"Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth":  3,
		"Game.Tick->EnemyAI.decide->EnemyAI.attack.Attacked": 2,
		"Game.Tick->Loot.roll.RareDrop":                      5,
	}
	if got := tree.Counts(); !maps.Equal(got, want) {
		t.Errorf("Counts() = %v, want %v", got, want)
	}
	// The keys are the routes of Routes.
	if routes := tree.Routes(); len(routes) != len(want) {
		t.Errorf("%d routes, and %d counts", len(routes), len(want))
	}
	if got, want := tree.TagCounts(), map[string]int{"LowHealth": 3, "Attacked": 2, "RareDrop": 5}; !maps.Equal(got, want) {
		t.Errorf("TagCounts() = %v, want %v", got, want)
	}
	// A part of the tree is counted by cutting it first.
	if got, want := tree.Only("EnemyAI.decide").Counts(), 2; len(got) != want {
		t.Errorf("Only(...).Counts() has %d routes, want %d: %v", len(got), want, got)
	}
	if got := tree.During(0, 0).TagCounts(); !maps.Equal(got, map[string]int{"LowHealth": 1, "RareDrop": 1}) {
		t.Errorf("During(0, 0).TagCounts() = %v", got)
	}
	if got := destiny.NewTree().Counts(); len(got) != 0 {
		t.Errorf("an empty tree counts %v", got)
	}
}

// Two call sites in one function are two paths with one route: they are counted together.
func TestCounts_TwoCallSitesInOneFunctionAreOneRoute(t *testing.T) {
	tree := destiny.NewTree()
	twice := func() {
		tree.Grow("Seen")
		tree.Grow("Seen")
	}
	twice()
	if got := tree.Counts(); len(got) != 1 || got[tree.Routes()[0]] != 2 {
		t.Errorf("Counts() = %v", got)
	}
}

// A room whose frame function calls a function that only organizes code.

type Room struct{ fate *destiny.Tree }

func (r *Room) step() {
	fate := r.fate.Here()
	r.play(fate)
}

func (r *Room) play(fate *destiny.Tree) { r.open(fate) }
func (r *Room) open(fate *destiny.Tree) { fate.Grow("Opened") }

// Every function between the frame function and Grow is in the route, also one that decides nothing. A test that names only the end
// of a route does not mind.
func TestRoute_HasEveryFunctionOnTheWay(t *testing.T) {
	r := &Room{fate: destiny.NewTree()}
	r.step()
	wantRoutes(t, r.fate, "Room.step->Room.play->Room.open.Opened")
	if !r.fate.HasRoute("Room.open.Opened") {
		t.Error("the end of the route does not match")
	}
}
