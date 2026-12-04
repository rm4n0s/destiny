package destiny_test

import (
	"bytes"
	"slices"
	"strings"
	"testing"

	"github.com/rm4n0s/destiny"
)

// A museum whose frame function was tidied up: its body moved into play.

type Museum struct {
	fate     *destiny.Tree
	burglars []*Burglar
	events   []string
}

type Burglar struct{ near bool }

// step is the frame function before its body was moved.
func (m *Museum) step() {
	fate := m.fate.Here()
	defer m.fate.Tick()
	for _, b := range m.burglars {
		b.act(fate)
	}
}

// stepTidy calls a function that only organizes code.
func (m *Museum) stepTidy() {
	fate := m.fate.Here()
	defer m.fate.Tick()
	m.play(fate)
}

func (m *Museum) play(fate *destiny.Tree) {
	fate = fate.Inline()
	for _, b := range m.burglars {
		b.act(fate)
	}
}

// stepUntidy calls the same function without Inline.
func (m *Museum) stepUntidy() {
	fate := m.fate.Here()
	defer m.fate.Tick()
	m.playNamed(fate)
}

func (m *Museum) playNamed(fate *destiny.Tree) {
	for _, b := range m.burglars {
		b.act(fate)
	}
}

func (b *Burglar) act(fate *destiny.Tree) {
	if b.near {
		b.steal(fate)
		return
	}
	fate.Grow("TooFar")
}

func (b *Burglar) steal(fate *destiny.Tree) { fate.Grow("Stolen") }

func museum() *Museum {
	return &Museum{fate: destiny.NewTree(), burglars: []*Burglar{{near: true}, {}}}
}

func TestInline_AFunctionThatOnlyOrganizesIsNotInTheRoutes(t *testing.T) {
	before, after := museum(), museum()

	before.step()
	after.stepTidy()

	wantRoutes(t, after.fate, "Museum.stepTidy->Burglar.act->Burglar.steal.Stolen", "Museum.stepTidy->Burglar.act.TooFar")
	// The same shape as before the body was moved, but for the name of the frame function.
	if got, want := strings.ReplaceAll(after.fate.String(), "stepTidy", "step"), before.fate.String(); got != want {
		t.Errorf("the tidy tree:\n%s\nthe tree before:\n%s", got, want)
	}
}

func TestInline_WithoutItTheFunctionIsInEveryRoute(t *testing.T) {
	m := museum()

	m.stepUntidy()

	wantRoutes(t, m.fate,
		"Museum.stepUntidy->Museum.playNamed->Burglar.act->Burglar.steal.Stolen",
		"Museum.stepUntidy->Museum.playNamed->Burglar.act.TooFar")
}

// Only what grows through the handle of Inline leaves the function out.

func half(fate *destiny.Tree) {
	inlined := fate.Inline()
	(&Burglar{near: true}).act(inlined)
	(&Burglar{}).act(fate) // through the handle that it was given
}

func TestInline_OnlyThroughItsHandle(t *testing.T) {
	tree := destiny.NewTree()

	half(tree)

	wantRoutes(t, tree, "Burglar.act->Burglar.steal.Stolen", "half->Burglar.act.TooFar")
}

// A helper that does some bookkeeping and grows the leaf of its caller.

func (m *Museum) tell(fate *destiny.Tree, tag string, kv ...any) {
	fate = fate.Inline()
	m.events = append(m.events, tag)
	fate.Grow(tag, kv...)
}

func (m *Museum) lift(fate *destiny.Tree) { m.tell(fate, "Lifted", "exhibit", 3) }

func (m *Museum) stepWithEvents() {
	fate := m.fate.Here()
	m.lift(fate)
}

func TestInline_ALeafGrownInTheFunctionBelongsToTheCaller(t *testing.T) {
	m := museum()

	m.stepWithEvents()

	wantRoutes(t, m.fate, "Museum.stepWithEvents->Museum.lift.Lifted")
	if got := m.fate.Leaves()[0].Metadata["exhibit"]; got != 3 || !slices.Equal(m.events, []string{"Lifted"}) {
		t.Errorf("exhibit %v, events %v", got, m.events)
	}
}

// Functions between the handle and the function that calls Inline stay.

func outer(fate *destiny.Tree) { middle(fate) }

func middle(fate *destiny.Tree) { helper(fate) }

func helper(fate *destiny.Tree) {
	fate = fate.Inline()
	(&Burglar{}).act(fate)
}

func TestInline_TheFunctionsInBetweenStay(t *testing.T) {
	tree := destiny.NewTree()

	outer(tree)

	wantRoutes(t, tree, "outer->middle->Burglar.act.TooFar")
}

// Two functions that both only organize.

func first(fate *destiny.Tree) {
	fate = fate.Inline()
	second(fate)
}

