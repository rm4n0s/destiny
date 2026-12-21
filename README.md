# destiny

## Why

[github.com/rm4n0s/errors](https://github.com/rm4n0s/errors) lets a test check that an error happened along a specific execution path. This package does the same for things that are not errors.

A game has few errors but many outcomes: an enemy fled, a chest dropped a rare item, a quest advanced, a door opened. Each one is reached through a chain of decisions in the code. `destiny` records those outcomes together with the path that led to each one. One run grows many of them, and because their paths share their beginnings, together they form a tree:

```
World.Step
├── Orc.think
│   └── Root
│       ├── Flee
│       │   └── IsHurt
│       │       └── [Failed] x421
│       └── Chase
│           └── Approach
│               └── [Succeeded] x132
└── Player.act
    └── Player.swingSword
        └── Orc.hurt
            ├── [Damaged] x6
            └── Orc.die
                ├── [Died] x3
                └── Quest.onKill
                    ├── [Advanced] x2
                    ├── [Completed] kills=3
                    └── Door.onQuestCompleted
                        └── Door.update
                            └── [Opened]
```

The tree is then asked what happened, how often, by which cause, and what came of it. Its best use is to watch whole games: bots play, and the counts show what no test asked about. A test can also ask whether the tree grew a given path.

## Usage

> AI coding assistants: read [AI_GUIDE.md](AI_GUIDE.md) before using this package.

```
go get github.com/rm4n0s/destiny
```

### Grow a leaf where something happens

```go
func (w *World) Step(in Input) {
    fate := w.fate.Here() // routes start here, whoever calls Step
    w.player.act(fate, w, in)
    for _, o := range w.orcs {
        o.think(fate, w)
    }
    w.fate.Tick() // the end of a frame
}

func (o *Orc) hurt(fate *destiny.Tree, w *World, damage int) {
    o.hp -= damage
    fate.Grow("Damaged", "orc", o.id, "hp", o.hp)
    if o.hp <= 0 {
        o.die(fate, w)
    }
}
```

`Grow` takes a tag and key-value pairs. It remembers the call stack of the line it is on. The tree is passed down as an argument, like a `context.Context`.

### Test which paths a game took

```go
func TestASwingThatKillsStartsAChain(t *testing.T) {
    tree := destiny.NewTree()
    w, _ := NewWorld(levelOne, tree, seed)
    w.orcs[0].hp = swordDamage
    putPlayer(w, w.orcs[0], 1.5)

    w.Step(Input{Attack: true})

    // One path:
    if !tree.HasRoute("Player.swingSword->Orc.hurt->Orc.die->Quest.onKill.Advanced") {
        t.Errorf("unexpected tree:\n%s", tree)
    }
    // Or everything the swing caused, and nothing else:
    missing, extra := tree.Only("Player.swingSword").Ends(
        "Player.swingSword->Orc.hurt.Damaged",
        "Orc.hurt->Orc.die.Died",
        "Orc.die->Loot.drop.CommonDrop",
        "Orc.die->Quest.onKill.Advanced",
    )
    if len(missing)+len(extra) > 0 {
        t.Errorf("missing %q, extra %q", missing, extra)
    }
}
```

A route is the functions from the root of the tree to the leaf, joined by `->`, then `.` and the tag. `HasRoute` accepts a part of a route, as long as it does not cut a name in two. `Ends` compares the ends of the routes with those that are expected: it returns the ends that no route has and the routes that have none of them, and does not mind what stands above an end. `Routes` lists each different whole route once, in the order it first grew. `Only(route)` and `During(firstTick, lastTick)` give a part of the tree; `Find(route)` gives the leaves, with their metadata and the tick they grew in.

Test every route: the whole route, every value in the metadata of its leaf, and the state of the game afterwards. The [guide](AI_GUIDE.md) has a ledger for the test package that fails the run when a route grew that no test asserted. Tests that name whole routes fail when code is moved, although the game is as before; they are then updated.

### Event route coverage

Run the following from a module that uses this version of Destiny. The command runs Go tests with the
`destiny_routes` build tag. It never launches your application's `main`.

```sh
go run github.com/rm4n0s/destiny/cmd/destiny routes ./...
go run github.com/rm4n0s/destiny/cmd/destiny routes -missing -check ./...
go run github.com/rm4n0s/destiny/cmd/destiny routes -json ./... > routes.json
```

Try both reports in this checkout.

```sh
go run ./cmd/destiny routes ./internal/routes/testdata/game
go run ./cmd/destiny routes -check ./internal/routes/testdata/covered
```

The [first suite](internal/routes/testdata/game/main_test.go) passes. These excerpts show where it needs more checks. The command also lists the tests that can reach each site.

```text
  not run  Round.Step.Lost  internal/routes/testdata/game/rules/rules.go:14
  ran      play->release.Released  internal/routes/testdata/game/main.go:19
  checked  release.Released  internal/routes/testdata/game/main.go:19
```

Exercise the losing case. In the test of `play`, ask for `play->release.Released` on its live tree before dumping it.
Checking `release.Released` in a separate test only covers the direct call. The [second suite](internal/routes/testdata/covered/main_test.go)
checks every discovered route from tests and `main`.

A **checked** route has a successful exact `HasRoute`, `Find` or `Only` query from a test file on a live leaf.
Verify the answer, metadata and state in the test. The inventory follows direct calls and finite function values in the active build. For a finite tag dispatcher, the report also checks each correlated source call against exact live caller evidence.
Dynamic dispatch, carried handles and recursion can leave gaps or produce extra candidate paths. Review the
observed routes too. See [AI_GUIDE.md](AI_GUIDE.md#check-every-event-route-from-tests-and-main) for the limits.

`-check` fails on an empty report, unchecked routes or inventory gaps. `-missing` filters rows only. `-limit N` bounds function visits
per entry point (default 10,000). Test diagnostics go to stderr. A failing suite aborts the report.

### Name the parts that the call stack cannot tell apart

A scene graph or a behaviour tree is walked by one function that calls itself, so every route would read `run->run->run`. `Branch` gives the calling function a name in the routes below it:

```go
func run(fate *destiny.Tree, n *node, o *Orc, w *World) bool {
    fate = fate.Branch(n.name)
    // ... run the children with fate ...
    fate.Grow("Succeeded", "orc", o.id)
}
// World.Step->Orc.think->Root->Fight->Strike.Succeeded
```

The same works for the states of a state machine: `fate.Branch(w.phase.String())`.

Every function between the frame function and `Grow` is in the route, also one that only organizes code. Moving code into a new function changes the routes below it, and the tests that name those routes are updated. (`Inline`, which left a function out in v0.2.0 and v0.3.0, was removed in v0.4.0.)

### Count what happened

`Counts` says how often a leaf grew along each route, `TagCounts` how often each tag grew:

```go
rec.TagCounts()                        // map[Damaged:6 Died:3 Escaped:1 Opened:1 ...]
rec.Only("Orc.think").Counts()         // by route: what the orcs decided, and how often
```

Counted over the games of a bot, they find what no assertion asks about: a door that was opened and closed three hundred times in games that all ended well.

### Ask why

A count says what happened too often. The metadata and the order of the leaves say why. Filters cut a tree to a part, and they combine:

```go
rec.Only("Elephant.startle.Startled").CountsBy("by") // map[ostrich:79 tiger:86]: who startled them
rec.Where("animal", 8).Leaves()                      // everything that tiger 8 did and that was done to it, in order
rec.Tagged("Latched", "Unlatched", "Escaped")        // the story of the gates
rec.Around("Fence.smash.Broken", 60, 0)              // the second before each fence broke
rec.Without("Idle").Last(20)                         // how the game ended
rec.Filter(func(l *destiny.Leaf) bool { ... })       // anything else
```

`Where` compares values as JSON, so a recording answers as the game that wrote it did: `8` matches the `8.0` that a loaded tree holds.

### Ask what came of it, and what never happened

```go
all.SequelCounts("Spotted", "thief", "Caught", "LostSight") // map[Caught:412 :3]: whoever is spotted is caught
all.Sequels("Latched", "col", "Unlatched")                  // each gate that was shut: what opened it again, and after how many ticks
all.Never(sim.Tags...)                                      // [CoinThrown SwitchUsed]: what no game of the bots ever tried
```

`Sequels` pairs each leaf with the next one for the same value of a metadata key, within one game. `Never` takes the list of everything the game can grow. Both belong in a test of the bots' games, so that it fails by itself when an outcome never happens or always ends the same way. Let a clumsy bot play beside the good one: a bot that is never seen cannot show what happens to somebody who is.

### Know what the tree does not see

A tree holds what the code reported. A rule that nobody asked for grows no leaf: in one game thieves walked through pedestals, the spec said that only walls stop a body, and every test passed. So a body that is stopped grows a leaf too, in every frame in which it is stopped:

```go
fate.Grow("Blocked", "seat", k.seat, "by", "Fence", "col", 9, "row", 1, "x", k.pos.X, "y", k.pos.Y)

all.Tagged("Blocked").CountsBy("by") // what stopped a body, and for how many frames: by fences, walls, water
```

A test of the bots' games then fails when a solid thing never stopped anybody, and another fails when a thing is drawn standing on the floor and is neither solid nor listed as walked through, with the reason. The [guide](AI_GUIDE.md) has both (R13, 4.1).

### Carry a path to a goroutine, or to a later frame

A goroutine's stack does not contain the function that started it, and an event that is handled later does not contain the function that sent it. `Fork` keeps the path:

```go
go p.search(fate.Fork(), grid)                     // a goroutine: Fork runs in the parent

w.events = append(w.events, event{fate: fate.Fork()}) // an event: handled in a later step

func (d *Door) onQuestCompleted(e event) {
    e.fate.Here().Grow("Unlocking")
}
// World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill->Door.onQuestCompleted.Unlocking
```

The route of the door says what caused it, even though it opened in another frame.

### Record a real game without running out of memory

A nil `*destiny.Tree` does nothing, so a game that does not record leaves its tree nil. A game that records writes its tree out from time to time:

```go
if w.steps%60 == 0 {
    if err := tree.Dump(file); err != nil { // one line of JSON; the tree forgets what it wrote
        slog.Error("the tree was not written", "err", err)
    }
}
```

`destiny.Load(file)` reads the file back into a tree, which a test queries like any other. A tree also logs itself through `log/slog`, and `ToJson`/`FromJson` turn it into JSON and back.

### Go back to any moment of a recording

A recording says what happened, not what the player did. A game with deterministic rules also puts what it was given on the **tape**: how it started, and the input of every tick.

```go
fate.Start(Begin{Level: level, Seed: seed}) // where the world is made

func (w *World) Step(in Input) {
    fate := w.fate.Here()
    fate.Input(in) // once a tick, before the rules
    // ...
}
```

`Dump` writes the tape with the leaves. A test that has only the file plays the game again, and stops where it wants:

```go
rec, _ := destiny.Load(file)
died := rec.Find("Orc.die.Died")[0]
take := rec.TakeAt(died.Tick)

var begin Begin
take.ReadStart(&begin)
w, tree := newWorld(begin.Level, begin.Seed)
for tick := take.First; tick < died.Tick-60; tick++ { // to a second before the orc died
    var in Input
    take.ReadInput(tick, &in)
    w.Step(in)
}
if d := take.Diverged(tree); d != nil {
    t.Fatalf("the replay left the recording in tick %d: %v %v", d.Tick, d.Missing, d.Extra)
}
```

A session in which somebody met a bug becomes a test case. `Diverged` is the check that the replay is that session: the same routes, in the same ticks. It works for rules that are deterministic, and for as long as they do not change: a tape reproduces a bug in the code that recorded it.

### Read a recording without writing code

```
go run github.com/rm4n0s/destiny/cmd/destiny session.destiny Orc.die             # every such leaf: tick, route, metadata
go run github.com/rm4n0s/destiny/cmd/destiny -counts session.destiny             # how often each route grew
go run github.com/rm4n0s/destiny/cmd/destiny -by weapon session.destiny Died     # what they died of, and how often
go run github.com/rm4n0s/destiny/cmd/destiny -where orc=3 session.destiny        # the story of orc 3
go run github.com/rm4n0s/destiny/cmd/destiny -around Died -before 60 session.destiny
go run github.com/rm4n0s/destiny/cmd/destiny -tags games/*.destiny               # how often each tag grew, in all the games
go run github.com/rm4n0s/destiny/cmd/destiny -from Spotted -same thief -to Caught -to LostSight games/*.destiny
go run github.com/rm4n0s/destiny/cmd/destiny -never CoinThrown,SwitchUsed games/*.destiny
```

It has a flag for each filter (`-where`, `-tag`, `-without`, `-during`, `-around` with `-before` and `-after`, `-first`, `-last`; `-h` lists them), reads a file that was packed with gzip, and reads the files of many games at once: the counts are then of all of them together.

The tick of a leaf is where a replay goes to.

### Print the tree

`fmt.Println(tree)` draws the tree shown at the top. A failing test should print it: `t.Errorf("unexpected tree:\n%s", tree)`.

## Cost

Measured on an AMD Ryzen 9 6900HX with Go 1.27 (`go test -bench .`):

| Call | Time | Memory |
|---|---|---|
| `Grow` without metadata, ten calls deep | 1.3 µs | 48 B, 1 allocation |
| `Grow` with one key-value pair | 1.5 µs | 392 B, 4 allocations |
| `Branch`, `Fork` or `Here` at a place the tree has seen | 0.3–0.7 µs | none |
| `Input` of two gamepads, once a tick | 1.2–1.4 µs | 190–380 B, 3 allocations |
| `Grow` on a nil tree | a nil check | none; 8 B when a number is passed as metadata |

`Here`, `Branch` and `Fork` walk the call stack whether a leaf grows afterwards or not: make a handle after the check that returns early, not for every tile in every frame.

A recording of the example game `crypt` takes 68 bytes a leaf on disk, and 85 bytes a tick for the tape of a player who moves all the time, or 26 when the direction is rounded to two decimals. gzip makes it 17 times smaller.

## Examples

[`examples`](examples) holds two small 3D games made with [Glutter](https://github.com/rm4n0s/glutter), in a module of their own so that this package depends on nothing but `rm4n0s/errors`:

- [`examples/crypt`](examples/crypt): a dungeon. A behaviour tree (`Branch`), a chain of consequences from one sword swing, an event that opens a door a second later (`Fork`), three orcs through the same code, recording and replay.
- [`examples/bastion`](examples/bastion): a tower defence. A state machine (`Branch`), path-finding on another goroutine (`Fork`), recording and replay.

Each has tests of its rules and tests of its real page on Glutter's test harness.

## More

[SPEC.md](SPEC.md) describes every rule in detail: where a route starts, how names are matched, what `Branch`, `Fork` and `Here` do to a path, the tape, and the format of a dump.
