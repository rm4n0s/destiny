# github.com/rm4n0s/destiny — Guide for AI coding assistants

Read this whole file before writing code that uses this package. Every rule below comes from a mistake that was made while
building the two games in [`examples`](examples) and three larger games after them, one of which was built a second time without
this package to compare.

This guide describes the working tree. The route coverage command needs a version of Destiny with the
`destiny_routes` build tag in the project under test. Releases through v0.6.2 predate the command.

## 1. Mental model

- A **leaf** is one outcome of the program: a **Tag** (a string such as `"LowHealth"`) plus metadata. It is not a log line.
  A tag names one thing that **happened**.
- `tree.Grow(tag, ...)` records the **call stack at the line where it is called**.
- A **route** is that stack as text, from the root of the tree to the leaf, then the tag:
  `World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged`.
- One run grows many leaves. Their routes share their beginnings, so together they are a **tree**.
- Tests assert **the path the tree grew, the values on its leaf, and the state of the game**. Reading the tree of
  whole games says what happened, how often, by which cause, and what came of it.
- A `*destiny.Tree` is a **handle**. `Here`, `Branch` and `Fork` return new handles that grow on the same tree but from a
  different place. Which handle you grow through decides the route.

So: **pass the tree down as an argument, and grow a leaf in the function where the outcome happens.**

### What to do with it: all of this

1. **Test every route.** Every route that the game can take has a test. The test asserts the **whole route**, **every
   value** in the metadata of its leaf, and **the state** of the game afterwards. A leaf carries the parameters that the
   decision was made from and its result (R7), so that a test can check them. Run `destiny routes -missing -check ./...` as described in section 4.3.
2. **Watch whole games.** Bots play, the tree counts, and the counts are tests too. Every route that a bot's game takes
   has a test of its own as well. Section 4.1.
3. **Ask why** when a count is odd. Section 4.2.

**Do not economize on tests.** The owner of this package wants every route, every parameter and every result tested,
and does not mind how much work that is. Write the test for the route that seems too small to matter. When code is
moved and routes change, many tests fail with no fault in the game: update them (R11). That work is accepted too.

**Make it mechanical.** Nobody tests everything unprompted: in every game built with this package, routes without a test
and counts that nobody had read lay there until somebody looked. So the test package keeps a **ledger** that fails the
whole run when a route grew that no test asserted (4.3), and the counts of the bots' games are tests that fail by
themselves (4.1).

### What the tree does not see

A tree holds what the code reported with `Grow`. A fault that grows no leaf is not in it, and a ledger that passes says
nothing about it. Three kinds were found, in games whose every route had a test:

- **A rule that nobody asked for.** In one game the thieves walked through the pedestals and the statues. The spec said
  that only walls stop a body, the code did what the spec said, and every test passed. No leaf was missing, because
  there was no rule that could grow one. It was found by playing.
- **State that is not an outcome.** Where a body may stand is state. A body that walks grows no leaf, so a body that
  walks through a fence grows none either. In another game only the players had a test that walks them into a fence;
  the animals and the visitors had none.
- **The picture against the rules.** A thing that is drawn as a solid thing, and that the rules let everybody walk
  through. A bot does not look at the picture, and a screenshot stands still.

So:

- a body that is stopped **grows a leaf** (R13), and the tree can then say what stops whom, and for how long;
- the bots' games compare **what stops a body with what the game draws** (4.1);
- the tests of the rules check **the state that no leaf holds**: after every step, nobody stands in what is solid (4.3).

## 2. Complete API

```go
import "github.com/rm4n0s/destiny"

// Making a tree
destiny.NewTree() *Tree                         // the root is the calling function
destiny.Load(r io.Reader) (*Tree, error)        // reads what Dump wrote; error tag TagLoadDecodeFailed
destiny.FromJson(tj TreeJson) *Tree             // rebuilds a logged tree

// Growing (all work on a nil *Tree and then do nothing)
(*Tree).Grow(tag string, metadata ...any)       // a leaf here; metadata = alternating key, value, key, value...
(*Tree).Here() *Tree                            // handle whose routes continue with the calling function alone (R2)
(*Tree).Branch(name string) *Tree               // handle in whose routes the calling function is called name (R5)
(*Tree).Fork() *Tree                            // handle that continues this path in a goroutine or later (R6)
(*Tree).Tick() int                              // ends a frame; returns the number of the frame that starts (R8)

// Reading (all read the whole tree, whichever handle they are called on)
(*Tree).HasRoute(route string) bool             // did any leaf grow along this route? a part of a route is enough
(*Tree).Routes() []string                       // each different route ONCE, in the order it first grew
(*Tree).Counts() map[string]int                 // how often a leaf grew along each route of Routes() (since v0.4.0)
(*Tree).TagCounts() map[string]int              // how often each tag grew, along whatever route (since v0.4.0)
(*Tree).CountsBy(key string) map[string]int     // how often each value stands under a metadata key (since v0.5.0)
(*Tree).Find(route string) []*Leaf              // the leaves along a route, in the order they grew

// Questions about whole games (since v0.6.0; section 4.1)
(*Tree).SequelCounts(from, same string, to ...string) map[string]int // what came of each leaf along from: how often each of to
                                                // came next, for the same value under the key same; "" = nothing came
(*Tree).Sequels(from, same string, to ...string) []Sequel            // the same, leaf by leaf
type Sequel struct { Leaf, Next *Leaf; To string }                   // Next is nil when nothing came; (Sequel).Ticks() int
(*Tree).Never(routes ...string) []string        // those of the routes (a tag is a route) along which no leaf grew
(*Tree).Ends(ends ...string) (missing, extra []string) // the ends that no route has, and the routes with none of the ends

// Filters: each returns a copy with a part of the leaves, and they combine (Without to Filter since v0.5.0)
(*Tree).Only(route string) *Tree                // the leaves along a route
(*Tree).Without(route string) *Tree             // the leaves NOT along a route
(*Tree).Tagged(tags ...string) *Tree            // the leaves with one of these tags, whatever their route
(*Tree).Where(key string, values ...any) *Tree  // the leaves with the key in their metadata, and one of the values under it
(*Tree).During(first, last int) *Tree           // the leaves of these ticks, both included
(*Tree).Around(route string, before, after int) *Tree // the leaves up to before ticks before a leaf of route, or after ticks after
(*Tree).First(n int) *Tree                      // the first n leaves
(*Tree).Last(n int) *Tree                       // the last n leaves
(*Tree).Filter(keep func(*Leaf) bool) *Tree     // the leaves that keep accepts

(*Tree).Leaves() []*Leaf                        // every leaf the tree holds, in the order they grew
(*Tree).Len() int                               // how many leaves the tree holds
(*Tree).String() string                         // the tree as a drawing; print it when a test fails

// Recording
(*Tree).Dump(w io.Writer) error                 // writes the leaves and the tape as one JSON line and FORGETS them; tags TagDumpWriteFailed,
                                                // TagDumpEncodeFailed, TagTapeEncodeFailed
(*Tree).ToJson() *TreeJson                      // the same data, without forgetting
(*Tree).LogValue() slog.Value                   // slog.LogValuer: keys Paths and Leaves, the fields of TreeJson

// The tape: what the game was given, for playing a session again (section 5; since v0.3.0)
(*Tree).Start(v any)                            // begins a take at the current tick; v = what the game starts from (level, seed)
(*Tree).Input(v any)                            // the input of the current tick; once a tick, before the rules run
(*Tree).Takes() []*Take                         // the takes the tree holds, as copies
(*Tree).TakeAt(tick int) *Take                  // the take a tick belongs to, e.g. TakeAt(leaf.Tick); nil when none
type Take struct { First, Last int }            // the first tick, and the last tick that has an input
(*Take).ReadStart(into any) (bool, error)       // like json.Unmarshal; false when there is none; tag TagTapeDecodeFailed
(*Take).ReadInput(tick int, into any) (bool, error)
(*Take).Diverged(replay *Tree) *Divergence      // nil when the replay took the same routes in the same ticks
type Divergence struct { Tick int; Missing, Extra []string }

// Leaf
type Leaf struct { Tag string; Metadata map[string]any; Tick int }
(*Leaf).Route() string
(*Leaf).HasRoute(route string) bool
(*Leaf).StackFrames() []StackFrame              // root first

type StackFrame struct { FuncName, StructName, PackageName string } // a Branch name has only FuncName
type TreeJson   struct { Paths []PathJson; Leaves []LeafJson; Starts []StartJson; Inputs []InputJson }
type PathJson   struct { Route string; StackFrames []StackFrame }
type LeafJson   struct { Tag string; Path int; Tick int; Metadata map[string]any }
```

