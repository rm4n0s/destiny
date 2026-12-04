package main

import (
	"bytes"
	"encoding/json"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/rm4n0s/destiny"
	"github.com/rm4n0s/errors"
	"github.com/rm4n0s/glutter/vecmath"
)

// oneOrc is a level with one orc, far from the player: the quest is to kill it.
const oneOrc = `
###########
#....o....#
#.........#
#.........#
#.........#
#.........#
#.........#
#....p....#
#####D#####
`

func newWorld(t *testing.T, text string) (*World, *destiny.Tree) {
	t.Helper()
	return newWorldSeed(t, text, 1)
}

func newWorldSeed(t *testing.T, text string, seed uint64) (*World, *destiny.Tree) {
	t.Helper()
	tree := destiny.NewTree()
	w, err := NewWorld(text, tree, seed)
	if err != nil {
		t.Fatal(err)
	}
	return w, tree
}

// seedFor finds a seed with which the first orc that dies drops a potion (rare) or gold.
func seedFor(rare bool) uint64 {
	for seed := uint64(1); ; seed++ {
		if (rand.New(rand.NewPCG(seed, seed)).IntN(4) == 0) == rare {
			return seed
		}
	}
}

// wantRoutes checks the shape of a tree: these routes, in this order, and no others.
func wantRoutes(t *testing.T, tree *destiny.Tree, want ...string) {
	t.Helper()
	if got := tree.Routes(); !slices.Equal(got, want) {
		t.Errorf("routes:\n  got  %q\n  want %q\ntree:\n%s", got, want, tree)
	}
}

// putPlayer puts the player at a distance in front of an orc (towards +z).
func putPlayer(w *World, o *Orc, dist float64) {
	w.player.pos = o.pos.Add(vecmath.Vec3{Z: dist})
}

func steps(w *World, n int, in Input) {
	for range n {
		w.Step(in)
	}
}

func TestASwingThatKillsStartsAChain(t *testing.T) {
	w, tree := newWorldSeed(t, levelOne, seedFor(false)) // three orcs
	orc := w.orcs[0]
	orc.hp = swordDamage // one swing kills it
	putPlayer(w, orc, 1.5)

	w.Step(Input{Attack: true})

	// Everything that the swing caused, and nothing else.
	wantRoutes(t, tree.Only("Player.swingSword"),
		"World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged",
		"World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die.Died",
		"World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Loot.drop.CommonDrop",
		"World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill.Advanced",
	)
	advanced := tree.Find("Quest.onKill.Advanced")[0]
	if advanced.Metadata["kills"] != 1 || advanced.Metadata["need"] != 3 {
		t.Errorf("the quest: %v", advanced.Metadata)
	}
	if orc.alive || w.quest.kills != 1 || len(w.loot.items) != 1 {
		t.Errorf("alive %v, kills %d, items %d", orc.alive, w.quest.kills, len(w.loot.items))
	}
	// The dead orc does not think; the two others do.
	if got := len(tree.Find("Orc.think->Root->Idle.Succeeded")); got != 2 {
		t.Errorf("%d orcs stood idle, want 2\n%s", got, tree.Only("Orc.think"))
	}
}

func TestASwingAtNothingAndASwingTooSoon(t *testing.T) {
	w, tree := newWorld(t, oneOrc)

	w.Step(Input{Attack: true}) // the orc is far away
	w.Step(Input{Attack: true}) // the sword is not ready again

	wantRoutes(t, tree.Only("Player.swingSword"),
		"World.Step->Player.act->Player.swingSword.Missed",
		"World.Step->Player.act->Player.swingSword.NotReady",
	)
	if wait := tree.Find("NotReady")[0].Metadata["wait"]; wait != swordCooldown-1 {
		t.Errorf("the sword is ready in %v steps, want %d", wait, swordCooldown-1)
	}
}

