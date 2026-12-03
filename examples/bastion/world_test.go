package main

import (
	"bytes"
	"slices"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
)

func newWorld(t *testing.T, script string) (*World, *destiny.Tree) {
	t.Helper()
	tree := destiny.NewTree()
	w, err := NewWorld(script, tree)
	if err != nil {
		t.Fatal(err)
	}
	return w, tree
}

// wantRoutes checks the shape of a tree: these routes, in this order, and no others.
func wantRoutes(t *testing.T, tree *destiny.Tree, want ...string) {
	t.Helper()
	if got := tree.Routes(); !slices.Equal(got, want) {
		t.Errorf("routes:\n  got  %q\n  want %q\ntree:\n%s", got, want, tree)
	}
}

// wantRouteSet checks the shape of a tree in which another goroutine grew leaves: these routes and no others, in any order. The
// leaves of the planner have no fixed place among those of the step that goes on while it searches.
func wantRouteSet(t *testing.T, tree *destiny.Tree, want ...string) {
	t.Helper()
	got := tree.Routes()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("routes:\n  got  %q\n  want %q\ntree:\n%s", got, want, tree)
	}
}

// buildAt builds a tower on a cell and plays the step in which the planner's answer is used.
func buildAt(w *World, at cell) {
	w.cursor = at
	w.Step(Input{Build: true})
	w.Step(Input{})
}

func steps(w *World, n int, in Input) {
	for range n {
		w.Step(in)
	}
}

func TestATowerIsPaidPlacedAndPlannedFor(t *testing.T) {
	w, tree := newWorld(t, defaultWaves)

	buildAt(w, cell{6, 3}) // in the middle of the way of the creeps

	const place = "World.Step->World.build->World.place"
	wantRouteSet(t, tree,
		"World.Step->World.build->Bank.spend.Paid",
		place+".Placed",
		// The search ran on another goroutine, and its answer was used one step later. Both routes go on from the tower.
		place+"->Planner.request->Planner.search.Found",
		place+"->Planner.request->Planner.search->World.applyPlan.Rerouted",
	)
	rerouted := tree.Find("World.applyPlan.Rerouted")[0]
	if rerouted.Tick != 1 || rerouted.Metadata["steps"] != cols-1+2 {
		t.Errorf("the new way: tick %d, %v steps, want tick 1 and %d steps (two more than the straight way)", rerouted.Tick, rerouted.Metadata["steps"], cols-1+2)
	}
	if w.bank.gold != startGold-towerCost || len(w.towers) != 1 {
		t.Errorf("gold %d, towers %d", w.bank.gold, len(w.towers))
	}
}

func TestATowerThatClosesTheWayIsTakenBack(t *testing.T) {
	w, tree := newWorld(t, defaultWaves)
	w.bank.gold = 1000
	for row := 0; row < rows-1; row++ {
		buildAt(w, cell{6, row}) // a wall with one gap
	}
	gold, before := w.bank.gold, tree.Len()

	buildAt(w, cell{6, rows - 1}) // the gap

	const place = "World.Step->World.build->World.place"
	last := tree.During(2*(rows-1), 2*rows)
	wantRouteSet(t, last,
		"World.Step->World.build->Bank.spend.Paid",
		place+".Placed",
		place+"->Planner.request->Planner.search.NoWay",
		place+"->Planner.request->Planner.search->World.applyPlan.Blocked",
		place+"->Planner.request->Planner.search->World.applyPlan->Bank.refund.Refunded",
	)
	if got := tree.Len() - before; got != 5 {
		t.Errorf("the last tower grew %d leaves, want 5", got)
	}
	if w.bank.gold != gold || len(w.towers) != rows-1 || w.blocked[rows-1][6] || w.dist[spawn.row][spawn.col] < 0 {
		t.Errorf("gold %d (was %d), towers %d, the way is %d steps", w.bank.gold, gold, len(w.towers), w.dist[spawn.row][spawn.col])
	}
	// The six towers before it were all planned for and kept.
	if got := len(tree.Find("World.applyPlan.Rerouted")); got != rows-1 {
		t.Errorf("%d towers changed the way, want %d", got, rows-1)
	}
}

func TestATowerThatCannotBeBuilt(t *testing.T) {
	w, tree := newWorld(t, defaultWaves)
	buildAt(w, cell{6, 3}) // the steps 0 and 1

	buildAt(w, cell{6, 3}) // on the tower
	buildAt(w, spawn)
	buildAt(w, base)
	w.bank.gold = towerCost - 1
	buildAt(w, cell{2, 2})

	// What happened after the first tower: nothing was paid for and nothing was placed.
	after := tree.During(2, 99)
	wantRoutes(t, after,
		"World.Step->World.build.Occupied",
		"World.Step->World.build->Bank.spend.TooPoor",
	)
	if got := len(after.Find("World.build.Occupied")); got != 3 {
		t.Errorf("%d cells were occupied, want 3", got)
	}
	if len(w.towers) != 1 {
		t.Errorf("towers %d", len(w.towers))
	}
}