Errors are `*errors.Error` of `github.com/rm4n0s/errors`. Follow that package's own AI_GUIDE.md for them.

A command reads a file that `Dump` wrote, without a line of code (since v0.4.0):

```
go run github.com/rm4n0s/destiny/cmd/destiny FILE... [ROUTE]           # every leaf: its tick, its route, its metadata
go run github.com/rm4n0s/destiny/cmd/destiny -counts FILE... [ROUTE]   # how often each route grew, the most frequent first
go run github.com/rm4n0s/destiny/cmd/destiny -tags FILE... [ROUTE]     # how often each tag grew (v0.6.0)
go run github.com/rm4n0s/destiny/cmd/destiny -by KEY FILE... [ROUTE]   # how often each value stands under a metadata key (v0.5.0)
go run github.com/rm4n0s/destiny/cmd/destiny -from ROUTE -to ROUTE -to ROUTE -same KEY FILE...   # what came of it (v0.6.0)
go run github.com/rm4n0s/destiny/cmd/destiny -never TAG,TAG,TAG FILE...  # which of these never grew (v0.6.0)
```

Since v0.6.0 it reads several files, the recordings of several games: each is read by itself and the counts are of all
of them together. The last argument is a ROUTE when no file has that name.

Since v0.5.0 FILE may be packed with gzip, and flags cut the recording first, in this order: `-around ROUTE` (with
`-before N` and `-after N` ticks), `ROUTE`, `-without ROUTE`, `-tag TAG`, `-where KEY=VALUE` or `-where KEY`, `-during N-M`,
`-first N`, `-last N`. `-without`, `-tag` and `-where` may be given several times. A VALUE is read as JSON when it is JSON
(`8`, `true`, `"8"`) and as a string otherwise (`tiger`).

```
destiny -where animal=8 -tag Escaped -tag Home -tag Asleep FILE     # where tiger 8 was, in order
destiny -by by FILE Elephant.startle.Startled                       # who startled the elephants
destiny -around Fence.smash.Broken -before 60 -without Idle FILE    # the second before each fence broke
destiny -tags games/*.destiny                                       # what a hundred games were made of
destiny -from Spotted -same thief -to Caught -to LostSight games/*.destiny   # is whoever is spotted caught?
destiny -never CoinThrown,SwitchUsed,CameraTripped games/*.destiny  # what the bots never tried
```

## 3. Rules

### R1. Pass the tree down as an argument. Do not reach for a stored tree below a `Here`, `Branch` or `Fork`.

The handle carries the names and the carried path. A function that grows through `w.fate` instead of the handle it was
given loses them.

```go
// WRONG: the leaf grows through the stored tree, so the names of the behaviour tree are lost.
// Route: World.Step->Orc.think->run->run->run->Orc.strike->Player.hurt.Damaged
func (p *Player) hurt(w *World, damage int) {
    w.fate.Grow("Damaged", "hp", p.hp)
}

// RIGHT: the handle comes down the call chain.
// Route: World.Step->Orc.think->Root->Fight->Strike->Orc.strike->Player.hurt.Damaged
func (p *Player) hurt(fate *destiny.Tree, w *World, damage int) {
    fate.Grow("Damaged", "hp", p.hp)
}
```

Keep the tree in one struct field (`w.fate`) and read that field in **one** place: the frame function (R2). Everything
below takes `fate *destiny.Tree` as its first parameter, like a `context.Context`.

### R2. Call `Here` at the top of the frame function, and grow through what it returns.

A game engine calls your frame function through many functions of its own. A test calls it directly. Without `Here` the
routes of the two differ, and a route of the real game starts with the engine's internals.

```go
func (w *World) Step(in Input) {
    fate := w.fate.Here() // every route now starts with World.Step, whoever called Step
    w.player.act(fate, w, in)
    ...
    w.fate.Tick()
}
```

`Here` keeps only the calling function and drops whatever else is on the stack above it. Use it once, in the function
that plays one frame. Do not sprinkle it further down: it would cut the functions in between out of the routes.

The other correct use is in the handler of an event (R6): `e.fate.Here()`.

### R3. A tag names an outcome. What differs per entity or per frame goes in the metadata.

```go
// WRONG: a different tag for every orc and every amount. The tree keeps every different path forever, tests cannot name
// the route, and the drawing has one line per orc.
fate.Grow(fmt.Sprintf("Orc%dDamagedTo%d", o.id, o.hp))

// RIGHT
fate.Grow("Damaged", "orc", o.id, "hp", o.hp)
```

- Tags are `PascalCase` and say what happened: `Damaged`, `Died`, `RareDrop`, `WaveStarted`, `TooPoor`.
- Tags and `Branch` names come from a **small, fixed set**. Never build them from an ID, a position, a counter or a time.
- Tags and `Branch` names must not contain `.` or `->`. Those separate the names of a route.
- Grow a leaf for the **refusals** too (`NotReady`, `Occupied`, `TooPoor`, `Missed`). A test of "the tower was not built"
  needs something to find.

### R4. Call `Grow` in the function where the outcome happens, not in a helper.

Every function between the frame function and the `Grow` line appears in the route.

```go
// WRONG: every route ends with ->record.Tag
func record(fate *destiny.Tree, tag string, kv ...any) { fate.Grow(tag, kv...) }

// RIGHT: fate.Grow(...) directly in Orc.hurt, Bank.spend, Door.update
```

Consequences:

- An anonymous function appears as `Outer.func1`. Prefer methods and named functions for anything that grows leaves, or
  give the closure a name with `Branch` (R5).
- Renaming a function, or moving a decision into another function, changes the routes. Tests then fail. That is the
  purpose: the tests pin down the structure of the code.
- A function that decides nothing and only organizes code is in the routes too. Nothing leaves it out (R11).
- A helper that several causes share is in the route **after** its cause, which is what a test wants to name:
  `Firefighter.breathe->Firefighter.fall.Down` and `Firefighter.scorch->Firefighter.fall.Down`.
- A helper that tells the page an event **and** grows the leaf puts its own name at the end of every route
  (`...->World.tell.Ignited`). Either accept that, everywhere, or keep the two calls apart in the function where the
  outcome happens.
- A method with a value receiver and a closure look alike in a route (`Enemy.decide`). Both read correctly.
- Functions of the Go runtime and of package `sync` (`WaitGroup.Go`, `Once.Do`) never appear in a route.

A game that exists already and gets a tree afterwards may start with one `Grow` in the helper that tells its events
(4.4). That is the one exception, and it has a price.

### R5. Use `Branch` where one function runs many named things.

A scene graph, a behaviour tree, a dialogue tree or a script runner is one function that calls itself. The call stack
reads `run->run->run` for every node. `Branch(name)` replaces the calling function by the name in every route grown
through the handle it returns.

```go
func run(fate *destiny.Tree, n *node, o *Orc, w *World) bool {
    fate = fate.Branch(n.name)          // first line: this call of run is now called n.name
    switch n.kind {
    case selector:
        for _, c := range n.children {
            if run(fate, c, o, w) {     // pass the new handle to the children
                return true
            }
        }
        return false
    ...
    }
    if !n.do(o, fate, w) {              // the action gets the handle too (R1)
        fate.Grow("Failed", "orc", o.id) // grow the result HERE, in the runner
        return false
    }
    fate.Grow("Succeeded", "orc", o.id)
    return true
}
// World.Step->Orc.think->Root->Fight->Strike.Succeeded
```

- Call `Branch` in the function that runs the node, before anything else, and reassign the handle (`fate = fate.Branch(...)`).
- Grow the result of a node in that same function. A leaf grown inside the node's own closure gets the closure's frame
  after the name, such as `...->Strike->newBrain.func1.Succeeded`.
- A state machine written as one `switch` uses it the same way: `phase := fate.Branch(w.phase.String())`, then
  `w.fight(phase)`. Routes read `World.Step->Wave->World.fight...`.
- Calling `Branch` twice in one function, on the handle it returned, nests the names: `fate.Branch("Guard").Branch("Chasing")`
  gives `Guard->Chasing`.
- `Branch` at a place the tree has seen before allocates nothing, but it is not free. Count how often a frame calls it
  before you call it for every node of every entity (R12).

### R6. Use `Fork` to hand a path to a goroutine or to a later frame.

A goroutine's stack does not contain the function that started it. An event that is handled later does not contain the
function that sent it. In both cases the route would lose its cause.