func TestTheMindOfAnOrc(t *testing.T) {
	const root = "World.Step->Orc.think->Root->"
	for _, c := range []struct {
		name   string
		hp     int
		dist   float64
		routes []string
	}{
		{"far away it stands", orcHealth, orcSight + 1, []string{
			root + "Flee->IsHurt.Failed",
			root + "Fight->PlayerInReach.Failed",
			root + "Chase->SeesPlayer.Failed",
			root + "Idle.Succeeded",
		}},
		{"in sight it comes nearer", orcHealth, orcSight - 1, []string{
			root + "Flee->IsHurt.Failed",
			root + "Fight->PlayerInReach.Failed",
			root + "Chase->SeesPlayer.Succeeded",
			root + "Chase->Approach.Succeeded",
		}},
		{"in reach it strikes", orcHealth, orcReach - 0.2, []string{
			root + "Flee->IsHurt.Failed",
			root + "Fight->PlayerInReach.Succeeded",
			root + "Fight->Strike->Orc.strike->Player.hurt.Damaged",
			root + "Fight->Strike.Succeeded",
		}},
		{"hurt it flees, even in reach", orcHurtBelow - 1, orcReach - 0.2, []string{
			root + "Flee->IsHurt.Succeeded",
			root + "Flee->RunAway.Succeeded",
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, tree := newWorld(t, oneOrc)
			orc := w.orcs[0]
			orc.hp = c.hp
			putPlayer(w, orc, c.dist)

			w.Step(Input{})

			// The whole tree of the step: the orc did this and nothing else.
			wantRoutes(t, tree, c.routes...)
		})
	}
}

func TestAnOrcStrikesOnlyNowAndThen(t *testing.T) {
	w, tree := newWorld(t, oneOrc)
	putPlayer(w, w.orcs[0], orcReach-0.2)

	steps(w, orcCooldown+1, Input{})

	strikes := tree.Find("Fight->Strike.Succeeded")
	if len(strikes) != 2 || strikes[0].Tick != 0 || strikes[1].Tick != orcCooldown {
		t.Fatalf("%d strikes\n%s", len(strikes), tree)
	}
	if got := len(tree.Find("Fight->Strike.Failed")); got != orcCooldown-1 {
		t.Errorf("the orc was not ready %d times, want %d", got, orcCooldown-1)
	}
	if w.player.hp != playerHealth-2*orcDamage {
		t.Errorf("the player has %d health", w.player.hp)
	}
}

func TestAnOrcThatDoesNotSeeThePlayerDoesNothingElse(t *testing.T) {
	w, tree := newWorld(t, oneOrc) // the orc is 12 m from the player

	steps(w, 120, Input{})

	// Two seconds of the game, and the tree has these four routes only: no chase, no strike, no damage.
	wantRoutes(t, tree,
		"World.Step->Orc.think->Root->Flee->IsHurt.Failed",
		"World.Step->Orc.think->Root->Fight->PlayerInReach.Failed",
		"World.Step->Orc.think->Root->Chase->SeesPlayer.Failed",
		"World.Step->Orc.think->Root->Idle.Succeeded",
	)
	if got := tree.Len(); got != 4*120 {
		t.Errorf("%d leaves, want %d", got, 4*120)
	}
}

func TestEveryOrcThinksInEveryStep(t *testing.T) {
	w, tree := newWorld(t, levelOne)
	w.player.pos = vecmath.Vec3{X: w.level.maxX - 1, Z: w.level.maxZ - 1} // a corner that no orc sees

	steps(w, 10, Input{})

	idle := tree.Find("Orc.think->Root->Idle.Succeeded")
	if len(idle) != 3*10 {
		t.Fatalf("%d idle orcs, want 30", len(idle))
	}
	// Which orc it was is in the metadata, not in the route.
	seen := map[any]int{}
	for _, l := range idle {
		seen[l.Metadata["orc"]]++
	}
	if len(seen) != 3 || seen[1] != 10 || seen[2] != 10 || seen[3] != 10 {
		t.Errorf("the orcs that stood idle: %v", seen)
	}
}

func TestTheLastKillOpensTheDoorAMomentLater(t *testing.T) {
	w, tree := newWorld(t, oneOrc)
	orc := w.orcs[0]
	orc.hp = swordDamage
	putPlayer(w, orc, 1.5)

	w.Step(Input{Attack: true}) // the kill
	steps(w, doorDelay+5, Input{})

	const kill = "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill"
	wantRoutes(t, tree.Only("Quest.onKill"),
		kill+".Completed",
		// The door heard of it in the next step, and opened a second after: both routes start at the kill that caused them.
		kill+"->Door.onQuestCompleted.Unlocking",
		kill+"->Door.onQuestCompleted->Door.update.Opened",
	)
	completed, unlocking, opened := tree.Find("Completed")[0], tree.Find("Unlocking")[0], tree.Find("Door.update.Opened")[0]
	if unlocking.Tick != completed.Tick+1 {
		t.Errorf("the door heard of the quest in step %d, the quest ended in step %d", unlocking.Tick, completed.Tick)
	}
	if opened.Tick != completed.Tick+doorDelay {
		t.Errorf("the door opened %d steps after the quest, want %d", opened.Tick-completed.Tick, doorDelay)
	}
	if w.door.state != doorOpen {
		t.Errorf("the door is %v", w.door.state)
	}
}