func TestAWaveStartsWhenTheTimeIsUpOrWhenAsked(t *testing.T) {
	w, tree := newWorld(t, defaultWaves)
	steps(w, buildTime-1, Input{})
	if tree.Len() != 0 || w.phase != Building {
		t.Fatalf("the wave started early:\n%s", tree)
	}
	w.Step(Input{})
	started := tree.Find("World.Step->Building->World.prepare.WaveStarted")
	if len(started) != 1 || started[0].Tick != buildTime-1 || started[0].Metadata["asked"] != false || w.phase != Wave {
		t.Errorf("the wave that starts by itself:\n%s", tree)
	}

	w, tree = newWorld(t, defaultWaves)
	w.Step(Input{Start: true})
	started = tree.Find("World.Step->Building->World.prepare.WaveStarted")
	if len(started) != 1 || started[0].Tick != 0 || started[0].Metadata["asked"] != true || started[0].Metadata["creeps"] != 4 {
		t.Errorf("the wave that was asked for:\n%s", tree)
	}
}

func TestWithoutTowersTheBaseFalls(t *testing.T) {
	w, tree := newWorld(t, "9x10")

	w.Step(Input{Start: true})
	for w.phase == Wave && w.steps < 60*60 {
		w.Step(Input{})
	}

	// The whole game, and nothing else: no shot, no kill, no bounty.
	wantRoutes(t, tree,
		"World.Step->Building->World.prepare.WaveStarted",
		"World.Step->Wave->World.fight->World.spawn.Spawned",
		"World.Step->Wave->World.fight->Creep.advance->Base.hit.Damaged",
		"World.Step->Wave->World.fight->Creep.advance->Base.hit.Destroyed",
	)
	if w.phase != Lost || w.base.hp != 0 {
		t.Errorf("the game is %v, the base has %d health", w.phase, w.base.hp)
	}
	if got := len(tree.Find("Base.hit.Damaged")); got != baseHealth {
		t.Errorf("%d creeps hit the base, want %d", got, baseHealth)
	}
	// The creeps came one after the other, and each walked the straight way.
	spawned, damaged := tree.Find("World.spawn.Spawned"), tree.Find("Base.hit.Damaged")
	if got := spawned[1].Tick - spawned[0].Tick; got != spawnInterval {
		t.Errorf("%d steps between two creeps, want %d", got, spawnInterval)
	}
	walk := damaged[0].Tick - spawned[0].Tick
	if want := (cols - 1) * 60 * 2 / 3; walk < want || walk > want+6 { // 1.5 cells a second, and a little lost at each cell
		t.Errorf("the first creep walked %d steps, want about %d", walk, want)
	}
}

func TestATowerShootsWhatComesNear(t *testing.T) {
	w, tree := newWorld(t, "1x90") // one creep that takes three shots
	buildAt(w, cell{6, 2})         // beside the way; the steps 0 and 1

	w.Step(Input{Start: true})
	for w.phase == Wave && w.steps < 60*60 {
		w.Step(Input{})
	}
	shots := tree.During(2, 9999) // what happened after the tower was built

	const fire = "World.Step->Wave->World.fight->Tower.update->Tower.fire->Creep.hurt"
	wantRoutes(t, shots,
		"World.Step->Building->World.prepare.WaveStarted",
		"World.Step->Wave->World.fight->World.spawn.Spawned",
		fire+".Damaged",
		fire+"->Creep.die.Killed",
		fire+"->Creep.die->Bank.earn.Bounty",
		"World.Step->Wave->World.fight.Victory",
	)
	hits := shots.Find(fire + ".Damaged")
	if len(hits) != 3 || hits[1].Tick-hits[0].Tick != towerCooldown+1 || hits[2].Metadata["hp"] != 0 {
		t.Fatalf("%d hits\n%s", len(hits), shots)
	}
	if w.phase != Won || w.base.hp != baseHealth || w.bank.gold != startGold-towerCost+bounty {
		t.Errorf("the game is %v, base %d, gold %d", w.phase, w.base.hp, w.bank.gold)
	}
}

func TestCreepsWalkAroundATower(t *testing.T) {
	w, _ := newWorld(t, "3x1000")
	tower := cell{6, 3}
	buildAt(w, tower) // in the middle of the straight way

	w.Step(Input{Start: true})
	rowsSeen := map[int]bool{}
	for w.phase == Wave && w.steps < 60*60 {
		w.Step(Input{})
		for _, c := range w.creeps {
			if c.cell() == tower {
				t.Fatalf("creep %d walked through the tower", c.id)
			}
			rowsSeen[c.cell().row] = true
		}
	}
	if !rowsSeen[spawn.row] || len(rowsSeen) != 2 {
		t.Errorf("the creeps walked in the rows %v, want the row of the spawn and one beside it", rowsSeen)
	}
}