**A goroutine: call `Fork` in the parent.**

```go
// RIGHT: the arguments of a go statement are evaluated in the parent
go p.search(fate.Fork(), grid)
// World.Step->World.build->World.place->Planner.request->Planner.search.Found

// RIGHT with a closure or a WaitGroup: fork first, use the fork inside
fork := fate.Fork()
wg.Go(func() { w.search(fork) })

// WRONG: Fork runs in the child, so the functions of the parent that led to the go statement are lost
go func() { p.search(fate.Fork(), grid) }()
```

**An event, a timer, a job in a queue: store a fork in it, and call `Here` on it in the handler.**

```go
w.events = append(w.events, event{kind: evQuestCompleted, fate: fate.Fork()}) // in Quest.onKill

func (d *Door) onQuestCompleted(e event) {
    fate := e.fate.Here()   // the path of the event, then this function, and nothing of the dispatcher
    fate.Grow("Unlocking")
    d.cause = fate          // keep it for the frame in which the door opens
}

func (d *Door) update() {
    ...
    d.cause.Here().Grow("Opened")
}
// ...->Orc.die->Quest.onKill->Door.onQuestCompleted->Door.update.Opened
```

- A result that comes **back** from a goroutine carries a fork made in the goroutine (`r.fate = fate.Fork()`), and the
  function that uses the result calls `r.fate.Here()`.
- Leaves grown on another goroutine have **no fixed place** in the order of the tree, and may fall in either of two
  ticks. See R9.
- A `Tree` is safe for concurrent use.

### R7. Put all metadata in one `Grow` call, as key-value pairs of plain values.

```go
fate.Grow("Damaged", "orc", o.id, "hp", o.hp)
```

- Keys are strings. A value with no string key before it is stored as `"arg<index>"`, and a key with no value as `nil`.
  Both are bugs.
- Pass **values**: numbers, strings, bools, small structs. Never a pointer to a game object: the leaf would keep the
  object alive, and would show what it is when the leaf is read, not what it was when the leaf grew.
- Keep values JSON-friendly. `Dump` writes what JSON cannot hold (a function, a channel, a NaN) as its text.
- After `Load` or `FromJson`, numbers in the metadata are `float64`, not `int`.
- Every leaf about one thing carries the ID of that thing under the same key (`"orc", o.id`), also where the tag seems
  to say enough. `Where("orc", 3)` then follows one orc through a whole game (section 4).
- **A leaf carries the parameters of the decision and its result**: what the function was given that decided the
  outcome, and the numbers that came out of it.

  ```go
  // WRONG: a test can see that something was damaged, and nothing more.
  fate.Grow("Damaged")
  // RIGHT: who, by how much, from where, and what is left. A test asserts each of them (4.3).
  fate.Grow("Damaged", "orc", o.id, "by", weapon.kind, "damage", damage, "hp", o.hp)
  ```

  A value that is different in every frame (a position, a time) belongs here too; the test states the one it expects.

### R8. Call `Tick` once per frame, at the end of the frame function, on the stored tree.

```go
w.steps++
w.fate.Tick()
```

Every leaf then has the number of its frame in `Leaf.Tick`, from 0. Tests use it to check timing
(`opened.Tick == completed.Tick+doorDelay`) and to cut a tree with `During`.

### R9. A tree keeps everything until `Dump`. Leave it nil in production, or dump it regularly.

```go
// In the real game: nil unless the player asked for a recording.
var fate *destiny.Tree
if recording {
    fate = destiny.NewTree()
}

// In the frame loop of a game that records: once a second.
if w.steps%60 == 0 {
    if err := fate.Dump(file); err != nil {
        slog.Error("the tree was not written", "err", err) // the tree keeps the leaves for the next call
    }
}
```

- Every method works on a nil `*Tree`. **Do not write `if fate != nil` around `Grow`.** The only reason to check is to
  skip metadata that is expensive to compute.
- Do not create a tree per frame. Create one, `Tick` it, and `Dump` it.
- A tree that is never dumped grows until the program runs out of memory. Tests are short, so they never dump.
- `Dump` writes one self-contained line of JSON per call. Dump and close the file when the game ends.

### R10. Do not let the tree change the game.

`Grow` must only observe. Never branch on what the tree holds inside the rules of the game, and never move a
side effect into the arguments of `Grow`. Both example games have a test that plays the same game with a tree and with
a nil tree and compares the results. Write that test.

### R11. Every function on the way is in the route. Write tests that live with that.

There is no way to leave a function out of the routes. `Inline` did that in v0.2.0 and v0.3.0 and was **removed in
v0.4.0**. Code that calls it does not compile: delete the line `fate = fate.Inline()`, and expect the name of that
function in the routes below it.

So when code is moved into a new function, or a function is renamed, routes change and tests fail although the game
behaves as before. **That is accepted, and so is the work of updating the tests.** A test asserts the whole route, from
the frame function to the tag (4.3): it then says the whole way that led to the outcome, and exactly one route fits it.

```go
grew(t, tree, "World.Step->Fire.spread->Tile.ignite.Ignited", "col", 4, "row", 2) // the whole route, and every value
```

In one game, moving the body of the frame function into a helper failed 34 of 102 tests. When that happens:

- **Check the state that the failing tests assert beside the route** first. If the state is as before, the game is as
  before.
- Read the new routes that the tests print, check that they tell the same story with the new function in it, and put
  them in the tests. Change every test: do not shorten a route so that it fails less often.
- Do not undo the refactoring to keep a route, do not move a decision to make a route shorter, and do not grow through
  a stored tree to skip a function (R1).
- A function whose name must not matter gets a fixed name with `Branch` (R5).

### R12. `Here`, `Branch` and `Fork` walk the call stack every time. Count the calls of a frame.

Each call costs 0.3 to 0.7 µs on a tree that records, whether a leaf grows afterwards or not. On a nil tree it is a nil
check, so a game that plays without a tree pays nothing.

Do not judge the cost by one call. Multiply it by the calls of a frame and compare it with what the frame costs without
a tree. Two games measured it:

| Game | Handles in a step | A recorded step |
|---|---|---|
| A map of heated tiles | one for every tile and every person | more than half of it was handles |
| A zoo, one `Branch` for the state of every animal and visitor | one for every body | 75 µs instead of 23 µs; `Branch` alone was 47 % |

The second game followed R5 as it is written. Once per entity per frame is cheap for ten entities and can be most
of a step for a hundred.

**Where a cheap check can come first, put it first:**

```go
// WRONG: a handle for every tile in every frame, used for one tile in a thousand
func (t *Tile) update(fate *destiny.Tree, w *World) {
    fate = fate.Branch(t.kind.String())
    if t.heat < hissHeat {
        return
    }
    ...
}

// RIGHT: the cheap check first, the handle only where something can grow
func (t *Tile) update(fate *destiny.Tree, w *World) {
    if t.heat < hissHeat {
        return
    }
    fate = fate.Branch(t.kind.String())
    ...
}
```

**Where no check can come first** (a state machine: a leaf may grow anywhere below the `Branch`), choose:

- Leave out the states that grow nothing. An animal that rests grows no leaf, so that state needs no handle:

  ```go
  func (a *Animal) run(fate *destiny.Tree, w *World) {
      if a.state == Resting {
          a.rest(w) // grows nothing: no handle, no tree
          return
      }
      fate = fate.Branch(a.state.String())
      ...
  }
  ```

- Or accept it, when the tree is only there in tests and in recorded games. 75 µs is still a small part of a frame of
  16 700 µs. What it slows down is a test that plays thousands of steps with a bot.
- Do not move the state from the route to the metadata to save the call. The route is what tells the story.

More:

- `Grow` walks the stack too (1.3 µs and more), but only when something happened.
- A `Fork` that is stored for later is made when the thing starts (a barrel begins to hiss), not in every frame while
  it waits.
- Measure a step with a nil tree and with a tree before you trust either number. When the recorded step seems slow,
  profile it: `runtime.Callers` at the top means handles in a loop.

### R13. A body that is stopped grows a leaf, in every frame in which it is stopped.

Walking grows no leaf, so the tree does not know where a body can stand (section 1). Make being stopped an outcome:
the tag `Blocked`, grown by the function that moved the body, once for each thing that stopped it.