func TestTheDoorStaysShutWhileAnOrcLives(t *testing.T) {
	w, tree := newWorld(t, levelOne)
	orc := w.orcs[0]
	orc.hp = swordDamage
	putPlayer(w, orc, 1.5)

	w.Step(Input{Attack: true})
	steps(w, 2*doorDelay, Input{})

	if tree.HasRoute("Door") || w.door.state != doorLocked {
		t.Errorf("the door moved after one kill of three:\n%s", tree.Only("Door"))
	}
	// A wrong name would make the check above pass for the wrong reason: the names it relies on do exist.
	if !tree.HasRoute("Quest.onKill.Advanced") {
		t.Error("the kill is not in the tree")
	}
}

func TestWalkingOverWhatAnOrcDropped(t *testing.T) {
	for _, c := range []struct {
		name            string
		rare            bool
		dropped, picked string
		gold, hp        int
	}{
		{"gold", false, "CommonDrop", "PickedUp", 1, 50},
		{"a potion", true, "RareDrop", "Healed", 0, 50 + healAmount},
	} {
		t.Run(c.name, func(t *testing.T) {
			w, tree := newWorldSeed(t, oneOrc, seedFor(c.rare))
			orc := w.orcs[0]
			orc.hp = swordDamage
			w.player.hp = 50
			putPlayer(w, orc, 1.5)
			w.Step(Input{Attack: true})

			steps(w, 20, Input{Move: vecmath.Vec3{Z: -1}}) // walk to where the orc stood

			wantRoutes(t, tree.Only("Loot.drop"), "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Loot.drop."+c.dropped)
			wantRoutes(t, tree.Only("Player.pickUp"), "World.Step->Player.act->Player.pickUp."+c.picked)
			if w.player.gold != c.gold || w.player.hp != c.hp {
				t.Errorf("the player has %d gold and %d health, want %d and %d", w.player.gold, w.player.hp, c.gold, c.hp)
			}
		})
	}
}

func TestAnOrcKillsAWeakPlayer(t *testing.T) {
	w, tree := newWorld(t, oneOrc)
	w.player.hp = orcDamage
	putPlayer(w, w.orcs[0], orcReach-0.2)

	steps(w, 5, Input{})

	const strike = "World.Step->Orc.think->Root->Fight->Strike->Orc.strike->Player.hurt"
	wantRoutes(t, tree.Only("Player.hurt"), strike+".Damaged", strike+".Died")
	if w.state != Lost {
		t.Errorf("the game is %v, want lost", w.state)
	}
	// Nothing grows after the end.
	if last := tree.Leaves()[tree.Len()-1]; last.Tick != 0 {
		t.Errorf("a leaf grew in step %d, after the player died", last.Tick)
	}
}

// play runs the bot until the game ends, and fails the test when it does not.
func play(t *testing.T, w *World, eachSecond func()) {
	t.Helper()
	for w.state == Playing {
		if w.steps > 60*120 {
			t.Fatalf("the game did not end in two minutes; health %d, kills %d", w.player.hp, w.quest.kills)
		}
		w.Step(bot(w))
		if w.steps%60 == 0 && eachSecond != nil {
			eachSecond()
		}
	}
}

func TestAWholeGame(t *testing.T) {
	w, tree := newWorld(t, levelOne)

	play(t, w, nil)

	if w.state != Won {
		t.Fatalf("the game ended %v with %d health", w.state, w.player.hp)
	}
	// The story of the game, in the order it happened.
	var story []string
	for _, l := range tree.Leaves() {
		switch l.Tag {
		case "Died", "Advanced", "Completed", "Unlocking", "Opened", "Escaped":
			story = append(story, l.Tag)
		}
	}
	want := []string{"Died", "Advanced", "Died", "Advanced", "Died", "Completed", "Unlocking", "Opened", "Escaped"}
	if !slices.Equal(story, want) {
		t.Errorf("the story:\n  got  %v\n  want %v", story, want)
	}
	// An orc that was hit once ran away, so the bot had to chase it.
	for _, route := range []string{
		"World.Step->Orc.think->Root->Flee->RunAway.Succeeded",
		"World.Step->Orc.think->Root->Chase->Approach.Succeeded",
		"World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged",
		"World.Step->World.checkEnd.Escaped",
	} {
		if !tree.HasRoute(route) {
			t.Errorf("the game did not take the path %s", route)
		}
	}
	t.Logf("%d leaves in %d steps on %d routes\n%s", tree.Len(), w.steps, len(tree.Routes()), tree)
}