func second(fate *destiny.Tree) {
	fate = fate.Inline()
	(&Burglar{}).act(fate)
}

func TestInline_NestedLeavesBothOut(t *testing.T) {
	tree := destiny.NewTree()

	first(tree)

	wantRoutes(t, tree, "Burglar.act.TooFar")
}

// A function that calls itself, and is not what the routes are about.

func each(fate *destiny.Tree, burglars []*Burglar) {
	fate = fate.Inline()
	if len(burglars) == 0 {
		return
	}
	burglars[0].act(fate)
	each(fate, burglars[1:])
}

func TestInline_AFunctionThatCallsItselfIsNotInTheRoutes(t *testing.T) {
	tree := destiny.NewTree()

	each(tree, []*Burglar{{}, {near: true}, {}})

	wantRoutes(t, tree, "Burglar.act.TooFar", "Burglar.act->Burglar.steal.Stolen")
	if got := tree.Len(); got != 3 {
		t.Errorf("%d leaves, want 3", got)
	}
}

func (m *Museum) stepWithClosure(inline bool) {
	fate := m.fate.Here()
	forEach := func(do func(*Burglar)) {
		for _, b := range m.burglars {
			do(b)
		}
	}
	forEach(func(b *Burglar) {
		fate := fate
		if inline {
			fate = fate.Inline()
		}
		b.act(fate)
	})
}

func TestInline_InAClosure(t *testing.T) {
	plain, inlined := museum(), museum()

	plain.stepWithClosure(false)
	inlined.stepWithClosure(true)

	// forEach was not given the handle, so only Inline in the closure that has it can leave something out: the closure.
	wantRoutes(t, plain.fate,
		"Museum.stepWithClosure->Museum.stepWithClosure.func1->Museum.stepWithClosure.func2->Burglar.act->Burglar.steal.Stolen",
		"Museum.stepWithClosure->Museum.stepWithClosure.func1->Museum.stepWithClosure.func2->Burglar.act.TooFar")
	wantRoutes(t, inlined.fate,
		"Museum.stepWithClosure->Museum.stepWithClosure.func1->Burglar.act->Burglar.steal.Stolen",
		"Museum.stepWithClosure->Museum.stepWithClosure.func1->Burglar.act.TooFar")
}

func named(fate *destiny.Tree, inline bool) {
	if inline {
		fate = fate.Inline()
	}
	(&Burglar{}).act(fate.Branch("Night"))
}

func TestInline_WithBranchInTheSameFunctionChangesNothing(t *testing.T) {
	with, without := destiny.NewTree(), destiny.NewTree()

	named(with, true)
	named(without, false)

	wantRoutes(t, with, "Night->Burglar.act.TooFar")
	wantRoutes(t, without, "Night->Burglar.act.TooFar")
}

func lonely(fate *destiny.Tree) { fate.Inline().Grow("Alone") }

func TestInline_ALeafAlwaysHasAStep(t *testing.T) {
	tree := destiny.NewTree()

	lonely(tree) // no Here above it, and nothing between the tree and the leaf

	wantRoutes(t, tree, "lonely.Alone")
}

func worker(fate *destiny.Tree, done chan<- struct{}) {
	fate = fate.Inline()
	(&Burglar{near: true}).act(fate)
	close(done)
}

func (m *Museum) plan() {
	fate := m.fate.Here()
	done := make(chan struct{})
	go worker(fate.Fork(), done)
	<-done
}

func TestInline_OnAForkInAGoroutine(t *testing.T) {
	m := museum()

	m.plan()

	wantRoutes(t, m.fate, "Museum.plan->Burglar.act->Burglar.steal.Stolen")
}

func TestInline_IsNotInADump(t *testing.T) {
	m := museum()
	m.stepTidy()
	var file bytes.Buffer
	if err := m.fate.Dump(&file); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file.Bytes(), []byte("play")) {
		t.Errorf("the dump names the function that was left out: %s", file.String())
	}

	loaded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}

	wantRoutes(t, loaded, "Museum.stepTidy->Burglar.act->Burglar.steal.Stolen", "Museum.stepTidy->Burglar.act.TooFar")
	for _, f := range loaded.Leaves()[0].StackFrames() {
		if f.FuncName == "play" {
			t.Errorf("a step of the leaf is the function that was left out: %+v", f)
		}
	}
}

func TestInline_ReturnsTheSameHandleAtTheSamePlace(t *testing.T) {
	tree := destiny.NewTree()
	var handles []*destiny.Tree
	for range 3 {
		handles = append(handles, tree.Inline())
	}
	if handles[0] != handles[1] || handles[1] != handles[2] {
		t.Error("Inline at the same place made another handle")
	}
	if other := tree.Inline(); other == handles[0] {
		t.Error("Inline at another place returned the same handle")
	}
}