```go
// The function that works out the move says what stopped the body: nothing, one thing, or two in a corner.
func (w *World) slide(from, move Vec, radius float64) (to Vec, hits []Tile)

// RIGHT: the function that moved the body grows the leaf, in every step in which the body was stopped
func (k *Keeper) walk(fate *destiny.Tree, w *World, in Input) {
    pos, hits := w.slide(k.pos, in.Move.Scale(keeperSpeed*stepTime), bodyRadius)
    k.pos = pos
    for _, at := range hits {
        fate.Grow("Blocked", "seat", k.seat, "by", w.kind(at).String(), "col", at.Col, "row", at.Row,
            "x", k.pos.X, "y", k.pos.Y)
    }
}
// World.Step->Keeper.act->Keeper.walk.Blocked   seat=1 by=Fence col=9 row=1 x=8.65 y=1.5

// WRONG: a leaf for the first step of a contact only. The field is there for the tree alone (R10), and the count no
// longer says for how long the body was stopped.
if len(hits) > 0 && !k.touching {
    fate.Grow("Blocked", ...)
}
k.touching = len(hits) > 0
```

- **In every frame, not only in the first.** A body that leans on a wall for a second grows sixty leaves. The owner of
  this package decided so, and does not mind how large the tree becomes. The number of the leaves is then the time for
  which the body was stopped, a bot that is stuck shows in the counts, and no field remembers a contact for the sake
  of the tree.
- **Every function that moves a body grows it**: that of the players, of each creature, of what is carried, pushed,
  dragged or thrown. Each is a route, and has a test of its own (4.3). Grow in the function that moved the body (R4)
  and not in the one that works out the move: the route then says who walked.
- **`by` is the kind of the thing**, from a small, fixed set (R3): `Wall`, `Fence`, `Water`, `Gate`. Keep the kinds that
  stop a body as a list beside the rules, as the tags are kept (`sim.Solids`). The tests of 4.1 need it.
- **Another body is a thing too.** Where bodies stop each other, the leaf says so: `"by", "Guard", "guard", g.id`. Where
  the rules let bodies pass through each other, nothing grows. Write that decision in the spec.
- The metadata holds who was stopped, by what, where that thing is (or which one it is), and where the body stands
  afterwards (R7).
- A thing that the rules let a body walk through grows nothing. That is a decision as well, and the test of 4.1 makes
  somebody write it down.

**Live with the many leaves:**

- A test that compares all the leaves of a scene, and is not about a collision, reads `tree.Without("Blocked")`. Do not
  move the bodies of a test away from the walls to keep its tree small.
- In the counts of whole games `Blocked` is larger than everything else. Read `all.Without("Blocked").TagCounts()` for
  what happened, and `all.Tagged("Blocked").CountsBy("by")` for what stopped a body.
- The routes stay few: one for each function that moves a body. The ledger asks for a test of each route, not of each
  leaf.
- A game that records dumps regularly (R9) and writes through gzip: a recording has many more leaves than before.
- `Grow` walks the stack for every leaf (1.3 µs and more). Measure a recorded step in which many bodies stand against
  walls (R12). On a nil tree every number in the metadata is still boxed (8 bytes each): measure that too, in a game in
  which hundreds of bodies are stopped in every frame.
- A game that has recordings gets leaves that they do not hold, so their replays diverge (5.2). Raise the number of the
  rules (5.4) and record again.

## 4. Asking the tree

### 4.1 Whole games: let bots play, count, and make the counts tests

This is what the package is best at. A bot plays whole games on a tree, and four questions are asked of it. Section 5.4
shows how the games are recorded; this section says what to ask.

```go
all := destiny.NewTree()                        // one tree for all the games
for _, bot := range []Bot{Careful, Clumsy} {    // more than one kind of bot: see below
    for seats := 1; seats <= 4; seats++ {       // every number of players
        for seed := uint64(1); seed <= 5; seed++ {
            w := newWorld(t, level, seats, seed, all) // NewWorld calls all.Start(...): every game is a take
            for w.state == Playing && w.steps < limit {
                w.Step(bot(w))
            }
        }
    }
}
```

| The question | Ask | What it found |
|---|---|---|
| How often did each thing happen? | `all.TagCounts()`, `all.Counts()` by route, `all.Only(x).CountsBy("by")` | `Opened 336`, `Closed 318`: two players opened and closed one door in the same step |
| What came of it? | `all.SequelCounts("Spotted", "thief", "Caught", "LostSight")` | `Caught 412`, `LostSight 0`: whoever was seen was caught, so there was nothing to play |
| What never happened? | `all.Never(sim.Tags...)` | no coin thrown, no switch used and no camera tripped in 108 games: three rules that no game ever tried |
| Why? | `all.Where("animal", 8)`, `all.Around("Fence.smash", 60, 0)`, `all.Counts()` on one tag | 973 resets of a guard by 18 trips of a laser: the route named the function that raised the alarm in every tick |

**Read the numbers even when every game ended well.** Look for a pair of opposite tags in the hundreds, a refusal in the
dozens, two tags that are always equal, and one cause behind most of an outcome.

**Then make them tests**, so that the next change of a rule is checked without anybody remembering to look:

```go
// Every outcome that the game has happens in the bots' games. sim.Tags is the list of all tags, kept beside the rules.
if never := all.Never(sim.Tags...); len(never) > 0 {
    t.Errorf("the bots' games never had: %v", never)
}
// Somebody who is spotted can get away.
after := all.SequelCounts("Guard.look.Spotted", "thief", "Caught", "LostSight")
if after["LostSight"]*4 < after["Caught"] {
    t.Errorf("of %d thieves that were spotted, %d got away", after["Caught"]+after["LostSight"], after["LostSight"])
}
// Nothing is refused again and again.
for tag, n := range all.Tagged("HandsFull", "NothingInReach", "InTheWay").TagCounts() {
    if n > 50 { t.Errorf("%s %d times", tag, n) }
}
```

- `Sequels` pairs each leaf with the next one **for the same value of a key** (the same thief), and does not look past
  the start of the next take, so a game is not answered by the next game. Without routes to look for
  (`all.SequelCounts("Spotted", "thief")`) it counts the tag of whatever came next: start with that when you do not
  know yet what to ask. `Sequels(...)[i].Ticks()` is how long it took.
- `Never` needs a list of every tag. Keep the tags as constants and a slice of them beside the rules, and grow with the
  constants. A tag in the list that the code cannot grow shows up here too.
- **A bot that plays well hides faults.** In one game the bot planned its way round every guard and was almost never
  seen, so nothing showed that being seen always meant being caught. Let a second, clumsy bot play as well: the good
  bot with its inputs spoilt (it never sneaks; one second in five it keeps doing what it did) is enough.
- **Play with every number of players.** In one game the last level could not be won reliably by three, and the tests
  played it with one and two.
- **Every route that a bot's game takes has a test of its own.** Give the tree of the bots' games to `watch` (4.3): the
  ledger then fails the run for every route that only a bot found, until a test asserts it.
- The command asks the same questions of files without a line of code (section 2).

**What stops a body is a question of its own** (R13). `Blocked` grows in every frame of a contact, so it is counted
apart from the rest, and three tests are made of it:

```go
stopped := all.Tagged("Blocked")

// 1. Everything that the rules call solid stopped somebody. sim.Solids is the list of those kinds, beside the rules.
by := stopped.CountsBy("by")
for _, kind := range sim.Solids {
    if by[kind] == 0 {
        t.Errorf("no body was ever stopped by a %s", kind)
    }
}

// 2. Every function that moves a body was stopped. A creature that walks through fences never grows its route.
if never := stopped.Never("Keeper.walk", "Keeper.carry", "Goat.run", "Tiger.run", "Visitor.step"); len(never) > 0 {
    t.Errorf("never stopped by anything: %v", never)
}
```

```go
// 3. In the package that draws, which knows the rules and the models: a thing that is drawn standing on the floor
// either stops a body, or is listed here with the reason why it does not. It fails both ways.
var walkedThrough = map[string]string{
    "Rubble": "a broken fence lies flat",
    "Food":   "a heap that an animal eats",
}

for _, kind := range stage.Standing { // every kind of model that has a height
    _, through := walkedThrough[kind]
    if slices.Contains(sim.Solids, kind) == through {
        t.Errorf("%s: is it solid, or is it walked through?", kind)
    }
}
```

- The third test is the one that finds **a rule that nobody asked for** (section 1). The list of what is walked through
  is short, every line of it has a reason, and the owner reads it. In the game of the thieves it would have held the
  pedestals, the statues, the vases and the crates, and somebody would have asked why.