// play runs the bot until the game ends, and fails the test when it does not.
func play(t *testing.T, w *World, eachSecond func()) {
	t.Helper()
	for w.phase == Building || w.phase == Wave {
		if w.steps > 60*600 {
			t.Fatalf("the game did not end in ten minutes: wave %d, base %d, gold %d", w.wave+1, w.base.hp, w.bank.gold)
		}
		w.Step(bot(w))
		if w.steps%60 == 0 && eachSecond != nil {
			eachSecond()
		}
	}
}

func TestAWholeGame(t *testing.T) {
	w, tree := newWorld(t, defaultWaves)

	play(t, w, nil)

	if w.phase != Won {
		t.Fatalf("the game ended %v in wave %d with %d towers\n%s", w.phase, w.wave+1, len(w.towers), tree)
	}
	// The story of the game, in the order it happened.
	var story []string
	for _, l := range tree.Leaves() {
		switch l.Tag {
		case "WaveStarted", "Cleared", "Victory", "Destroyed":
			story = append(story, l.Tag)
		}
	}
	want := []string{"WaveStarted", "Cleared", "WaveStarted", "Cleared", "WaveStarted", "Victory"}
	if !slices.Equal(story, want) {
		t.Errorf("the story:\n  got  %v\n  want %v", story, want)
	}
	// Every creep that came was killed or reached the base.
	spawned, killed, arrived := len(tree.Find("World.spawn.Spawned")), len(tree.Find("Creep.die.Killed")), len(tree.Find("Base.hit.Damaged"))
	if spawned != 4+6+9 || killed+arrived != spawned {
		t.Errorf("%d creeps came, %d were killed and %d arrived", spawned, killed, arrived)
	}
	// No tower of the bot closed the way.
	if tree.HasRoute("World.applyPlan.Blocked") || !tree.HasRoute("World.applyPlan.Rerouted") {
		t.Errorf("the towers of the bot:\n%s", tree.Only("World.place"))
	}
	t.Logf("%d leaves in %d steps on %d routes; %d towers, base %d\n%s", tree.Len(), w.steps, len(tree.Routes()), len(w.towers), w.base.hp, tree)
}

func TestTheTreeDoesNotChangeTheGame(t *testing.T) {
	recorded, _ := newWorld(t, defaultWaves)
	plain, err := NewWorld(defaultWaves, nil) // no tree at all
	if err != nil {
		t.Fatal(err)
	}

	play(t, recorded, nil)
	play(t, plain, nil)

	if recorded.steps != plain.steps || recorded.phase != plain.phase || recorded.base.hp != plain.base.hp || recorded.bank.gold != plain.bank.gold {
		t.Errorf("with a tree: %d steps, %v, base %d, gold %d; without: %d steps, %v, base %d, gold %d",
			recorded.steps, recorded.phase, recorded.base.hp, recorded.bank.gold, plain.steps, plain.phase, plain.base.hp, plain.bank.gold)
	}
}

func TestARecordedGameIsPlayedAgain(t *testing.T) {
	// The game that runs at the player's: it writes its tree out every second.
	w, tree := newWorld(t, defaultWaves)
	var file bytes.Buffer
	play(t, w, func() {
		if err := tree.Dump(&file); err != nil {
			t.Fatal(err)
		}
	})
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}

	// The test that reads the file later and plays the same game.
	recorded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	again, replay := newWorld(t, defaultWaves)
	play(t, again, nil)

	// The planner's goroutine grows its leaves when it gets to run, so the order of the routes is not fixed: compare them sorted.
	got, want := replay.Routes(), recorded.Routes()
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the game took other paths than the recorded one:\n%s\nrecorded:\n%s", replay, recorded)
	}
	if replay.Len() != recorded.Len() {
		t.Errorf("%d leaves, the recording has %d", replay.Len(), recorded.Len())
	}
}

func TestAScriptThatCannotBePlayed(t *testing.T) {
	for name, c := range map[string]struct{ text, tag string }{
		"empty":      {"  ", TagWavesEmpty},
		"no x":       {"4x60, 6", TagWaveMalformed},
		"no count":   {"fourx60", TagWaveMalformed},
		"no health":  {"4xsixty", TagWaveMalformed},
		"no creeps":  {"0x60", TagWaveMalformed},
		"no life":    {"4x0", TagWaveMalformed},
		"empty wave": {"4x60,", TagWaveMalformed},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewWorld(c.text, nil)

			e, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("NewWorld returned %T (%v), want an *errors.Error", err, err)
			}
			if !e.HasRoute("NewWorld->parseWaves." + c.tag) {
				t.Errorf("the error took the path %s, want NewWorld->parseWaves.%s", e.Route(), c.tag)
			}
		})
	}
	_, err := NewWorld("4x60, 6", nil)
	if e, _ := errors.FromError(err); e.Metadata["wave"] != 2 || e.Metadata["text"] != "6" {
		t.Errorf("the metadata of the malformed wave: %v", e.Metadata)
	}
}
