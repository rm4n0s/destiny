package destiny_test

import (
	"bytes"
	"encoding/json"
	stdErrors "errors"
	"log/slog"
	"math"
	"slices"
	"sync"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

// A small game with rules that are deterministic: a walker on a line that picks up what it steps on.

type Pad struct {
	Move  float64
	Jump  bool `json:",omitempty"`
	Seats []int
}

type Round struct {
	Level string
	Seed  uint64
	Slip  float64 // how far the walker slides each step: a rule that a later version may change
}

type Walk struct {
	fate  *destiny.Tree
	round Round
	at    float64
	jumps int
	steps int
}

// newWalk begins a round, and says so on the tape.
func newWalk(fate *destiny.Tree, r Round) *Walk {
	fate.Start(r)
	return &Walk{fate: fate, round: r}
}

func (w *Walk) Step(in Pad) {
	fate := w.fate.Here()
	defer w.fate.Tick()
	fate.Input(in)
	w.steps++
	w.move(fate, in)
	if in.Jump {
		w.jump(fate)
	}
}

func (w *Walk) move(fate *destiny.Tree, in Pad) {
	before := math.Floor(w.at)
	w.at += in.Move + w.round.Slip
	if math.Floor(w.at) != before {
		fate.Grow("Crossed", "at", w.at)
	}
}

func (w *Walk) jump(fate *destiny.Tree) {
	w.jumps++
	fate.Grow("Jumped", "jumps", w.jumps)
}

// script is what a player did in a tick of a round.
func script(tick int) Pad {
	in := Pad{Move: 0.3}
	if tick >= 10 && tick < 14 {
		in.Move = -0.1
	}
	in.Jump = tick == 7 || tick == 21
	return in
}

// record plays a round of 30 ticks on a tree, and writes the tree out every so many ticks and at the end.
func record(t *testing.T, tree *destiny.Tree, r Round, file *bytes.Buffer, every int) *Walk {
	t.Helper()
	w := newWalk(tree, r)
	for tick := range 30 {
		w.Step(script(tick))
		if file != nil && ((tick+1)%every == 0 || tick == 29) {
			if err := tree.Dump(file); err != nil {
				t.Fatal(err)
			}
		}
	}
	return w
}

// replayTake plays the ticks of a take again, up to a tick of the recording, with the rules of now.
func replayTake(t *testing.T, k *destiny.Take, until int, change func(*Round)) (*Walk, *destiny.Tree) {
	t.Helper()
	var r Round
	if ok, err := k.ReadStart(&r); !ok || err != nil {
		t.Fatalf("ReadStart: %v, %v", ok, err)
	}
	if change != nil {
		change(&r)
	}
	tree := destiny.NewTree()
	w := newWalk(tree, r)
	for tick := k.First; tick < until; tick++ {
		var in Pad
		if ok, err := k.ReadInput(tick, &in); !ok || err != nil {
			t.Fatalf("ReadInput(%d): %v, %v", tick, ok, err)
		}
		w.Step(in)
	}
	return w, tree
}

func load(t *testing.T, file *bytes.Buffer) *destiny.Tree {
	t.Helper()
	tree, err := destiny.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	return tree
}

func TestTape_ARecordedRoundIsPlayedAgainFromTheFile(t *testing.T) {
	var file bytes.Buffer
	first := Round{Level: "pier", Seed: 7, Slip: 0.01}
	played := record(t, destiny.NewTree(), first, &file, 8)
	rec := load(t, &file)

	takes := rec.Takes()
	if len(takes) != 1 || takes[0].First != 0 || takes[0].Last != 29 {
		t.Fatalf("takes: %+v", takes)
	}
	again, tree := replayTake(t, takes[0], takes[0].Last+1, nil)

	if again.at != played.at || again.jumps != played.jumps || again.round != first {
		t.Errorf("the replay ended at %v with %d jumps in %+v; the game at %v with %d", again.at, again.jumps, again.round, played.at, played.jumps)
	}
	if d := takes[0].Diverged(tree); d != nil {
		t.Errorf("the replay left the recording: %+v\n%s\nrecorded:\n%s", d, tree, rec)
	}
}

func TestTape_ATestGoesToTheMomentBeforeALeaf(t *testing.T) {
	var file bytes.Buffer
	record(t, destiny.NewTree(), Round{Level: "pier", Slip: 0.01}, &file, 8)
	rec := load(t, &file)

	second := rec.Find("Walk.jump.Jumped")[1]
	before, tree := replayTake(t, rec.TakeAt(second.Tick), second.Tick, nil)

	// The walker stands where it stood before its second jump, and has not jumped yet.
	if before.jumps != 1 || before.steps != 21 || tree.Len() == 0 || len(tree.Find("Jumped")) != 1 {
		t.Fatalf("%d jumps after %d steps:\n%s", before.jumps, before.steps, tree)
	}
	before.Step(Pad{Jump: true})
	if got := tree.Find("Jumped"); len(got) != 2 || got[1].Tick != second.Tick {
		t.Errorf("the jump after it: %v", got)
	}
}

func TestTape_EqualInputsAreStoredOnce(t *testing.T) {
	tree := destiny.NewTree()
	record(t, tree, Round{}, nil, 0)

	tj := tree.ToJson()

	// 0.3 for seven ticks, a jump, 0.3 twice, -0.1 four times, 0.3 seven times, a jump, 0.3 to the end.
	var runs []int
	for _, in := range tj.Inputs {
		runs = append(runs, in.Repeat+1)
	}
	if !slices.Equal(runs, []int{7, 1, 2, 4, 7, 1, 8}) || len(tj.Starts) != 1 {
		t.Errorf("the runs of equal inputs: %v, %d starts", runs, len(tj.Starts))
	}
	if got := string(tj.Inputs[0].Value); got != `{"Move":0.3,"Seats":null}` {
		t.Errorf("the first input: %s", got)
	}
}

func TestTape_ReadInput(t *testing.T) {
	tree := destiny.NewTree()
	tree.Input(Pad{Move: 1})
	tree.Tick()
	tree.Tick() // tick 1 has no input
	tree.Input(Pad{Move: 2})
	tree.Input(Pad{Move: 3}) // the same tick again
	k := tree.Takes()[0]

	for tick, want := range map[int]float64{0: 1, 2: 3} {
		var in Pad
		if ok, err := k.ReadInput(tick, &in); !ok || err != nil || in.Move != want {
			t.Errorf("tick %d: %v, %v, %+v", tick, ok, err, in)
		}
	}
	for _, tick := range []int{-1, 1, 3, 99} {
		in := Pad{Move: 9}
		if ok, err := k.ReadInput(tick, &in); ok || err != nil || in.Move != 9 {
			t.Errorf("tick %d has an input: %v, %v, %+v", tick, ok, err, in)
		}
	}
	var none Round
	if ok, err := k.ReadStart(&none); ok || err != nil || k.First != 0 || k.Last != 2 {
		t.Errorf("a take that never started has a start value: %v, %v, %+v", ok, err, k)
	}
}

func TestTape_KeepsTheValueOfTheMoment(t *testing.T) {
	tree := destiny.NewTree()
	in := Pad{Seats: []int{1, 2}} // a game uses the same slice in every tick
	tree.Input(in)
	in.Seats[0] = 9
	tree.Tick()
	tree.Input(in)

	k := tree.Takes()[0]
	var first, second Pad
	if _, err := k.ReadInput(0, &first); err != nil {
		t.Fatal(err)
	}
	if _, err := k.ReadInput(1, &second); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(first.Seats, []int{1, 2}) || !slices.Equal(second.Seats, []int{9, 2}) {
		t.Errorf("the seats of the two ticks: %v, %v", first.Seats, second.Seats)
	}
}

func TestTape_ANumberComesBackAsItWas(t *testing.T) {
	stick := []float64{0.1 + 0.2, math.Pi, 1e-320, math.Copysign(0, -1), math.MaxFloat64, 1.0 / 3}
	tree := destiny.NewTree()
	for _, v := range stick {
		tree.Input(Pad{Move: v})
		tree.Tick()
	}
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	k := load(t, &file).Takes()[0]

	for tick, want := range stick {
		var in Pad
		if _, err := k.ReadInput(tick, &in); err != nil || math.Float64bits(in.Move) != math.Float64bits(want) {
			t.Errorf("tick %d: %v came back as %v (%v)", tick, want, in.Move, err)
		}
	}
}

func TestTape_ASessionOfSeveralTakes(t *testing.T) {
	tree := destiny.NewTree()
	held := Pad{Move: 0.3}
	tree.Input(held) // in the menu, before any round
	tree.Tick()
	one := newWalk(tree, Round{Level: "pier"})
	for range 5 {
		one.Step(held)
	}
	two := newWalk(tree, Round{Level: "reef"})
	for range 5 {
		two.Step(held) // the same input goes on into the next take
	}
	two.Step(Pad{Jump: true})
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	if got := tree.Takes(); got != nil {
		t.Errorf("after Dump the tree still holds %d takes", len(got))
	}
	rec := load(t, &file)

	takes := rec.Takes()
	var got [][2]int
	var levels []string
	for _, k := range takes {
		got = append(got, [2]int{k.First, k.Last})
		var r Round
		if ok, err := k.ReadStart(&r); err != nil {
			t.Fatal(err)
		} else if ok {
			levels = append(levels, r.Level)
		}
	}
	if !slices.Equal(got, [][2]int{{0, 0}, {1, 5}, {6, 11}}) || !slices.Equal(levels, []string{"pier", "reef"}) {
		t.Fatalf("takes %v with the levels %v", got, levels)
	}

	// A leaf leads to its take, and the take is played again on its own.
	jumped := rec.Find("Jumped")[0]
	k := rec.TakeAt(jumped.Tick)
	if k.First != 6 || rec.TakeAt(0).First != 0 || rec.TakeAt(5).First != 1 || rec.TakeAt(1000).First != 6 {
		t.Fatalf("the take of tick %d begins in %d", jumped.Tick, k.First)
	}
	again, replay := replayTake(t, k, k.Last+1, nil)
	if again.round.Level != "reef" || again.steps != 6 || again.jumps != 1 {
		t.Errorf("the replay of the second take: %+v", again)
	}
	if d := k.Diverged(replay); d != nil {
		t.Errorf("the replay left the recording: %+v", d)
	}
	var in Pad
	if ok, _ := k.ReadInput(5, &in); ok { // a tick of the take before
		t.Error("a take gave the input of a tick that is not its own")
	}
}

func TestTape_DivergedSaysWhereAReplayLeftTheRecording(t *testing.T) {
	var file bytes.Buffer
	record(t, destiny.NewTree(), Round{Slip: 0.01}, &file, 8)
	k := load(t, &file).Takes()[0]

	// The rules changed since: the walker slides further, and crosses a line a tick early.
	_, tree := replayTake(t, k, k.Last+1, func(r *Round) { r.Slip = 0.05 })
	d := k.Diverged(tree)

	if d == nil {
		t.Fatalf("no divergence:\n%s", tree)
	}
	if d.Tick != 2 || !slices.Equal(d.Extra, []string{"Walk.Step->Walk.move.Crossed"}) || len(d.Missing) != 0 {
		t.Errorf("diverged: %+v", d)
	}

	// Up to the tick before, the replay is the recording.
	_, short := replayTake(t, k, 2, func(r *Round) { r.Slip = 0.05 })
	if d := k.Diverged(short); d != nil {
		t.Errorf("two ticks of the replay already differ: %+v", d)
	}
}

func TestTape_DivergedCountsRoutesAndNotTheirOrder(t *testing.T) {
	grow := func(tree *destiny.Tree, tags ...string) {
		tree.Input(0)
		for _, tag := range tags {
			tree.Grow(tag, "n", len(tag))
		}
		tree.Tick()
	}
	rec := destiny.NewTree()
	grow(rec, "A", "B")
	grow(rec, "A", "A", "B")
	grow(rec, "C")
	k := rec.Takes()[0]

	for name, c := range map[string]struct {
		ticks [][]string
		want  *destiny.Divergence
	}{
		"the same":                  {[][]string{{"A", "B"}, {"A", "A", "B"}, {"C"}}, nil},
		"another order in a tick":   {[][]string{{"B", "A"}, {"A", "B", "A"}, {"C"}}, nil},
		"once less":                 {[][]string{{"A", "B"}, {"A", "B"}, {"C"}}, &destiny.Divergence{Tick: 1, Missing: []string{"TestTape_DivergedCountsRoutesAndNotTheirOrder.func1.A"}}},
		"another tick":              {[][]string{{"A"}, {"B", "A", "A", "B"}, {"C"}}, &destiny.Divergence{Tick: 0, Missing: []string{"TestTape_DivergedCountsRoutesAndNotTheirOrder.func1.B"}}},
		"something else":            {[][]string{{"A", "B"}, {"A", "A", "B"}, {"D", "D"}}, &destiny.Divergence{Tick: 2, Missing: []string{"TestTape_DivergedCountsRoutesAndNotTheirOrder.func1.C"}, Extra: []string{"TestTape_DivergedCountsRoutesAndNotTheirOrder.func1.D", "TestTape_DivergedCountsRoutesAndNotTheirOrder.func1.D"}}},
		"only the ticks it ended":   {[][]string{{"A", "B"}}, nil},
		"more ticks than the take":  {[][]string{{"A", "B"}, {"A", "A", "B"}, {"C"}, {"Z"}}, nil},
		"nothing was played at all": {nil, nil},
	} {
		t.Run(name, func(t *testing.T) {
			replay := destiny.NewTree()
			for _, tags := range c.ticks {
				grow(replay, tags...)
			}
			got := k.Diverged(replay)
			if (got == nil) != (c.want == nil) || got != nil && (got.Tick != c.want.Tick || !slices.Equal(got.Missing, c.want.Missing) || !slices.Equal(got.Extra, c.want.Extra)) {
				t.Errorf("got %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestTape_AValueThatJSONCannotHold(t *testing.T) {
	tree := destiny.NewTree()
	tree.Start(math.NaN())
	tree.Input(Pad{Move: 1})
	tree.Grow("Kept")
	tree.Tick()
	tree.Input(func() {})
	tree.Tick()
	tree.Input(Pad{Move: 3})

	check := func(err error, route string, tick int) {
		t.Helper()
		e, ok := errors.FromError(err)
		if !ok {
			t.Fatalf("got %T (%v), want an *errors.Error", err, err)
		}
		if e.Tag != destiny.TagTapeEncodeFailed || !e.HasRoute(route) || e.Metadata["tick"] != tick {
			t.Errorf("tag %q, route %s, metadata %v", e.Tag, e.Route(), e.Metadata)
		}
	}
	k := tree.Takes()[0]
	var r Round
	_, err := k.ReadStart(&r)
	check(err, "Tree.Start.TapeEncodeFailed", 0)
	var in Pad
	ok, err := k.ReadInput(1, &in)
	if ok {
		t.Error("the tick has an input")
	}
	check(err, "Tree.Input.TapeEncodeFailed", 1)

	// Dump writes the rest, and says once what is missing.
	var file bytes.Buffer
	check(tree.Dump(&file), "Tree.Start.TapeEncodeFailed", 0)
	if err := tree.Dump(&file); err != nil {
		t.Errorf("the second Dump says it again: %v", err)
	}
	rec := load(t, &file)
	k = rec.Takes()[0]
	if ok, err := k.ReadStart(&r); ok || err != nil || k.First != 0 || k.Last != 2 || !rec.HasRoute("Kept") {
		t.Errorf("the take that was read back: %v, %v, %+v", ok, err, k)
	}
	for tick, want := range map[int]bool{0: true, 1: false, 2: true} {
		if ok, err := k.ReadInput(tick, &in); ok != want || err != nil {
			t.Errorf("tick %d: %v, %v", tick, ok, err)
		}
	}
}

func TestTape_AValueThatDoesNotFit(t *testing.T) {
	tree := destiny.NewTree()
	tree.Start(Round{Level: "pier"})
	tree.Input(Pad{Move: 1})
	k := tree.Takes()[0]

	var wrong []string
	_, startErr := k.ReadStart(&wrong)
	_, inputErr := k.ReadInput(0, &wrong)

	for route, err := range map[string]error{"Take.ReadStart.TapeDecodeFailed": startErr, "Take.ReadInput.TapeDecodeFailed": inputErr} {
		e, ok := errors.FromError(err)
		if !ok || e.Tag != destiny.TagTapeDecodeFailed || !e.HasRoute(route) || e.Metadata["tick"] != 0 {
			t.Errorf("%s: got %v", route, err)
		}
	}
}

func TestTape_ANilStartValueIsAStartValue(t *testing.T) {
	tree := destiny.NewTree()
	tree.Start(nil)
	tree.Input(nil)
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	k := load(t, &file).Takes()[0]

	var r *Round
	in := []int{1}
	okStart, errStart := k.ReadStart(&r)
	okInput, errInput := k.ReadInput(0, &in)
	if !okStart || !okInput || errStart != nil || errInput != nil || r != nil || in != nil {
		t.Errorf("start %v %v %v, input %v %v %v", okStart, errStart, r, okInput, errInput, in)
	}
}

func TestTape_DumpKeepsTheTapeWhenTheWriterFails(t *testing.T) {
	tree := destiny.NewTree()
	w := newWalk(tree, Round{Level: "pier"})
	for tick := range 4 {
		w.Step(script(tick))
	}
	if err := tree.Dump(brokenDisk{stdErrors.New("no space left on device")}); err == nil {
		t.Fatal("Dump did not fail")
	}
	for tick := 4; tick < 9; tick++ {
		w.Step(script(tick))
	}
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	line := slices.Clone(file.Bytes())
	rec := load(t, &file)

	k := rec.Takes()[0]
	if len(rec.Takes()) != 1 || k.First != 0 || k.Last != 8 {
		t.Fatalf("takes: %+v", k)
	}
	_, replay := replayTake(t, k, 9, nil)
	if d := k.Diverged(replay); d != nil {
		t.Errorf("the replay left the recording: %+v", d)
	}
	var tj destiny.TreeJson
	// What was kept and what came after it are one tape: 0.3 seven times, a jump, 0.3 once.
	if err := json.Unmarshal(line, &tj); err != nil || len(tj.Inputs) != 3 || tj.Inputs[0].Repeat != 6 || len(tj.Starts) != 1 {
		t.Errorf("%v: %d runs of inputs in the line, %d starts", err, len(tj.Inputs), len(tj.Starts))
	}
}

func TestTape_ATapeWithoutLeavesIsWritten(t *testing.T) {
	tree := destiny.NewTree()
	tree.Start(Round{Level: "pier"})
	tree.Input(Pad{})
	var file bytes.Buffer
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	size := file.Len()
	if err := tree.Dump(&file); err != nil || file.Len() != size || size == 0 {
		t.Errorf("%v: %d bytes, then %d", err, size, file.Len())
	}
	if rec := load(t, &file); len(rec.Takes()) != 1 || rec.Len() != 0 {
		t.Errorf("%d takes, %d leaves", len(rec.Takes()), rec.Len())
	}
}

func TestTape_AFileWithoutATapeHasNoTakes(t *testing.T) {
	old := `{"Paths":[{"StackFrames":[{"FuncName":"Tick","StructName":"Game"}]}],"Leaves":[{"Tag":"LowHealth","Path":0,"Tick":3}]}` + "\n"

	rec := load(t, bytes.NewBufferString(old))

	if rec.Takes() != nil || rec.TakeAt(3) != nil || !rec.HasRoute("Game.Tick.LowHealth") {
		t.Errorf("takes %v:\n%s", rec.Takes(), rec)
	}
}

func TestTape_ToJsonAndSlogKeepIt(t *testing.T) {
	tree := destiny.NewTree()
	record(t, tree, Round{Level: "pier", Slip: 0.01}, nil, 0)

	raw, err := json.Marshal(tree.ToJson())
	if err != nil {
		t.Fatal(err)
	}
	var back destiny.TreeJson
	if err := json.Unmarshal(raw, &back); err != nil {
		t.Fatal(err)
	}
	var log bytes.Buffer
	slog.New(slog.NewJSONHandler(&log, nil)).Info("round", "tree", tree)
	var entry struct {
		Tree destiny.TreeJson `json:"tree"`
	}
	if err := json.Unmarshal(log.Bytes(), &entry); err != nil {
		t.Fatal(err)
	}

	for name, tj := range map[string]destiny.TreeJson{"ToJson": back, "slog": entry.Tree} {
		k := destiny.FromJson(tj).Takes()[0]
		_, replay := replayTake(t, k, k.Last+1, nil)
		if d := k.Diverged(replay); d != nil || k.Last != 29 {
			t.Errorf("%s: the replay left the recording: %+v", name, d)
		}
	}
	if len(tree.Takes()) != 1 {
		t.Error("ToJson took the tape away")
	}
}

func TestTape_OnlyAndDuringCopyLeaves(t *testing.T) {
	tree := destiny.NewTree()
	record(t, tree, Round{}, nil, 0)

	if tree.Only("Jumped").Takes() != nil || tree.During(0, 9).Takes() != nil {
		t.Error("a copy of the leaves has a tape")
	}
	if len(tree.Takes()) != 1 {
		t.Error("the tree lost its tape")
	}
}

func TestTape_ANilTreeAndANilTake(t *testing.T) {
	var tree *destiny.Tree
	tree.Start(Round{})
	tree.Input(Pad{})
	if tree.Takes() != nil || tree.TakeAt(0) != nil {
		t.Error("a nil tree has takes")
	}

	var k *destiny.Take
	var in Pad
	okStart, errStart := k.ReadStart(&in)
	okInput, errInput := k.ReadInput(0, &in)
	if okStart || okInput || errStart != nil || errInput != nil || k.Diverged(destiny.NewTree()) != nil {
		t.Error("a nil take holds something")
	}
	real := destiny.NewTree()
	real.Input(Pad{})
	if real.Takes()[0].Diverged(nil) != nil {
		t.Error("a nil replay diverged")
	}
}

func TestTape_IsSafeWhileAnotherGoroutineDumps(t *testing.T) {
	tree := destiny.NewTree()
	var file bytes.Buffer
	var wg sync.WaitGroup
	wg.Go(func() {
		for range 50 {
			if err := tree.Dump(&file); err != nil {
				t.Error(err)
			}
		}
	})
	w := newWalk(tree, Round{Slip: 0.01})
	for tick := range 500 {
		w.Step(script(tick % 30))
	}
	wg.Wait()
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}

	k := load(t, &file).Takes()[0]
	_, replay := replayTake(t, k, k.Last+1, nil)
	if d := k.Diverged(replay); d != nil || k.Last != 499 {
		t.Errorf("last tick %d, diverged: %+v", k.Last, d)
	}
}

// busyDisk fails, and the game goes on while it does.
type busyDisk struct{ meanwhile func() }

func (d busyDisk) Write([]byte) (int, error) {
	d.meanwhile()
	return 0, stdErrors.New("the disk is busy")
}

func TestTape_WhatWasRecordedDuringAFailedDumpComesAfterWhatWasKept(t *testing.T) {
	tree := destiny.NewTree()
	w := newWalk(tree, Round{Level: "pier"})
	for tick := range 4 {
		w.Step(script(tick))
	}
	err := tree.Dump(busyDisk{func() {
		for tick := 4; tick < 9; tick++ {
			w.Step(script(tick))
		}
	}})
	if err == nil {
		t.Fatal("Dump did not fail")
	}

	takes := tree.Takes()
	if len(takes) != 1 || takes[0].First != 0 || takes[0].Last != 8 {
		t.Fatalf("%d takes: %+v", len(takes), takes[0])
	}
	_, replay := replayTake(t, takes[0], 9, nil)
	if d := takes[0].Diverged(replay); d != nil || replay.Len() != tree.Len() {
		t.Errorf("the replay left the recording: %+v", d)
	}
	if runs := tree.ToJson().Inputs; len(runs) != 3 || runs[0].Repeat != 6 { // 0.3 seven times over the failure, a jump, 0.3
		t.Errorf("the runs of inputs: %+v", runs)
	}
}

func TestTape_ALaterLineReplacesTheInputOfATick(t *testing.T) {
	file := bytes.NewBufferString(`{"Paths":[],"Leaves":[],"Starts":[{"Value":{"Level":"pier"}}],"Inputs":[{"Repeat":9,"Value":{"Move":1}}]}
{"Paths":[],"Leaves":[],"Inputs":[{"Tick":4,"Value":{"Move":2}},{"Tick":9,"Value":{"Move":3}},{"Tick":10,"Repeat":1,"Value":{"Move":3}}]}
{"Paths":[],"Leaves":[],"Starts":[{"Tick":6,"Value":{"Level":"reef"}}]}
`)

	rec := load(t, file)

	var moves []float64
	for _, k := range rec.Takes() {
		for tick := k.First; tick <= k.Last; tick++ {
			var in Pad
			if ok, err := k.ReadInput(tick, &in); !ok || err != nil {
				t.Fatalf("tick %d: %v, %v", tick, ok, err)
			}
			moves = append(moves, in.Move)
		}
	}
	if want := []float64{1, 1, 1, 1, 2, 1, 1, 1, 1, 3, 3, 3}; !slices.Equal(moves, want) {
		t.Errorf("the inputs of the ticks: %v, want %v", moves, want)
	}
	if takes := rec.Takes(); len(takes) != 2 || takes[0].Last != 5 || takes[1].First != 6 || takes[1].Last != 11 {
		t.Errorf("takes: %+v", takes)
	}
	// Equal inputs that follow each other, in one line or in two, are one run.
	if runs := rec.ToJson().Inputs; len(runs) != 4 || runs[3].Tick != 9 || runs[3].Repeat != 2 {
		t.Errorf("the runs of inputs: %+v", runs)
	}
}
