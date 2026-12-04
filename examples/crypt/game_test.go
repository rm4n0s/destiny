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

func TestThePageShowsTheCrypt(t *testing.T) {
	ts, s := newGame(t, GameOpts{Fate: destiny.NewTree()})

	// The floor, 39 wall tiles, the door, the player, the sword and three orcs.
	if got := len(s.stage.scene.Items()); got != 1+39+1+1+1+3 {
		t.Errorf("the scene has %d items", got)
	}
	for _, text := range []string{"Health 100", "Orcs 0 / 3", "Gold 0", "The door is locked"} {
		if !onScreen(ts, text) {
			t.Errorf("no %q on the screen", text)
		}
	}
	if onScreen(ts, "Recording") || onScreen(ts, "You escaped!") {
		t.Error("the page shows a recording or an end at the start")
	}
}

func TestTheKeysPlayAndTheRoutesStartAtTheStep(t *testing.T) {
	tree := destiny.NewTree()
	ts, s := newGame(t, GameOpts{Fate: tree})
	start := s.world.player.pos

	ts.SendKeyDownEvent(services.LogicalKeyboardKeyKeyW)
	pumpFrames(ts, 30)
	ts.SendKeyUpEvent(services.LogicalKeyboardKeyKeyW)
	if got := s.world.player.pos; got.Z > start.Z-2 || got.X != start.X {
		t.Errorf("half a second of W moved the player from %v to %v", start, got)
	}

	// Space swings once, however long it is held.
	ts.SendKeyDownEvent(services.LogicalKeyboardKeySpace)
	pumpFrames(ts, swordCooldown+10)
	ts.SendKeyUpEvent(services.LogicalKeyboardKeySpace)
	if got := len(tree.Find("Player.swingSword")); got != 1 || !tree.HasRoute("World.Step->Player.act->Player.swingSword.Missed") {
		t.Errorf("holding Space made %d swings:\n%s", got, tree.Only("Player.swingSword"))
	}

	// Glutter calls the frame of the page through its ticker and its scheduler. None of that is in a route: they all start at
	// World.Step, as they do in the tests of the world.
	for _, route := range tree.Routes() {
		if !strings.HasPrefix(route, "World.Step->") {
			t.Errorf("a route does not start at the step of the world: %s", route)
		}
	}
	if tree.Len() == 0 {
		t.Error("the page grew nothing")
	}
}

func TestAKillShowsOnThePage(t *testing.T) {
	tree := destiny.NewTree()
	ts, s := newGame(t, GameOpts{Fate: tree})
	orc := s.world.orcs[0]
	orc.hp = swordDamage
	putPlayer(s.world, orc, 1.5)

	ts.SendKeyDownEvent(services.LogicalKeyboardKeySpace) // the page reads the keys that are down in a frame
	pumpFrames(ts, 2)
	ts.SendKeyUpEvent(services.LogicalKeyboardKeySpace)

	if !tree.HasRoute("World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill.Advanced") {
		t.Errorf("the swing did not kill:\n%s", tree.Only("Player.act"))
	}
	if !onScreen(ts, "Orcs 1 / 3") {
		t.Error("the page does not show the kill")
	}
	if s.stage.orcs[0].Visible() {
		t.Error("the dead orc is still shown")
	}
}

func TestTheBotWinsOnThePageAndTheGameIsRecorded(t *testing.T) {
	name := filepath.Join(t.TempDir(), "game.destiny")
	rec, err := record.Open(name)
	if err != nil {
		t.Fatal(err)
	}
	ts, s := newGame(t, GameOpts{Record: rec, Demo: true})
	if !onScreen(ts, "Recording") || !onScreen(ts, "The bot plays") {
		t.Error("the page does not say that it records and that the bot plays")
	}

	most := 0
	for i := 0; s.world.state == Playing; i++ {
		if i > 60*120 {
			t.Fatalf("the bot did not finish in two minutes: health %d, kills %d", s.world.player.hp, s.world.quest.kills)
		}
		ts.Pump(frame)
		most = max(most, rec.Tree().Len())
	}
	pumpFrames(ts, 2)
	if s.world.state != Won || !onScreen(ts, "You escaped!") || !onScreen(ts, "The door is open") {
		t.Fatalf("the game ended %v", s.world.state)
	}
	// Three orcs grow about 15 leaves a step, and the tree is written out every 60 steps.
	if most > 60*20 {
		t.Errorf("the tree held up to %d leaves: it is not written out every second", most)
	}
	if err := rec.Close(); err != nil {
		t.Fatal(err)
	}
	if got := rec.Tree().Len(); got != 0 {
		t.Errorf("the tree holds %d leaves after the recording closed", got)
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
		case "Died", "Advanced", "Completed", "Unlocking", "Opened", "Escaped":
			story = append(story, l.Tag)
		}
	}
	want := []string{"Died", "Advanced", "Died", "Advanced", "Died", "Completed", "Unlocking", "Opened", "Escaped"}
	if !slices.Equal(story, want) {
		t.Errorf("the story of the recording:\n  got  %v\n  want %v", story, want)
	}
	if !recorded.HasRoute("World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill->Door.onQuestCompleted->Door.update.Opened") {
		t.Errorf("the recording does not say why the door opened:\n%s", recorded.Only("Door"))
	}
}

func TestEnterPlaysAgain(t *testing.T) {
	tree := destiny.NewTree()
	ts, s := newGame(t, GameOpts{Fate: tree, Level: oneOrc})
	s.world.player.hp = orcDamage
	putPlayer(s.world, s.world.orcs[0], orcReach-0.2)
	pumpFrames(ts, 3)
	if s.world.state != Lost || !onScreen(ts, "You died") {
		t.Fatalf("the game is %v", s.world.state)
	}

	ts.SendKeyEvent(services.LogicalKeyboardKeyEnter)
	pumpFrames(ts, 2)

	if s.world.state != Playing || onScreen(ts, "You died") || !onScreen(ts, "Health 100") {
		t.Errorf("after Enter the game is %v", s.world.state)
	}
}

func TestALevelThatCannotBePlayedShowsWhy(t *testing.T) {
	ts, _ := newGame(t, GameOpts{Level: "####\n#..#\n#D##"})

	if !onScreen(ts, "The game could not start: the level has no player") {
		t.Error("the page does not say why the game did not start")
	}
}