// replay plays a take of a recording again, up to a tick of it, with nothing but what the tape holds: no bot decides anything.
func replay(t *testing.T, k *destiny.Take, until int) (*World, *destiny.Tree) {
	t.Helper()
	var begin Begin
	if ok, err := k.ReadStart(&begin); !ok || err != nil {
		t.Fatalf("the take has no start: %v, %v", ok, err)
	}
	w, tree := newWorldSeed(t, begin.Level, begin.Seed)
	for tick := k.First; tick < until; tick++ {
		var in Input
		if ok, err := k.ReadInput(tick, &in); !ok || err != nil {
			t.Fatalf("tick %d has no input: %v, %v", tick, ok, err)
		}
		w.Step(in)
	}
	return w, tree
}

func TestTheTapeOfAGameBringsBackAnyMomentOfIt(t *testing.T) {
	// The game at the player's: the bot plays, and the tree is written out every second.
	played, tree := newWorldSeed(t, levelOne, 5)
	var file bytes.Buffer
	dump := func() {
		if err := tree.Dump(&file); err != nil {
			t.Fatal(err)
		}
	}
	play(t, played, dump)
	dump()
	size := file.Len()

	// The test, later, has only the file.
	rec, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	takes := rec.Takes()
	if len(takes) != 1 || takes[0].Last != played.steps-1 {
		t.Fatalf("%d takes; the first ends in tick %d of %d steps", len(takes), takes[0].Last, played.steps)
	}
	k := takes[0]

	// The whole game again: the same end, by the same paths in the same ticks.
	again, whole := replay(t, k, k.Last+1)
	if again.state != played.state || again.steps != played.steps || again.player.pos != played.player.pos || again.player.hp != played.player.hp {
		t.Errorf("the replay ended %v after %d steps at %v; the game %v after %d at %v",
			again.state, again.steps, again.player.pos, played.state, played.steps, played.player.pos)
	}
	if d := k.Diverged(whole); d != nil {
		t.Errorf("the replay left the recording in tick %d: missing %v, extra %v", d.Tick, d.Missing, d.Extra)
	}

	// A second before the last orc died: it lives, the quest is not done, the door is shut.
	died := rec.Find("Orc.die.Died")
	last := died[len(died)-1]
	before, _ := replay(t, rec.TakeAt(last.Tick), last.Tick-60)
	alive := 0
	for _, o := range before.orcs {
		if o.alive {
			alive++
		}
	}
	if alive != 1 || before.quest.kills != len(died)-1 || before.door.state == doorOpen || before.state != Playing {
		t.Errorf("a second before: %d orcs alive, %d kills, door %v, %v", alive, before.quest.kills, before.door.state, before.state)
	}

	// From there a test can do something else than the player did: stand still, and the orc lives on.
	for range 60 {
		before.Step(Input{})
	}
	if before.quest.kills != len(died)-1 {
		t.Errorf("the orc died although nobody swung: %d kills", before.quest.kills)
	}
	t.Logf("%d steps, %d leaves, %d bytes on disk", played.steps, rec.Len(), size)
}

