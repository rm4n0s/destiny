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

A test then asks whether the tree grew a given path, or compares the whole shape of the tree with what it expects. That lets you design a game by writing down, for each situation, the paths it should take.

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
    want := []string{
        "World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged",
        "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die.Died",
        "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Loot.drop.CommonDrop",
        "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill.Advanced",
    }
    if got := tree.Only("Player.swingSword").Routes(); !slices.Equal(got, want) {
        t.Errorf("got %q", got)
    }
}
```

A route is the functions from the root of the tree to the leaf, joined by `->`, then `.` and the tag. `HasRoute` accepts a part of a route, as long as it does not cut a name in two. `Routes` lists each different route once, in the order it first grew, so comparing it checks both what happened and that nothing else did. `Only(route)` and `During(firstTick, lastTick)` give a part of the tree; `Find(route)` gives the leaves, with their metadata and the tick they grew in.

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

### Keep a helper out of the routes

Every function between the frame function and `Grow` is in the route. A function that only organizes code, and decides nothing, calls `Inline` so that the routes are what they were without it:

```go
func (w *World) play(fate *destiny.Tree, in Input) {
    fate = fate.Inline()
    w.player.act(fate, in)
}
// World.Step->Player.act..., not World.Step->World.play->Player.act...
```

Moving code into such a function then breaks no test. A function where a decision is made stays in the routes: that is what the tests are about.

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

### Print the tree

`fmt.Println(tree)` draws the tree shown at the top. A failing test should print it: `t.Errorf("unexpected tree:\n%s", tree)`.

## Cost

Measured on an AMD Ryzen 9 6900HX with Go 1.27 (`go test -bench .`):

| Call | Time | Memory |
|---|---|---|
| `Grow` without metadata, ten calls deep | 1.3 µs | 48 B, 1 allocation |
| `Grow` with one key-value pair | 1.5 µs | 392 B, 4 allocations |
| `Branch`, `Fork`, `Here` or `Inline` at a place the tree has seen | 0.3–0.7 µs | none |
| `Input` of two gamepads, once a tick | 1.2–1.4 µs | 190–380 B, 3 allocations |
| `Grow` on a nil tree | a nil check | none; 8 B when a number is passed as metadata |

A recording of the example game `crypt` takes 68 bytes a leaf on disk, and 85 bytes a tick for the tape of a player who moves all the time. gzip makes it 17 times smaller.

## Examples

[`examples`](examples) holds two small 3D games made with [Glutter](https://github.com/rm4n0s/glutter), in a module of their own so that this package depends on nothing but `rm4n0s/errors`:

- [`examples/crypt`](examples/crypt): a dungeon. A behaviour tree (`Branch`), a chain of consequences from one sword swing, an event that opens a door a second later (`Fork`), three orcs through the same code, recording and replay.
- [`examples/bastion`](examples/bastion): a tower defence. A state machine (`Branch`), path-finding on another goroutine (`Fork`), recording and replay.

Each has tests of its rules and tests of its real page on Glutter's test harness.

## More

[SPEC.md](SPEC.md) describes every rule in detail: where a route starts, how names are matched, what `Branch`, `Fork`, `Here` and `Inline` do to a path, the tape, and the format of a dump.
