# github.com/rm4n0s/destiny — Guide for AI coding assistants

Read this whole file before writing code that uses this package. Every rule below comes from a mistake that was made while
building the two games in [`examples`](examples).

## 1. Mental model

- A **leaf** is one outcome of the program: a **Tag** (a string such as `"LowHealth"`) plus metadata. It is not a log line.
  A tag names one thing that **happened**.
- `tree.Grow(tag, ...)` records the **call stack at the line where it is called**.
- A **route** is that stack as text, from the root of the tree to the leaf, then the tag:
  `World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged`.
- One run grows many leaves. Their routes share their beginnings, so together they are a **tree**.
- Tests assert **which paths the tree grew**: one path with `HasRoute`, or the whole shape with `Routes`.
- A `*destiny.Tree` is a **handle**. `Here`, `Branch`, `Fork` and `Inline` return new handles that grow on the same tree but from a
  different place. Which handle you grow through decides the route.

So: **pass the tree down as an argument, and grow a leaf in the function where the outcome happens.**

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
(*Tree).Inline() *Tree                          // handle in whose routes the calling function is left out (R11, since v0.2.0)
(*Tree).Tick() int                              // ends a frame; returns the number of the frame that starts (R8)

// Reading (all read the whole tree, whichever handle they are called on)
(*Tree).HasRoute(route string) bool             // did any leaf grow along this route? a part of a route is enough
(*Tree).Routes() []string                       // each different route ONCE, in the order it first grew
(*Tree).Find(route string) []*Leaf              // the leaves along a route, in the order they grew
(*Tree).Only(route string) *Tree                // a copy with only the leaves along a route
(*Tree).During(first, last int) *Tree           // a copy with only the leaves of these ticks, both included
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

## 3. Rules

### R1. Pass the tree down as an argument. Do not reach for a stored tree below a `Here`, `Branch`, `Fork` or `Inline`.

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
- A function that decides nothing and only organizes code is the exception: it calls `Inline` (R11).
- A method with a value receiver and a closure look alike in a route (`Enemy.decide`). Both read correctly.
- Functions of the Go runtime and of package `sync` (`WaitGroup.Go`, `Once.Do`) never appear in a route.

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
- `Branch` at a place the tree has seen before allocates nothing, so calling it for every node in every frame is fine.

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

### R11. Use `Inline` in a function that only organizes code.

`Inline` exists since v0.2.0. With v0.1.0 in `go.mod` it does not compile: keep such code in the function it came from.

Every function between the frame function and the `Grow` line is in the route (R4). When you move code into a helper
that decides nothing, the helper's name enters every route below it and tests fail although nothing changed.
`Inline()` returns a handle in whose routes the calling function is left out.

```go
func (w *World) Step(in []Input) {
    fate := w.fate.Here()
    defer w.fate.Tick()
    w.play(fate, in)
}

func (w *World) play(fate *destiny.Tree, in []Input) {
    fate = fate.Inline()                // first line: play is not in the routes
    for i, t := range w.thieves {
        t.act(fate, in[i])              // pass the new handle down (R1)
    }
}
// World.Step->Thief.act->Thief.use.Stolen      (without Inline: World.Step->World.play->Thief.act->...)
```

Use it in:

- the body of a frame function that was moved into its own function, a loop over entities, a wrapper;
- a closure that captured the handle, in place of a route that reads `Outer.func1`: `fate := fate.Inline()` as its
  first line. A function that was **not given the handle** (a `forEach` that only calls back) cannot be left out;
- the function that a goroutine runs, on the fork it was given (R6);
- a helper that does bookkeeping and grows the leaf **of its caller**:

```go
func (w *World) tell(fate *destiny.Tree, kind EventKind, tag string, kv ...any) {
    fate = fate.Inline()
    w.events = append(w.events, Event{Kind: kind})
    fate.Grow(tag, kv...)               // the route ends in the function that called tell
}
```

Do **not** use it:

- in a function where a decision is made. `EnemyAI.flee`, `Door.unlock`, `Guard.look` belong in the routes: they are
  what the tests are about;