- The list of what is drawn comes from the package that draws, never from the spec: the spec is what may be wrong.
- Read who was stopped as well (`stopped.CountsBy("seat")`, or the key of your bodies), and by which one thing
  (`stopped.Where("seat", 2).CountsBy("col")`). Thousands of leaves for one body are minutes against a wall. In one game
  four bots lost three of 24 games because they were stuck, which was found by reading the last leaves of the games
  that were lost. With `Blocked` it is in the counts of every game.
- A game whose bodies pass through each other has no `Blocked` by a body. When that looks wrong on the screen it is the
  same fault as the pedestals: decide it in the spec.

### 4.2 Why did it happen?

A count says what happened too often, never why. Before you print positions by hand, ask the tree.

**By whom, of which kind**: `CountsBy` counts the values of a metadata key. Cut to one outcome first.

```go
tree.Only("Elephant.startle.Startled").CountsBy("by")   // map[crowd:4 ostrich:79 tiger:86]
```

**By which way**: the routes of one tag. The cause is in the key.

```go
tree.Only("Ignited").Counts()   // map[...Fire.spread->Tile.ignite.Ignited:61 ...Ember.land->Tile.ignite.Ignited:3]
```

**The order of a story**: cut the tree to the tags that matter and walk `Leaves()`.

```go
for _, l := range tree.Tagged("Died", "Completed", "Opened", "Escaped").Leaves() {
    story = append(story, l.Tag)
}
```

**The story of one thing**: `Where` by the ID that its leaves carry in their metadata (R7).

```go
tree.Where("orc", 3).Leaves()                           // what orc 3 did and what was done to it, in order
tree.Only("Gate.unlatch").Where("col", 15).CountsBy("by") // who opened this one gate
```

**What led to it, and what came of it**: `Around` keeps the ticks near an outcome; `Sequels` follows one thing.

```go
tree.Around("Barrel.explode", 60, 0).Without("Idle")    // the second before each explosion
tree.Sequels("Gate.latch.Latched", "col", "Unlatched")  // each gate that was shut: who opened it again, and how soon
```

The filters combine in the order they are written; each cuts what the one before it left. `Where` and `Sequels` compare
values as JSON, so the same line works on a live tree (`3` is an `int`) and on a loaded one (`3` is a `float64`). In a
`Filter` function you compare yourself: read numbers of a loaded tree as `float64`. A filter returns a tree without
takes: ask `Sequels` of the tree that recorded or loaded.

### 4.3 Tests of the rules: every route, every parameter, every result

**Every route that the game can take has a test, and the test asserts three things:**

1. **the whole route**, from the frame function to the tag;
2. **every value in the metadata** of the leaf: the parameters of the decision and its result (R7);
3. **the state of the game** afterwards: where the thing is, how much is left, who holds what. A leaf says that something
   happened, not that the game is right.

```go
func TestASwingThatKills(t *testing.T) {
    w, tree := newWorld(t, levelOne)
    o := w.orcs[0]
    o.hp = swordDamage
    putPlayer(w, o, 1.5)

    w.Step(Input{Attack: true})

    const swing = "World.Step->Player.act->Player.swingSword->"
    grew(t, tree, swing+"Orc.hurt.Damaged", "orc", o.id, "by", "sword", "damage", swordDamage, "hp", 0)
    grew(t, tree, swing+"Orc.hurt->Orc.die.Died", "orc", o.id, "col", 7, "row", 3)
    grew(t, tree, swing+"Orc.hurt->Orc.die->Loot.drop.CommonDrop", "orc", o.id, "item", "coin", "roll", 62)
    grew(t, tree, swing+"Orc.hurt->Orc.die->Quest.onKill.Advanced", "kills", 1, "needed", 3)
    if o.hp != 0 || !o.dead || len(w.loot) != 1 || w.loot[0].pos != o.pos || w.quest.kills != 1 {
        t.Errorf("the orc has %d hp, dead %v, loot %v, kills %d", o.hp, o.dead, w.loot, w.quest.kills)
    }
    if got := len(tree.Routes()); got != 4 { // and nothing else happened
        t.Errorf("%d routes:\n%s", got, tree)
    }
}
```

#### Check every event route from tests and main

From the module you are testing, **run this after adding or changing any outcome, its callers or its tests**.

```sh
go run github.com/rm4n0s/destiny/cmd/destiny routes ./...
go run github.com/rm4n0s/destiny/cmd/destiny routes -missing -check ./...
```

With the command installed, use `destiny routes`. For one package use `destiny routes ./combat`. For a script use
`destiny routes -json ./...` and read stdout. The tool runs the selected Go tests once with recording enabled in
the library and the result cache disabled. Use it only in a project whose tests you trust. Tests still have to
create a tree and pass it into the rules. A failed suite produces diagnostics on stderr and no coverage verdict.

Read the **test** and **main** sections separately. The command follows direct calls and finite function values from test functions and
`main` in the active Go build. It never starts the game. A main row shows the entry chain after `via`. Its status
describes the **recorded path** a test exercised. For example, when `main` creates the tree and calls `play`,
the chain `main->play->release` can produce the route `play->release.Released`. On a test row, `possible in`
lists candidate tests from the source graph. The route status combines evidence from the whole suite.

- **not run** — Write a case that enters through the named caller and reaches the event. Check what happens
  on both sides of the deciding condition. A test of `release` on its own cannot exercise `play->release.Released`.
- **ran** — A live leaf grew. Add an exact check in the test that grew it. Use the `grew` helper below with
  the full expected path and metadata, then assert the resulting game state. For instance, if releasing a batch
  records its ID and makes it available again, check both facts.

  ```go
  grew(t, tree, "play->release.Released", "batch", 7)
  if batch.busy { t.Error("batch 7 is still busy") }
  ```

- **checked** — A successful whole-route query in a `_test.go` file matched a live leaf at this grow site.
  The command recognizes `tree.HasRoute`, `leaf.HasRoute`, `tree.Find` and `tree.Only`. A tag or suffix, a
  printed route, a string in source, a query against a loaded recording, and a comparison of `Routes()`
  alone give no credit. The tool can see the query. It cannot prove you used the answer or checked the
  metadata and state. Never discard an answer or derive the expected route from the leaf being tested.
- **gap** — Inspect the location. Add tests for unreachable grow sites. For dynamic tags, recursive paths
  and callbacks, use the ledger and bot runs to check the actual routes. Increase `-limit` if a search was
  cut short. Report any remaining gaps explicitly. Do not remove a branch or weaken a check to silence them.

To measure the actual main paths when an external engine calls into the game, create a fresh evidence directory and run a scripted or manually played session with recording enabled:

```sh
mkdir evidence-main
DESTINY_ROUTES_DIR="$PWD/evidence-main" go run -tags=destiny_routes ./cmd/game
destiny routes -main-evidence evidence-main -missing ./...
```

Use the application's own flags to enable its tree. Test evidence is collected afresh by the command. Main rows marked observed have an actual grow site and exact route from that execution. Check any missing main route through the corresponding entry point in a test. Keep the evidence directory local. A recorded session does not enumerate every possible execution.

For a finite tag dispatcher, each correlated production call site needs its own live evidence of the expected tag and whole route. When two calls grow the same route, assert all intended leaves with `Find` and check their metadata and resulting state. `HasRoute` can stop at the first matching leaf. Keep tags in private read-only arrays, pass constants at event creation sites, and leave the indexed argument unchanged through the dispatcher.

The inventory approximates Go control flow. A gap at an indirect or interface call from main means the same tree may travel through a receiver or closure. Split multiple Grow calls onto separate lines so the report can distinguish their evidence. It can include infeasible paths and miss callbacks through interfaces,
reflection, stored functions or an external engine. Handles passed through fields or a delayed `Fork` can produce
a different prefix at runtime. Review both the predicted path and the observed leaves. A clean report covers the
routes the tool found. Keep the ledger, state assertions, bot tests and checks for missing rules.

