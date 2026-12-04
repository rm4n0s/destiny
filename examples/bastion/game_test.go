package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/destiny/examples/record"
	"github.com/rm4n0s/glutter/gluttertest"
	"github.com/rm4n0s/glutter/services"
	"github.com/rm4n0s/glutter/ui"
)

// frame is the time of one frame of the page: one step of the world.
const frame = time.Second / 60

// newGame starts the page on a tester with a recording GPU device and returns it with the state of the page.
func newGame(t *testing.T, opts GameOpts) (*gluttertest.Tester, *gameState) {
	t.Helper()
	ts := gluttertest.New(t, gluttertest.Opts{GPU: true})
	ts.SetViewSize(ui.Size{Width: 1100, Height: 720})
	ts.PumpWidget(NewGameApp(opts))
	ts.Pump(frame)
	return ts, gluttertest.StateOf[*gameState](ts, gluttertest.ByType[*GamePage]())
}

func pumpFrames(ts *gluttertest.Tester, n int) {
	for range n {
		ts.Pump(frame)
	}
}

func onScreen(ts *gluttertest.Tester, text string) bool {
	return len(ts.Elements(gluttertest.ByText(text))) > 0
}

func TestThePageShowsTheField(t *testing.T) {
	ts, s := newGame(t, GameOpts{Fate: destiny.NewTree()})

	// The cells of the ground, the spawn, the base and the cursor.
	if got := len(s.stage.scene.Items()); got != cols*rows+3 {
		t.Errorf("the scene has %d items, want %d", got, cols*rows+3)
	}
	for _, text := range []string{"Gold 120", "Base 5", "Wave 1 / 3", "Build! The wave comes in 5 s"} {
		if !onScreen(ts, text) {
			t.Errorf("no %q on the screen", text)
		}
	}
}

func TestTheKeysBuildATowerAndStartTheWave(t *testing.T) {
	tree := destiny.NewTree()
	ts, s := newGame(t, GameOpts{Fate: tree})
	start := s.world.cursor

	ts.SendKeyEvent(services.LogicalKeyboardKeyArrowUp)
	ts.SendKeyEvent(services.LogicalKeyboardKeyArrowLeft)
	ts.SendKeyEvent(services.LogicalKeyboardKeyArrowLeft)
	ts.SendKeyEvent(services.LogicalKeyboardKeySpace)
	pumpFrames(ts, 3)

	want := cell{start.col - 2, start.row - 1}
	if s.world.cursor != want || len(s.world.towers) != 1 || s.world.towers[0].at != want {
		t.Fatalf("the cursor is at %v and there are %d towers, want a tower at %v", s.world.cursor, len(s.world.towers), want)
	}
	if !onScreen(ts, "Gold 80") || len(s.stage.towers) != 1 {
		t.Errorf("the page does not show the tower: %d items of towers", len(s.stage.towers))
	}
	// The planner searched on its goroutine while the page went on, and the world used its answer in the next frame.
	if !tree.HasRoute("World.Step->World.build->World.place->Planner.request->Planner.search->World.applyPlan.Rerouted") {
		t.Errorf("the tower was not planned for:\n%s", tree)
	}

	ts.SendKeyEvent(services.LogicalKeyboardKeyEnter)
	pumpFrames(ts, 2)
	if s.world.phase != Wave || !onScreen(ts, "The creeps are coming") {
		t.Errorf("after Enter the game is %v", s.world.phase)
	}
	started := tree.Find("World.Step->Building->World.prepare.WaveStarted")
	if len(started) != 1 || started[0].Metadata["asked"] != true {
		t.Errorf("the wave:\n%s", tree.Only("Building"))
	}

	// Glutter calls the frame of the page through its ticker and its scheduler, and the planner runs on a goroutine of its own.
	// None of that is in a route: they all start at World.Step, as they do in the tests of the world.
	for _, route := range tree.Routes() {
		if !strings.HasPrefix(route, "World.Step->") {
			t.Errorf("a route does not start at the step of the world: %s", route)
		}
	}
}

func TestTheBotWinsOnThePageAndTheGameIsRecorded(t *testing.T) {
	name := filepath.Join(t.TempDir(), "game.destiny")
	rec, err := record.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	ts, s := newGame(t, GameOpts{Record: rec, Demo: true})

	most := 0
	for i := 0; s.world.phase == Building || s.world.phase == Wave; i++ {
		if i > 60*600 {
			t.Fatalf("the bot did not finish in ten minutes: wave %d, base %d", s.world.wave+1, s.world.base.hp)
		}
		ts.Pump(frame)
		most = max(most, rec.Tree().Len())
	}
	pumpFrames(ts, 2)
	if s.world.phase != Won || !onScreen(ts, "The bastion stands!") {
		t.Fatalf("the game ended %v", s.world.phase)
	}
	if most > 200 {
		t.Errorf("the tree held up to %d leaves: it is not written out every second", most)
	}
	// A tower of the page for each tower of the world, and no creep left.
	if len(s.stage.towers) != len(s.world.towers) || len(s.stage.creeps) != 0 {
		t.Errorf("the stage has %d towers and %d creeps, the world %d towers", len(s.stage.towers), len(s.stage.creeps), len(s.world.towers))
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}

	// The file tells the story of the game.
	file, err := os.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = file.Close() }() // it was only read
	recorded, err := destiny.Load(file)
	if err != nil {
		t.Fatal(err)
	}
	var story []string
	for _, l := range recorded.Leaves() {
		switch l.Tag {
		case "WaveStarted", "Cleared", "Victory", "Destroyed":
			story = append(story, l.Tag)
		}
	}
	want := []string{"WaveStarted", "Cleared", "WaveStarted", "Cleared", "WaveStarted", "Victory"}
	if !slices.Equal(story, want) {
		t.Errorf("the story of the recording:\n  got  %v\n  want %v", story, want)
	}
	if got := len(recorded.Find("World.Step->Wave->World.fight->Tower.update->Tower.fire->Creep.hurt->Creep.die.Killed")); got != 4+6+9 {
		t.Errorf("the recording has %d kills, want %d", got, 4+6+9)
	}
}

func TestALostGameIsPlayedAgainWithEnter(t *testing.T) {
	tree := destiny.NewTree()
	ts, s := newGame(t, GameOpts{Fate: tree, Waves: "9x10"})
	s.world.base.hp = 1

	ts.SendKeyEvent(services.LogicalKeyboardKeyEnter) // the wave, with no tower
	for i := 0; s.world.phase != Lost && i < 60*30; i++ {
		ts.Pump(frame)
	}
	pumpFrames(ts, 2)
	if s.world.phase != Lost || !onScreen(ts, "The bastion fell") {
		t.Fatalf("the game is %v", s.world.phase)
	}
	if !tree.HasRoute("World.Step->Wave->World.fight->Creep.advance->Base.hit.Destroyed") {
		t.Errorf("the tree does not say how the base fell:\n%s", tree)
	}

	ts.SendKeyEvent(services.LogicalKeyboardKeyEnter)
	pumpFrames(ts, 2)

	if s.world.phase != Building || onScreen(ts, "The bastion fell") || !onScreen(ts, "Base 5") {
		t.Errorf("after Enter the game is %v", s.world.phase)
	}
}

func TestAScriptThatCannotBePlayedShowsWhy(t *testing.T) {
	ts, _ := newGame(t, GameOpts{Waves: "4x60, 6"})

	if !onScreen(ts, "The game could not start: a wave is not written as count x health") {
		t.Error("the page does not say why the game did not start")
	}
}
