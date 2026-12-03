package destiny_test

import (
	"strings"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A scene graph: one function that calls itself for every node.

type Node struct {
	Name     string
	Open     bool
	Children []*Node
}

func (n *Node) update(t *destiny.Tree) {
	t = t.Branch(n.Name)
	if n.Open {
		t.Grow("Opened")
	}
	for _, c := range n.Children {
		c.update(t)
	}
}

func (n *Node) updateWithoutNames(t *destiny.Tree) {
	if n.Open {
		t.Grow("Opened")
	}
	for _, c := range n.Children {
		c.updateWithoutNames(t)
	}
}

func scene() *Node {
	return &Node{Name: "World", Children: []*Node{
		{Name: "Level1", Children: []*Node{
			{Name: "Door3", Open: true},
			{Name: "Door4"},
		}},
		{Name: "Level2", Children: []*Node{
			{Name: "Gate", Open: true},
		}},
	}}
}

func TestBranch_NamesTheNodesOfASceneGraph(t *testing.T) {
	tree := destiny.NewTree()

	scene().update(tree)

	wantRoutes(t, tree, "World->Level1->Door3.Opened", "World->Level2->Gate.Opened")
	want := strings.Join([]string{
		"World",
		"├── Level1",
		"│   └── Door3",
		"│       └── [Opened]",
		"└── Level2",
		"    └── Gate",
		"        └── [Opened]",
	}, "\n")
	if got := tree.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
}

func TestBranch_WithoutItEveryNodeLooksTheSame(t *testing.T) {
	tree := destiny.NewTree()

	scene().updateWithoutNames(tree)

	// Both doors are three calls deep: the call stack cannot tell them apart.
	wantRoutes(t, tree, "Node.updateWithoutNames->Node.updateWithoutNames->Node.updateWithoutNames.Opened")
}

// A behaviour tree: the nodes are data, and the functions that run them are few.

type status int

const (
	failed status = iota
	succeeded
)

type bnode struct {
	name     string
	kind     string // "selector", "sequence" or "leaf"
	children []*bnode
	run      func() status
}

type Brain struct{ root *bnode }

func (b *Brain) think(t *destiny.Tree) status { return tick(t, b.root) }

// tick runs a node. It is the only place that knows the tree: it names each node and grows the result of each leaf.
func tick(t *destiny.Tree, n *bnode) status {
	t = t.Branch(n.name)
	switch n.kind {
	case "selector":
		for _, c := range n.children {
			if tick(t, c) == succeeded {
				return succeeded
			}
		}
		return failed
	case "sequence":
		for _, c := range n.children {
			if tick(t, c) == failed {
				return failed
			}
		}
		return succeeded
	}
	if n.run() == failed {
		t.Grow("Failed")
		return failed
	}
	t.Grow("Succeeded")
	return succeeded
}

func brain(hp int, enemyNear bool) *Brain {
	leaf := func(name string, ok bool) *bnode {
		return &bnode{name: name, kind: "leaf", run: func() status {
			if ok {
				return succeeded
			}
			return failed
		}}
	}
	return &Brain{root: &bnode{name: "Root", kind: "selector", children: []*bnode{
		{name: "Flee", kind: "sequence", children: []*bnode{leaf("IsHurt", hp < 20), leaf("RunAway", true)}},
		{name: "Fight", kind: "sequence", children: []*bnode{leaf("EnemyNear", enemyNear), leaf("Strike", true)}},
		leaf("Patrol", true),
	}}}
}

func TestBranch_NamesTheNodesOfABehaviourTree(t *testing.T) {
	tree := destiny.NewTree()

	brain(50, true).think(tree)

	// A healthy enemy next to its target: fleeing is rejected, fighting runs, patrol is never reached.
	wantRoutes(t, tree,
		"Brain.think->Root->Flee->IsHurt.Failed",
		"Brain.think->Root->Fight->EnemyNear.Succeeded",
		"Brain.think->Root->Fight->Strike.Succeeded",
	)
	want := strings.Join([]string{
		"Brain.think",
		"└── Root",
		"    ├── Flee",
		"    │   └── IsHurt",
		"    │       └── [Failed]",
		"    └── Fight",
		"        ├── EnemyNear",
		"        │   └── [Succeeded]",
		"        └── Strike",
		"            └── [Succeeded]",
	}, "\n")
	if got := tree.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
}

func TestBranch_AnotherRunOfTheSameTreeTakesAnotherPath(t *testing.T) {
	tree := destiny.NewTree()

	brain(5, false).think(tree)

	// A hurt enemy flees, and nothing after Flee is tried.
	wantRoutes(t, tree,
		"Brain.think->Root->Flee->IsHurt.Succeeded",
		"Brain.think->Root->Flee->RunAway.Succeeded",
	)
}

// A state machine in one function: Branch is called again on its own handle.

type Guard struct{ state, alert string }

func (g *Guard) update(t *destiny.Tree) {
	t = t.Branch("Guard").Branch(g.state)
	switch g.state {
	case "Patrolling":
		t.Grow("Walked")
	case "Chasing":
		t.Branch(g.alert).Grow("Ran")
	}
}

func TestBranch_AgainInTheSameFunctionAddsANameBelow(t *testing.T) {
	tree := destiny.NewTree()

	(&Guard{state: "Patrolling"}).update(tree)
	(&Guard{state: "Chasing", alert: "Red"}).update(tree)

	wantRoutes(t, tree, "Guard->Patrolling.Walked", "Guard->Chasing->Red.Ran")
}

func growBelow(t *destiny.Tree) { t.Grow("Deep") }

func TestBranch_FunctionsCalledBelowItFollowTheName(t *testing.T) {
	tree := destiny.NewTree()
	named := func() { growBelow(tree.Branch("onDoorButton")) }

	named()

	// The closure is called onDoorButton instead of TestBranch_...func1.
	wantRoutes(t, tree, "onDoorButton->growBelow.Deep")
}

func TestBranch_ReturnsTheSameHandleForTheSamePlace(t *testing.T) {
	tree := destiny.NewTree()
	var handles []*destiny.Tree
	for range 3 {
		handles = append(handles, tree.Branch("Same")) // one call site, one name
	}
	if handles[0] != handles[1] || handles[1] != handles[2] {
		t.Error("Branch made a new handle for a place it already knows")
	}
	if tree.Branch("Other") == handles[0] {
		t.Error("two names share a handle")
	}
}

// An engine that calls the frame of a game through functions of its own.

type engine struct{ frame func() }

func (e *engine) run()      { e.schedule() }
func (e *engine) schedule() { e.frame() }

type Sim struct{ fate *destiny.Tree }

func (s *Sim) Step() {
	fate := s.fate.Here()
	s.move(fate)
}

func (s *Sim) move(t *destiny.Tree) { t.Grow("Moved") }

func TestHere_StartsTheRoutesAtTheFrameFunction(t *testing.T) {
	tree := destiny.NewTree()
	sim := &Sim{fate: tree}

	sim.Step()                           // called by the test
	(&engine{frame: sim.Step}).run()     // called by an engine
	func() { func() { sim.Step() }() }() // called through anything else

	wantRoutes(t, tree, "Sim.Step->Sim.move.Moved")
	if got := len(tree.Find("Sim.Step->Sim.move.Moved")); got != 3 {
		t.Errorf("%d leaves, want 3", got)
	}
}

func (s *Sim) stepWithoutHere() { s.move(s.fate) }

func TestHere_WithoutItTheEngineIsInTheRoute(t *testing.T) {
	tree := destiny.NewTree()
	sim := &Sim{fate: tree}

	(&engine{frame: sim.stepWithoutHere}).run()

	wantRoutes(t, tree, "engine.run->engine.schedule->Sim.stepWithoutHere->Sim.move.Moved")
}

func (s *Sim) handle(e event) { e.fate.Here().Grow("Handled") }

func TestHere_OnAForkKeepsThePathOfTheFork(t *testing.T) {
	tree := destiny.NewTree()
	sim := &Sim{fate: tree}
	var queued event
	send := func() { queued = event{fate: tree.Fork()} }

	send()
	(&engine{frame: func() { sim.handle(queued) }}).run() // handled through the engine

	wantRoutes(t, tree, "TestHere_OnAForkKeepsThePathOfTheFork.func1->Sim.handle.Handled")
}

func TestOnly_KeepsOnePartOfTheTree(t *testing.T) {
	tree := destiny.NewTree()
	g := NewGame(tree, 12, true)
	g.Tick()
	g.Tick()

	enemy := tree.Only("EnemyAI.decide")
	wantRoutes(t, enemy, "Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth")
	if got := enemy.Len(); got != 2 {
		t.Errorf("Len() = %d, want 2", got)
	}
	want := "Game.Tick\n└── EnemyAI.decide\n    └── EnemyAI.flee\n        └── [LowHealth] x2"
	if got := enemy.String(); got != want {
		t.Errorf("String():\n%s\nwant:\n%s", got, want)
	}
	wantRoutes(t, tree.Only("RareDrop").During(1, 1), "Game.Tick->Loot.roll.RareDrop")
	if got := tree.Only("NoSuchThing").Len(); got != 0 {
		t.Errorf("a route that is not there has %d leaves", got)
	}
}