// What section 5.4 of destiny's AI_GUIDE.md says to do with a bot: record its games, count what happened in them, and go back into
// one of them with nothing but its file.
func TestGamesOfTheBotAreRecordedCountedAndPlayedAgain(t *testing.T) {
	total := map[string]int{} // over all the games
	var files [][]byte
	var ends []*World
	for seed := uint64(1); seed <= 5; seed++ {
		w, tree := newWorldSeed(t, levelOne, seed)
		var file bytes.Buffer
		dump := func() {
			if err := tree.Dump(&file); err != nil {
				t.Fatal(err)
			}
		}
		play(t, w, dump) // the bot plays; the tree is written out every second
		dump()
		rec, err := destiny.Load(bytes.NewReader(file.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		for tag, n := range rec.TagCounts() {
			total[tag] += n
		}
		files, ends = append(files, file.Bytes()), append(ends, w)
	}

	// What the counts of five games say: every orc died and every game was won, an orc was hit twice for each that died, and both
	// kinds of loot dropped.
	if total["Died"] != 15 || total["Escaped"] != 5 || total["Damaged"] != 2*total["Died"] || total["CommonDrop"] == 0 || total["RareDrop"] == 0 {
		t.Errorf("five games of the bot: %v", total)
	}

	// Any of the games again, from its file alone: no bot decides anything, so it is the same game after the bot was changed.
	for i, file := range files {
		rec, err := destiny.Load(bytes.NewReader(file))
		if err != nil {
			t.Fatal(err)
		}
		k := rec.Takes()[0]
		again, tree := replay(t, k, k.Last+1)
		if d := k.Diverged(tree); d != nil {
			t.Fatalf("game %d left its recording in tick %d: missing %v, extra %v", i, d.Tick, d.Missing, d.Extra)
		}
		if again.steps != ends[i].steps || again.state != ends[i].state || again.player.pos != ends[i].player.pos {
			t.Errorf("game %d ended %v after %d steps, its replay %v after %d", i, ends[i].state, ends[i].steps, again.state, again.steps)
		}
		// The bot holds its stick still for a few steps at a time, so the tape has far fewer entries than the game has steps.
		entries := 0
		for _, line := range bytes.Split(bytes.TrimSpace(file), []byte("\n")) {
			var tj destiny.TreeJson
			if err := json.Unmarshal(line, &tj); err != nil {
				t.Fatal(err)
			}
			entries += len(tj.Inputs)
		}
		if entries > ends[i].steps/2 {
			t.Errorf("game %d: %d entries on the tape for %d steps", i, entries, ends[i].steps)
		}
	}
}

func TestTheTreeDoesNotChangeTheGame(t *testing.T) {
	recorded, _ := newWorld(t, levelOne)
	plain, err := NewWorld(levelOne, nil, 1) // no tree at all
	if err != nil {
		t.Fatal(err)
	}

	play(t, recorded, nil)
	play(t, plain, nil)

	if recorded.steps != plain.steps || recorded.state != plain.state || recorded.player.hp != plain.player.hp || recorded.player.pos != plain.player.pos {
		t.Errorf("with a tree: %d steps, state %v, health %d; without: %d steps, state %v, health %d",
			recorded.steps, recorded.state, recorded.player.hp, plain.steps, plain.state, plain.player.hp)
	}
}

func TestARecordedGameIsPlayedAgain(t *testing.T) {
	// The game that runs at the player's: it writes its tree out every second and keeps almost nothing.
	w, tree := newWorld(t, levelOne)
	var file bytes.Buffer
	most := 0
	play(t, w, func() {
		most = max(most, tree.Len())
		if err := tree.Dump(&file); err != nil {
			t.Fatal(err)
		}
	})
	if err := tree.Dump(&file); err != nil {
		t.Fatal(err)
	}
	if tree.Len() != 0 || most > 60*3*8 {
		t.Errorf("the tree holds %d leaves after the last dump, and held up to %d", tree.Len(), most)
	}

	// The test that reads the file later and plays the same game.
	recorded, err := destiny.Load(&file)
	if err != nil {
		t.Fatal(err)
	}
	again, replay := newWorld(t, levelOne)
	play(t, again, nil)

	if !slices.Equal(replay.Routes(), recorded.Routes()) {
		t.Errorf("the game took other paths than the recorded one:\n%s\nrecorded:\n%s", replay, recorded)
	}
	if replay.Len() != recorded.Len() {
		t.Errorf("%d leaves, the recording has %d", replay.Len(), recorded.Len())
	}
	escaped := recorded.Find("World.checkEnd.Escaped")
	if len(escaped) != 1 || escaped[0].Tick != again.steps-1 || escaped[0].Metadata["steps"] != float64(again.steps-1) {
		t.Errorf("the recording ends with %d escapes", len(escaped))
	}
}

func TestALevelThatCannotBePlayed(t *testing.T) {
	for name, c := range map[string]struct{ text, tag string }{
		"empty":         {"", TagLevelEmpty},
		"ragged":        {"####\n#p.\n#D##", TagLevelRagged},
		"unknown tile":  {"####\n#p?#\n#D##", TagLevelUnknownTile},
		"no player":     {"####\n#..#\n#D##", TagLevelNoPlayer},
		"two players":   {"####\n#pp#\n#D##", TagLevelTwoPlayers},
		"no door":       {"####\n#p.#\n####", TagLevelNoDoor},
		"too many door": {"####\n#p.#\n#DD#", TagLevelNoDoor},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := NewWorld(c.text, nil, 1)

			e, ok := errors.FromError(err)
			if !ok {
				t.Fatalf("NewWorld returned %T (%v), want an *errors.Error", err, err)
			}
			if !e.HasRoute("NewWorld->parseLevel." + c.tag) {
				t.Errorf("the error took the path %s, want NewWorld->parseLevel.%s", e.Route(), c.tag)
			}
		})
	}
	_, err := NewWorld("####\n#p?#\n#D##", nil, 1)
	if e, _ := errors.FromError(err); e.Metadata["tile"] != "?" || e.Metadata["row"] != 1 || e.Metadata["col"] != 2 {
		t.Errorf("the metadata of the unknown tile: %v", e.Metadata)
	}
}