- to make a failing test pass, or to make routes shorter. When a test fails after a refactoring, ask first whether the
  function you added decides something. If it does, the routes changed for a reason: update the tests and the list of
  routes of the project. Only if it does not, add `Inline`;
- in the frame function (that is `Here`, R2), or to give something a name (that is `Branch`, R5). One of the three per
  function.

Rules of use:

- Call it **before anything else** in the function and **reassign** the handle: `fate = fate.Inline()`. Code that goes
  on with the handle it was given, or with a stored tree (R1), still has the function in its routes.
- Add it **in the same commit** that moves the code. The routes, and the tests, then stay exactly as they were. That
  they do is the check that the function decides nothing.
- A leaf grown in the function itself, through the new handle, reads as grown in the caller.
- It does not help with a **renamed** function. A function whose name must not matter gets a fixed name with `Branch`.
- On a nil tree it returns nil, like `Here`, `Branch` and `Fork`.

## 4. Testing with a tree (the reason this package exists)

```go
func newWorld(t *testing.T, level string) (*World, *destiny.Tree) {
    tree := destiny.NewTree()
    w, err := NewWorld(level, tree, 1)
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
```

**The shape of what one thing caused**: cut the tree with `Only`, then compare all its routes.

```go
w.Step(Input{Attack: true})

wantRoutes(t, tree.Only("Player.swingSword"),
    "World.Step->Player.act->Player.swingSword->Orc.hurt.Damaged",
    "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die.Died",
    "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Loot.drop.CommonDrop",
    "World.Step->Player.act->Player.swingSword->Orc.hurt->Orc.die->Quest.onKill.Advanced",
)
```

**A decision table**: one row per situation, the whole tree of one frame per row.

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

**The order of a story**: walk `Leaves()` and keep the tags that matter.

```go
for _, l := range tree.Leaves() {
    switch l.Tag {
    case "Died", "Completed", "Opened", "Escaped":
        story = append(story, l.Tag)
    }
}
```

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

Mistakes to avoid in tests:

- **A check that something did not happen passes for a wrong name too.** `!tree.HasRoute("Dor.update")` is always true.
  Either compare the whole shape with `Routes()` (preferred), or add a positive check that uses the same names:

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
- `Only` and `During` return trees without a tape. Call `Takes` and `TakeAt` on the tree that `Load` returned.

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

## 6. Checklist before you finish

- [ ] The tree lives in one field and is read in one place: the frame function, which starts with `fate := w.fate.Here()`.
- [ ] Every function that grows a leaf, or calls one that does, takes `fate *destiny.Tree` as a parameter and uses it.
- [ ] `Grow` is called in the function where the outcome happens, not in a helper.
- [ ] Tags are `PascalCase` outcomes from a fixed set, with no `.` or `->`. IDs, positions and counters are metadata.
- [ ] Refusals grow leaves too (`NotReady`, `Occupied`, `TooPoor`).
- [ ] Metadata is passed in one call as `"key", value` pairs of plain values, never pointers to game objects.
- [ ] A function that runs named nodes or states starts with `fate = fate.Branch(name)` and grows the node's result itself.
- [ ] A function that only organizes code starts with `fate = fate.Inline()`. No function that decides something does.
- [ ] Work handed to a goroutine gets `fate.Fork()`, called in the parent. Events and timers store a fork, and their
      handlers call `.Here()` on it.
- [ ] `Tick` is called once per frame, at the end of the frame function.
- [ ] The real game leaves the tree nil, or dumps it regularly. There is no `if fate != nil` around `Grow`.
- [ ] A game that records calls `Start` where the world is made and `Input` first in every tick, with values of
      exported fields. A test plays a recording again from its tape and checks `Diverged`.
- [ ] A test plays the same game with a tree and with a nil tree and compares the results.
- [ ] Tests compare whole shapes (`Routes()` on `Only`/`During`), print the tree on failure, and pair every
      "did not happen" with a check that the names are right.
- [ ] Tests of code that uses goroutines sort the routes before comparing.