`-missing` hides checked lines and preserves totals. `-check` fails for an empty inventory, unchecked routes or gaps.
Run the whole module again before reporting the result. See the [two sample reports](README.md#event-route-coverage).

**The ledger: no route without a test.** These helpers go into the test package of the rules. `grew` asserts one leaf
and notes that its route has a test. `watch` notes every route that grows on a tree. `TestMain` fails the run when a
route grew that no test asserted, or when a tag of the rules grew in no test at all. This code was run as it stands.

```go
// ledger knows which routes and tags grew in the tests of this package, and which routes a test asserted.
var ledger = struct {
    sync.Mutex
    grew, tested, tags map[string]bool
}{grew: map[string]bool{}, tested: map[string]bool{}, tags: map[string]bool{}}

// watch notes what grows on a tree until the test ends: every route that grew needs a test.
func watch(t *testing.T, tree *destiny.Tree) {
    t.Cleanup(func() {
        ledger.Lock()
        defer ledger.Unlock()
        for _, route := range tree.Routes() {
            ledger.grew[route] = true
        }
        for tag := range tree.TagCounts() {
            ledger.tags[tag] = true
        }
    })
}

// grew asserts that a leaf grew along exactly this route with exactly this metadata, and notes that the route has a test.
func grew(t *testing.T, tree *destiny.Tree, route string, metadata ...any) {
    t.Helper()
    want := map[string]any{}
    for i := 0; i+1 < len(metadata); i += 2 {
        want[metadata[i].(string)] = metadata[i+1]
    }
    ledger.Lock()
    ledger.tested[route] = true
    ledger.Unlock()
    for _, l := range tree.Find(route) {
        if l.Route() == route && (len(want) == 0 && len(l.Metadata) == 0 || reflect.DeepEqual(l.Metadata, want)) {
            return
        }
    }
    t.Errorf("no leaf %s with %v:\n%s", route, want, tree)
}

// TestMain fails the package when a route grew that no test asserted, or when a tag of the rules grew in no test. It
// looks only when all the tests ran and passed.
func TestMain(m *testing.M) {
    code := m.Run()
    if code == 0 && flag.Lookup("test.run").Value.String() == "" {
        var gaps []string
        for route := range ledger.grew {
            if !ledger.tested[route] {
                gaps = append(gaps, "no test asserts the route "+route)
            }
        }
        for _, tag := range sim.Tags { // every tag that the rules can grow, kept beside them
            if !ledger.tags[tag] {
                gaps = append(gaps, "no test grows "+tag)
            }
        }
        slices.Sort(gaps)
        for _, gap := range gaps {
            fmt.Fprintln(os.Stderr, gap)
            code = 1
        }
    }
    os.Exit(code)
}

func newWorld(t *testing.T, level string) (*World, *destiny.Tree) {
    tree := destiny.NewTree()
    watch(t, tree) // every tree of every test, the trees of the bots' games too
    w, err := NewWorld(level, tree, 1)
    if err != nil {
        t.Fatal(err)
    }
    return w, tree
}
```

```
no test asserts the route World.Step->Fire.embers->Ember.land->Tile.ignite.Ignited
no test grows HoseInDoor
FAIL
```

- `grew` wants the **whole route** and **all** the metadata: a key that the leaf has and the test does not name fails it,
  and so does a value that differs. Numbers are compared with their type (`7` is not `7.0`): a live tree holds what
  `Grow` was given, a loaded tree holds `float64`.
- **Watch the trees of the bots' games** (4.1) too. A bot takes routes that no hand-written test thought of, and the
  ledger then asks for a test of each.
- The ledger is the only package-level variable that a test package needs. It is written under its lock.
- Never make the ledger pass by taking a route off it: no `tested[route] = true` without an assertion, no `watch` left
  out, no tag removed from the list. Write the test.
- Run one test alone (`-run`) while you work: the ledger looks only when all the tests ran.

**The kinds of tests. Write every one that the game gives a reason for:**

| Kind | It asserts |
|---|---|
| **An outcome** | its whole route, all its metadata, the state (above). One test for every route |
| **Each cause of an outcome** | the same tag by another way is another route and another test: `Ignited` by spread, by an ember, by the gas, by an explosion |
| **A refusal** | the leaf of the refusal with its parameters, and that the state did **not** change |
| **Every branch of a decision** | a table: one row for each side of each `if`, with values at the edge (`hp == limit`, `limit-1`, `limit+1`) and the route and metadata of each row |
| **These routes and no others** | `tree.Only(part).Routes()` against the whole list, or its length after every route was asserted with `grew` |
| **It did not happen** | `!tree.HasRoute(x)` together with a route of the same test that did happen, so that the names are known to be right |
| **Timing** | the ticks of two leaves: `opened.Tick == completed.Tick+doorDelay` |
| **How often, and for whom** | `len(tree.Find(route))`, and the metadata of each of its leaves: 3 orcs in 10 frames are 30 leaves, 10 for each orc |
| **Order** | the tags of `tree.Tagged(...).Leaves()` in the order they grew |
| **A chain of causes over frames** (`Fork`) | the route of the last leaf holds the whole chain: `...->Barrel.heatUp->Barrel.explode->Barrel.heatUp->Barrel.explode.Exploded` |
| **What came of it** | `tree.Sequels(from, key, to...)` in a scene that was set up for it, with the ticks between |
| **Events and leaves agree** | every event that `Step` returns has its leaf in that tick (`tree.During(step, step)`), in a long wild game |
| **The tree only observes** | the same game with a tree and with a nil tree ends in the same state (a hash) |
| **A replay** | a recorded game played again from its tape: `Diverged` is nil and the end is the same (5.2) |
| **A moment** | back to a tick before a leaf, other inputs, and the leaf does not grow (5.4) |
| **Whole games of bots** | counts, `Never`, `SequelCounts`, for every bot and every number of players (4.1) |
| **A body is stopped** | the `Blocked` leaf of every function that moves a body, by every kind of thing that stops one, in every frame of the contact, with where the body stands afterwards (R13) |
| **Nobody stands in what is solid** | after every step of a long wild game and of the bots' games, no body overlaps a thing that stops it. A test of state: no leaf holds it |
| **The picture and the rules agree** | every kind of thing that is drawn standing on the floor stops a body, or is in the list of what is walked through, with its reason (4.1) |

**A decision table**: one row per situation, the routes of one frame per row.

```go
{"hurt it flees, even in reach", orcHurtBelow - 1, orcReach - 0.2, []string{
    root + "Flee->IsHurt.Succeeded",
    root + "Flee->RunAway.Succeeded",
}},
```

**Timing across frames**: find the leaves and compare their ticks.

```go
completed, opened := tree.Find("Completed")[0], tree.Find("Door.update.Opened")[0]
if opened.Tick != completed.Tick+doorDelay { ... }
```

**How often, and for whom**: count `Find`, read the metadata.

```go
idle := tree.Find("Orc.think->Root->Idle.Succeeded") // 3 orcs x 10 frames = 30 leaves
seen[l.Metadata["orc"]]++
```

**Nobody stands in what is solid**: a test of state, in the loop of every long game. The tree cannot make it.

```go
for w.state == Playing && w.steps < limit {
    w.Step(bot(w))
    for _, b := range w.Bodies() {
        if at, in := w.overlaps(b); in { // the body is in a thing that stops it
            t.Fatalf("step %d: %v stands in the %s at %v", w.steps, b, w.kind(at), at)
        }
    }
}
```

`Ends` compares only the ends of routes. Use it outside the tests of the rules, where the way to the rules is not the
point: in a test of a page that plays a few steps of a world.

### 4.4 A game that already exists

A game that tells its page what happened through one helper can be watched with about fifteen lines, without passing a
tree through every function:

```go
func (w *World) Step(in []Input) {
    w.now = w.Fate.Here()                 // Fate is nil in normal play
    defer w.Fate.Tick()
    ...
}

func (w *World) emit(e Event) {
    w.events = append(w.events, e)
    w.now.Grow(e.Kind.String(), "thief", e.Thief, "guard", e.Guard)
}
```

- Every route ends with the helper (`...->World.look->World.emit.Spotted`), and its beginning is still the way that led
  there, so 4.1 and 4.2 work as they are. In one game this found two faults that its own tests had passed.
- Grow a leaf too where a state changes without an event (`Guard.setState`): what happens often and tells nobody is
  where faults hide.
- A copy of the world that plays ahead (a bot's forecast) must have a nil tree, or it grows leaves of games that
  never happened.
- The price: `Branch` and `Fork` do not work through a stored handle (R1), so there are no names of states and no
  causes that act later. For a game that is still to be written, pass the tree down (R1, R4).

Route format, exactly:

- Steps run from the root to the leaf, joined by `->`. The last step ends with `.` + Tag.
- A method is `StructName.FuncName` (pointer `*` and type arguments removed). A function is `FuncName`. A closure is
  `Outer.func1`. A `Branch` name is the name alone. **Package names never appear.**
- Routes start with the function that called `Here` (R2). Without `Here`, they start with the functions called by the
  function that called `NewTree`; when that function has returned, below the deepest function that the stack of
  `NewTree` and the stack of `Grow` share.
- The routes are the same whoever reads them: a test, a helper, `fmt`, `slog`.
- `HasRoute(part)`, `Find(part)` and `Only(part)` match a **part** of a route that starts and ends at a separator. For
  `Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth`: `EnemyAI.flee.LowHealth`, `decide->EnemyAI.flee`, `LowHealth` and
  `Tick->EnemyAI` match; `flee.Low` and `Tick->Enemy` do not, and a part cannot skip a step in the middle. The empty
  string matches nothing.
- `Routes()` lists each different route **once**, in the order it first grew. Use `Find` or `Len` to count.
- `Ends(end...)` matches the **last** part of a route, from the start of a name: for the route above
  `EnemyAI.flee.LowHealth` and `LowHealth` are ends; `EnemyAI.flee` (not the end) and `ee.LowHealth` (half a name) are not.

Mistakes to avoid in tests:

- **A check that something did not happen passes for a wrong name too.** `!tree.HasRoute("Dor.update")` is always true.
  Either compare all its routes with `Routes()` (preferred), or add a positive check that uses the same names:

  ```go
  if tree.HasRoute("Door") { t.Error("the door moved") }
  if !tree.HasRoute("Quest.onKill.Advanced") { t.Error("the kill is not in the tree") } // the names are right
  ```

- **Leaves of another goroutine have no fixed order.** Sort before comparing, and do not assert the tick of a leaf
  grown on a goroutine:

  ```go
  got := tree.Routes()
  slices.Sort(got)
  slices.Sort(want)
  ```

- **Include the tag** in a route you assert, so that the assertion also says which outcome happened.
- **Print the tree** when an assertion fails (`%s` of the tree, or of `tree.Only(...)` for one part). Reading the
  drawing is the fastest way to find the right route.
- **Do not copy long routes by hand.** Run the test once with a wrong expectation, read the routes it prints, check
  that they are what the game should do, and then put them in the test.
- A key that is sent down and up between two frames is never seen by a game that reads the keys that are down in a
  frame. Send the key down, play a frame, then send it up.

## 5. Recording and replaying

A game that records writes its tree out every second and at the end. With the **tape** (since v0.3.0) the file also holds
what the game was given, so a test can play the session again and stop at any tick.

### 5.1 The game: record

```go
// What a game starts from. With it and the inputs, the same game is played again.
type Begin struct {
    Level string
    Seed  uint64
}

func NewWorld(level string, fate *destiny.Tree, seed uint64) (*World, error) {
    ...
    fate.Start(Begin{Level: level, Seed: seed})     // a take begins: once per level, match or run
    ...
}

func (w *World) Step(in Input) {
    fate := w.fate.Here()
    defer w.fate.Tick()
    fate.Input(in)                                  // first thing in the tick, before the rules run
    ...
}

// The page, once a second and when the game ends:
if err := tree.Dump(file); err != nil { ... }       // leaves and tape, one line; the tree forgets both
```

- Call `Start` **where the world is made**, with **everything** the rules need to begin again: the level, the number of
  players, the seed. What is not in it and not in the inputs cannot be restored. Never the clock, never a pointer.
- Call `Input` **once in every tick, before anything else of the rules**, with exactly what the rules are given. Do it
  in the frame function, so tests record too. A tick without `Input` has no input and a replay stops there.
- The start value and the input must survive JSON: **exported fields**, plain values. An unexported field is silently
  not recorded and the replay goes another way. A function, a channel or a NaN is refused: `Dump` returns an error with
  the tag `TagTapeEncodeFailed` (after writing the rest), and so does the read of that take or tick.
- Passing a slice that the game reuses is fine: the value is copied at once.
- Inputs of ticks that follow each other are stored once **when they are equal as JSON**. A held key costs nothing. A
  stick, or the direction that a bot works out, differs in its last decimals in every tick and is a new entry in every
  tick. **Round such numbers to two decimals where the page or the bot makes the input, before the rules get it**, so
  that the rules and the tape see the same value: `math.Round(v*100) / 100`. Measured: 85 bytes a tick became 26 in
  `examples/crypt`, and 8.4 KB a second became 2.9 in a larger game. Never round only what goes on the tape.
- A file compresses well: give `Dump` a `gzip.Writer` (17 times smaller in `examples/crypt`), call its `Flush` after
  each `Dump` and its `Close` at the end, and give `Load` a `gzip.Reader`. The command of section 2 reads a packed file
  as it is, also one of a game that was killed before `Close`.
- Record the **inputs of the rules**, not what the device reported: after the page turned keys and sticks into an
  `Input`. Everything else the rules read must come from the start value or be derived (a seeded random source, a fixed
  time step). Never read the clock or an unseeded random source in the rules.
- `Start` and `Input` do nothing on a nil tree. Do not write `if fate != nil` around them.

### 5.2 A test: play it again

```go
rec, err := destiny.Load(file)
if err != nil {
    t.Fatal(err)
}
died := rec.Find("Orc.die.Died")[0]
take := rec.TakeAt(died.Tick)                       // the take in which the leaf grew

var begin Begin
if ok, err := take.ReadStart(&begin); !ok || err != nil {
    t.Fatalf("the take has no start: %v, %v", ok, err)
}
w, tree := newWorld(t, begin.Level, begin.Seed)     // a NEW tree: its tick 0 is take.First

for tick := take.First; tick < died.Tick-60; tick++ { // to a second before the leaf
    var in Input                                    // a NEW variable for every tick
    if ok, err := take.ReadInput(tick, &in); !ok || err != nil {
        t.Fatalf("tick %d has no input: %v, %v", tick, ok, err)
    }
    w.Step(in)
}

if d := take.Diverged(tree); d != nil {             // is this the session that was recorded?
    t.Fatalf("the replay left the recording in tick %d: missing %v, extra %v", d.Tick, d.Missing, d.Extra)
}
// The world is now as it was a second before. Assert its state, or step on with other inputs.
```

- **Always check `Diverged`** after a replay, before you trust the state. Nil means: the same routes, as often, in the
  same ticks. It compares only the ticks the replay has ended.
- The replay runs on a **new tree** that starts with the take. The tree of the recording counts ticks over the whole
  session, so tick `t` of the recording is step `t - take.First` of the replayed world.
- Read each input into a **new variable**. `json.Unmarshal` leaves alone what the JSON does not mention, so a variable
  that is used again keeps a part of the last input.
- The whole take: `for tick := take.First; tick <= take.Last; tick++`.
- `rec.Takes()` lists the takes of a session with several levels. Inputs before the first `Start` are a take without a
  start value (`ReadStart` returns false).
- A `Take` is a copy. A live tree that was just dumped holds no takes: read them from the file.
- The filters (`Only`, `Where`, `During` and the others) return trees without a tape. Call `Takes` and `TakeAt` on the
  tree that `Load` returned.

What a tape cannot do:

- It needs **deterministic rules**. Goroutines in the rules (R6) grow leaves in ticks that are not fixed: `Diverged`
  then reports differences that are not there. Compare sorted routes for such code, as below.
- It **ages**. After a rule changes, the same inputs play out differently, and after a function in a route is renamed
  `Diverged` reports the first such leaf. A tape reproduces a bug in the code that recorded it. When an old tape
  diverges after a change you meant to make, record it again; do not loosen the check.
- There is **no state** in it. Going to a tick plays the take from its start.

### 5.3 Without a tape: compare two runs

```go
recorded, err := destiny.Load(file)
...
again, replay := newWorld(t, levelOne)
play(t, again)                                      // scripted inputs, or a bot

got, want := replay.Routes(), recorded.Routes()
slices.Sort(got)                                    // sorted: leaves of other goroutines have no fixed place
slices.Sort(want)
if !slices.Equal(got, want) {
    t.Errorf("the game took other paths than the recorded one:\n%s\nrecorded:\n%s", replay, recorded)
}
```

- `Load` returns the tree of the lines it could read **and** an error (tag `TagLoadDecodeFailed`, metadata `line`) when
  a line is broken, such as the last line of a game that crashed while writing.
- To log a small tree instead, pass it to `log/slog` as an attribute (`logger.Info("frame", "tree", tree)`). Do not call
  `ToJson` or `json.Marshal` yourself. Unmarshal the logged object into `destiny.TreeJson` and rebuild it with
  `destiny.FromJson`.

### 5.4 Bots: record their games, count them, and play them again

A bot that plays whole games is the cheapest tester a game has. Give every game it plays a tree, write the tree to a
file as a real game does, and use the file in three ways. `TestGamesOfTheBotAreRecordedCountedAndPlayedAgain` in
`examples/crypt/world_test.go` does all of it and passes.

**Record.** The bot's game is recorded like a player's: the same `Start`, the same `Input`, a `Dump` every second.

```go
total := map[string]int{}                           // over all the games
for seed := uint64(1); seed <= 5; seed++ {
    w, tree := newWorldSeed(t, level, seed)
    var file bytes.Buffer                           // or a file in t.TempDir(), kept when the game went wrong
    for w.state == Playing && w.steps < limit {     // a limit: a bot that is stuck must fail the test, not hang it
        w.Step(bot(w))
        if w.steps%60 == 0 {
            if err := tree.Dump(&file); err != nil { t.Fatal(err) }
        }
    }
    if err := tree.Dump(&file); err != nil { t.Fatal(err) }

    rec, err := destiny.Load(bytes.NewReader(file.Bytes()))
    if err != nil { t.Fatal(err) }
    for tag, n := range rec.TagCounts() {
        total[tag] += n
    }
    ...
}
t.Logf("%v", total)
```

**Count.** Read the totals of several games, alone and with several bots, **even when every game ended well**. In two
games these numbers found faults that every test had passed:

| The counts said | It was |
|---|---|
| `Opened 336`, `Closed 318` | two players that used one door in the same step opened and closed it; two bots did it again and again |
| `Calmed 42`, `Scared 39` | a person beside a fire could not be led away: a fault of the rules |
| `Taken 25`, `Dropped 25`; `HandsFull 41` | a bot that was stuck and tried the same thing again |
| `Spotted 96`, `Caught 82` | being seen meant being caught: nothing to play |
| no `Scared`, no `Extinguished` at all | the fire did not matter: the game was over before it reached anybody |

Look for a pair of opposite tags in the hundreds, a refusal in the dozens, a tag that never grows (`Never`), and two
tags that are always equal (`SequelCounts`). Section 4.1 has the questions, says how to make them tests that fail by
themselves, and why a second, clumsy bot must play too. Then find the place with the ticks:
`rec.Find("Door.toggle.Closed")[100].Tick`, or the command of section 2, which reads the files of many games at once.

**Ask why.** A count says what happened too often, never why. Before you print positions by hand, ask the tree:

| The question | Ask |
|---|---|
| Who or what caused it? | `rec.Only("Startled").CountsBy("by")`: the cause is often in the metadata |
| What did this one thing go through? | `rec.Where("animal", 8)`, in order: caught at 28 s, let out by a monkey at 33 s, again and again |
| What happened just before? | `rec.Around("Fence.smash.Broken", 60, 0)` |
| How did a game end that never finished? | `rec.Without("Idle").Last(30)` |
| What came of it, and how soon? | `rec.Sequels("Latched", "col", "Unlatched")`: each time, by whom and after how many ticks |

In one game a monkey opened a gate 57 times in ten missions. The leaves of one gate, in order, showed `Latched` by a
keeper and, five seconds later, `Unlatched` by a monkey, every time: a rule was wrong, and every test had passed.

**Play it again.** Go back into the game with nothing but the file, as in 5.2: no bot decides anything.

```go
down := rec.Find("Firefighter.breathe.Down")[0]
take := rec.TakeAt(down.Tick)
for _, back := range []int{900, 600, 300, 60} {     // 15 s, 10 s, 5 s and 1 s before
    w, tree := replay(t, take, down.Tick-back)      // ReadStart, a new world, ReadInput and Step up to that tick
    if d := take.Diverged(tree); d != nil { t.Fatal(d) }
    t.Logf("%d steps before: at %v with %v of air, holding %v", back, w.crew[0].pos, w.crew[0].air, w.crew[0].holds)
}
```

- **Why record a bot that could simply play again?** Because the bot is what you change next. After you fixed the bot,
  it plays another game, and the one that went wrong is gone. The tape holds the inputs, so the old game plays on the
  new bot's code, for as long as the **rules** are the same.
- It is also the check that the rules are deterministic: play the whole take and compare. `Diverged` must be nil, and
  the end must be the same (a hash of the state, or the fields that matter). Do this in a test for every level.
- From a moment before the leaf, step on with **other inputs** than the recording has, and assert that the leaf does
  not grow (the barrel is cooled, the door stays shut). That is a test of the rule that needed no setup by hand.
- State that a test sets by hand (`w.player.hp = 1`) is not on the tape. A game that is to be replayed is played from
  its start by inputs: a bot, or a script of inputs.
- A bot's directions are numbers with many decimals: round them (5.1), in the bot.
- Give the rules a number that goes up when a rule changes, put it in the start value, and refuse a replay of a
  recording with another number. Otherwise an old file only "diverges", somewhere.
- Do not commit recordings. A test that needs one records it itself, in the same test.
- A person's session is recorded in the same way and is worth more: it holds what no bot would do.

## 6. Checklist before you finish

- [ ] The tree lives in one field and is read in one place: the frame function, which starts with `fate := w.fate.Here()`.
- [ ] Every function that grows a leaf, or calls one that does, takes `fate *destiny.Tree` as a parameter and uses it.
- [ ] `Grow` is called in the function where the outcome happens, not in a helper.
- [ ] Tags are `PascalCase` outcomes from a fixed set, with no `.` or `->`. IDs, positions and counters are metadata.
- [ ] Refusals grow leaves too (`NotReady`, `Occupied`, `TooPoor`).
- [ ] Metadata is passed in one call as `"key", value` pairs of plain values, never pointers to game objects.
- [ ] A function that runs named nodes or states starts with `fate = fate.Branch(name)` and grows the node's result itself.
- [ ] No code calls `Inline` (removed in v0.4.0).
- [ ] No `Here`, `Branch` or `Fork` runs for every tile or every particle in every frame before a cheap check.
- [ ] Work handed to a goroutine gets `fate.Fork()`, called in the parent. Events and timers store a fork, and their
      handlers call `.Here()` on it.
- [ ] `Tick` is called once per frame, at the end of the frame function.
- [ ] The real game leaves the tree nil, or dumps it regularly. There is no `if fate != nil` around `Grow`.
- [ ] A game that records calls `Start` where the world is made and `Input` first in every tick, with values of
      exported fields. A test plays a recording again from its tape and checks `Diverged`.
- [ ] Sticks and bot directions are rounded to two decimals before the rules and the tape get them.
- [ ] A game with a bot has a test that records the bot's games, logs `TagCounts` of them, and plays each again from
      its tape to the same end. You read the counts, and ask why with `CountsBy`, `Where` and `Around` (5.4).
- [ ] The bots' games are played by a careful bot and by a clumsy one, with every number of players, and a test fails
      by itself when an outcome never happens (`Never`) or always ends the same way (`SequelCounts`) (4.1).
- [ ] Leaves carry the ID of what they are about in their metadata (`"orc", o.id`), so that `Where` can follow one thing.
- [ ] A test plays the same game with a tree and with a nil tree and compares the results.
- [ ] Run `destiny routes -missing -check ./...` (§4.3). Inspect routes from both tests and main and report
      any remaining inventory gaps. Check metadata and resulting state in the tests.
- [ ] **Every route that the game can take has a test** that asserts the whole route, every value of its metadata and
      the state afterwards. The test package has the ledger of 4.3, every tree is watched (the bots' too), and
      `go test` passes with it: no route without a test, no tag that no test grows.
- [ ] Every leaf carries the parameters of its decision and its result in its metadata (R7).
- [ ] Every cause of an outcome, every refusal and every side of every decision has its own test, with values at the
      edge. The table of kinds in 4.3 was gone through, and no kind was left out to save work.
- [ ] Every function that moves a body grows `Blocked` in every frame in which the body is stopped, with who, by what
      kind of thing, where, and where the body stands afterwards. No field remembers a contact for the tree (R13).
- [ ] The kinds of things that stop a body are a list beside the rules. A test of the bots' games fails when one of them
      never stopped anybody, or when a function that moves a body was never stopped (4.1).
- [ ] A test in the package that draws fails for a thing that is drawn standing on the floor and is neither solid nor in
      the list of what is walked through, with its reason (4.1).
- [ ] A test checks after every step of the bots' games that no body stands in what is solid (4.3).
- [ ] The spec says for every thing whether it stops bodies, and whether bodies stop each other.
- [ ] Tests print the tree on failure, and pair every "did not happen" with a check that the names are right.
- [ ] Tests of code that uses goroutines sort the routes before comparing.
