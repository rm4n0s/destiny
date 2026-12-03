package destiny_test

import (
	"sync"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A world where physics queues events and something else handles them later.

type event struct {
	kind string
	fate *destiny.Tree
}

type World struct {
	fate  *destiny.Tree
	queue []event
}

func (w *World) step() {
	w.physics()
	w.dispatch()
}

func (w *World) physics() { w.overlap() }

func (w *World) overlap() {
	w.fate.Grow("Entered")
	w.queue = append(w.queue, event{kind: "enter", fate: w.fate.Fork()})
}

func (w *World) dispatch() {
	for _, e := range w.queue {
		w.onEnter(e)
	}
	w.queue = nil
}

func (w *World) onEnter(e event) { e.fate.Grow("DoorOpened") }

func TestFork_CarriesThePathThroughAQueue(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}

	w.step()

	// The door opened because of the overlap: its route starts where the event was sent and goes on where it was handled.
	wantRoutes(t, tree,
		"World.step->World.physics->World.overlap.Entered",
		"World.step->World.physics->World.overlap->World.dispatch->World.onEnter.DoorOpened",
	)
}

func TestFork_AnEventHandledInALaterFrameHasTheSameRoute(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}

	w.physics() // frame 1: the event is queued
	tree.Tick()
	w.step() // frame 2: it is handled, and another one is queued and handled

	opened := tree.Find("World.onEnter.DoorOpened")
	if len(opened) != 2 || opened[0].Tick != 1 || opened[1].Tick != 1 {
		t.Fatalf("the doors: %d leaves\n%s", len(opened), tree)
	}
	if got, want := opened[0].Route(), "World.physics->World.overlap->World.step->World.dispatch->World.onEnter.DoorOpened"; got != want {
		t.Errorf("the event of frame 1:\n  got  %s\n  want %s", got, want)
	}
	if got, want := opened[1].Route(), "World.step->World.physics->World.overlap->World.dispatch->World.onEnter.DoorOpened"; got != want {
		t.Errorf("the event of frame 2:\n  got  %s\n  want %s", got, want)
	}
}

func (w *World) think(t *destiny.Tree, done chan<- struct{}) {
	t.Grow("PathFound")
	close(done)
}

func (w *World) plan() {
	done := make(chan struct{})
	go w.think(w.fate.Fork(), done) // Fork runs here, in the parent
	<-done
}

func TestFork_CarriesThePathToAGoroutine(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}

	w.plan()

	wantRoutes(t, tree, "World.plan->World.think.PathFound")
}

func (w *World) planWithoutFork() {
	done := make(chan struct{})
	go w.think(w.fate, done)
	<-done
}

func TestFork_WithoutItAGoroutineStartsItsOwnRoute(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}

	w.planWithoutFork()

	wantRoutes(t, tree, "World.think.PathFound")
}

func (w *World) planMany(n int) {
	var wg sync.WaitGroup
	for range n {
		fork := w.fate.Fork()
		wg.Go(func() { w.search(fork) })
	}
	wg.Wait()
}

func (w *World) search(t *destiny.Tree) { t.Grow("Searched") }

func TestFork_AWaitGroupDoesNotAppearInTheRoute(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}

	w.planMany(4)

	wantRoutes(t, tree, "World.planMany->World.planMany.func1->World.search.Searched")
	if got := len(tree.Find("World.search.Searched")); got != 4 {
		t.Errorf("%d searches, want 4", got)
	}
}

func TestFork_UsedWhereItWasMadeAddsNothing(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}
	here := func() {
		fork := w.fate.Fork()
		fork.Grow("Here")
		w.search(fork)
	}

	here()

	wantRoutes(t, tree,
		"TestFork_UsedWhereItWasMadeAddsNothing.func1.Here",
		"TestFork_UsedWhereItWasMadeAddsNothing.func1->World.search.Searched",
	)
}

func (w *World) relay(t *destiny.Tree, done chan<- struct{}) {
	go w.think(t.Fork(), done) // a fork of a fork
}

func TestFork_OfAForkKeepsBothParents(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{fate: tree}
	done := make(chan struct{})
	start := func() { go w.relay(tree.Fork(), done) }

	start()
	<-done

	wantRoutes(t, tree, "TestFork_OfAForkKeepsBothParents.func1->World.relay->World.think.PathFound")
}

func TestFork_OfABranchKeepsTheName(t *testing.T) {
	tree := destiny.NewTree()
	w := &World{}
	done := make(chan struct{})
	spawn := func() {
		go w.think(tree.Branch("Orc").Fork(), done)
	}

	spawn()
	<-done

	wantRoutes(t, tree, "Orc->World.think.PathFound")
}
