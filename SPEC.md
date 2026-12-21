# destiny — specification

This describes the package as it is implemented. [README.md](README.md) is the introduction and [AI_GUIDE.md](AI_GUIDE.md) the rules for using it. The section *Decisions* lists the decisions that were open in the first draft and what was chosen.

## Purpose

`github.com/rm4n0s/errors` lets a test check that an error happened along a specific execution path. `destiny` does the same for things that are not errors.

A game has few errors but many outcomes. Each outcome is reached through a chain of decisions in the code. `destiny` records the outcomes together with the path that led to each one, so a test can assert which paths were taken.

| | `errors` | `destiny` |
|---|---|---|
| What is recorded | one error | many outcomes per run |
| Shape | one path (a route) | a tree: many paths that share their beginnings |
| How it travels | returned as an `error` value | a `*Tree` handle passed down as an argument |
| What a test checks | `err.HasRoute(...)` | `tree.HasRoute(...)` for one path, `tree.Routes()` for the shape |

## Concepts

**Tree.** The collector. Code under test adds leaves to it while it runs. A `*Tree` value is a handle: several handles grow on the same tree from different places.

**Leaf.** One outcome: a tag, optional metadata, the tick it grew in, and its path.

**Path.** The steps from the root of the tree to where a leaf grew. A step is a function on the call stack or a name given by `Branch`. Identical paths are stored once and shared by their leaves.

**Route.** A path as text, followed by the tag of a leaf:

```
Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth
```

Steps are joined by `->`. A method is `StructName.FuncName` (the `*` of a pointer receiver and type arguments are removed), a function is `FuncName`, a closure is `Outer.func1`. Package names do not appear. The tag follows the last step after a `.`.

**Tick.** One frame. `Tick()` ends the current one. Every leaf holds the number of the tick it grew in, from 0.

**Tape.** What a deterministic game needs to play a session again: how each part of it started, and the input of every tick. It is recorded beside the leaves and written with them.

**Take.** A part of a session that starts from nothing: one level, one match. It begins with `Start` and covers the ticks until the next `Start`.

## API

```go
func NewTree() *Tree

func (t *Tree) Grow(tag string, metadata ...any)
func (t *Tree) Here() *Tree
func (t *Tree) Branch(name string) *Tree
func (t *Tree) Fork() *Tree
func (t *Tree) Tick() int

func (t *Tree) HasRoute(route string) bool
func (t *Tree) Routes() []string
func (t *Tree) Counts() map[string]int
func (t *Tree) TagCounts() map[string]int
func (t *Tree) CountsBy(key string) map[string]int
func (t *Tree) Find(route string) []*Leaf
func (t *Tree) Sequels(from, same string, to ...string) []Sequel
func (t *Tree) SequelCounts(from, same string, to ...string) map[string]int
func (t *Tree) Never(routes ...string) []string
func (t *Tree) Ends(ends ...string) (missing, extra []string)
func (t *Tree) Only(route string) *Tree
func (t *Tree) Without(route string) *Tree
func (t *Tree) Tagged(tags ...string) *Tree
func (t *Tree) Where(key string, values ...any) *Tree
func (t *Tree) During(first, last int) *Tree
func (t *Tree) Around(route string, before, after int) *Tree
func (t *Tree) First(n int) *Tree
func (t *Tree) Last(n int) *Tree
func (t *Tree) Filter(keep func(*Leaf) bool) *Tree
func (t *Tree) Leaves() []*Leaf
func (t *Tree) Len() int
func (t *Tree) String() string

func (t *Tree) Start(v any) // begins a take at the current tick
func (t *Tree) Input(v any) // the input of the current tick
func (t *Tree) Takes() []*Take
func (t *Tree) TakeAt(tick int) *Take

type Sequel struct {
    Leaf, Next *Leaf // Next is nil when nothing followed
    To         string
}
func (s Sequel) Ticks() int

type Take struct{ First, Last int }
func (k *Take) ReadStart(into any) (bool, error)
func (k *Take) ReadInput(tick int, into any) (bool, error)
func (k *Take) Diverged(replay *Tree) *Divergence

type Divergence struct {
    Tick           int
    Missing, Extra []string
}

func (t *Tree) Dump(w io.Writer) error
func Load(r io.Reader) (*Tree, error)
func (t *Tree) ToJson() *TreeJson
func FromJson(tj TreeJson) *Tree
func (t *Tree) LogValue() slog.Value

type Leaf struct {
    Tag      string
    Metadata map[string]any
    Tick     int
}
func (l *Leaf) Route() string
func (l *Leaf) HasRoute(route string) bool
func (l *Leaf) StackFrames() []StackFrame // root first

type StackFrame struct{ FuncName, StructName, PackageName string }
type PathJson   struct{ Route string; StackFrames []StackFrame }
type LeafJson   struct{ Tag string; Path int; Tick int; Metadata map[string]any }
type StartJson  struct{ Tick int; Value json.RawMessage }
type InputJson  struct{ Tick int; Repeat int; Value json.RawMessage }
type TreeJson   struct{ Paths []PathJson; Leaves []LeafJson; Starts []StartJson; Inputs []InputJson }

const (
    TagDumpEncodeFailed = "DumpEncodeFailed"
    TagDumpWriteFailed  = "DumpWriteFailed"
    TagLoadDecodeFailed = "LoadDecodeFailed"
    TagTapeEncodeFailed = "TapeEncodeFailed"
    TagTapeDecodeFailed = "TapeDecodeFailed"
)
```

The only dependency is `github.com/rm4n0s/errors`, for the errors of `Dump`, `Load` and the tape.

## Paths

Every handle has a **base**: a path, and the call stack of the call that made the handle. The base of the handle that `NewTree` returns is the empty path and the stack of `NewTree`.

Every growing call captures the call stack of its caller. What that stack **adds** is the functions on it that are not on the stack of the base: the two stacks are compared from the outermost function inwards, by function name, and what is left after their common beginning is added. Functions of the Go runtime (`goexit`, `main`, `gopanic`) and of package `sync` (`WaitGroup.Go`, `Once.Do`) are left out of every stack.

| Call | Path of the result |
|---|---|
| `Grow` | base path + what the stack adds. A leaf always has a step: when both are empty, the function that called `Grow`. |
| `Fork` | base path + what the stack adds. |
| `Branch(name)` | base path + what the stack adds, with its last function (the caller of `Branch`) replaced by `name`. When the stack adds nothing, `name` is appended. |
| `Here` | base path + the caller of `Here`, and nothing else of the stack. |

`Fork`, `Branch` and `Here` return a handle whose base is that path and the stack of the call.

Consequences:

- **Root.** With only `NewTree` and `Grow`, routes start with the functions that the function that called `NewTree` calls. When that function has returned, routes start below the deepest function shared by the stack of `NewTree` and the stack of `Grow`. With nothing shared (another goroutine), the route is the whole stack. In a test this is the test function, whether the tree was made in it or in a helper it called.
- **The same for every reader.** A path depends only on where the leaf grew and through which handle. A test, a helper, `fmt` and `slog` all see the same routes. (`errors` cuts a route at whoever calls `Route()`.)
- **`Here` at the frame function** makes the routes start with that function wherever it is called from: a test, the page of a game, or the scheduler of an engine.
- **`Branch` in a function that calls itself** (a scene graph, a behaviour tree) replaces each call by the name of its node: `World->Level1->Door3` instead of `Node.update->Node.update->Node.update`. Called again in the same function on the handle it returned, it nests names: `Guard->Chasing`.
- **`Fork` to a goroutine** (called in the parent): the stack of the goroutine shares nothing with the stack of the fork, so all of it is added after the path of the fork. `World.plan->World.think.PathFound`.
- **`Fork` to a later moment** on the same goroutine (an event queue): the functions that were already running when `Fork` was called are shared, so only the handling functions are added. `World.step->World.physics->World.overlap->World.dispatch->World.onEnter.DoorOpened`.
- **`Here` on a fork** adds the handler alone, whatever dispatched it: `...->Quest.onKill->Door.onQuestCompleted.Unlocking`.
- A fork used in the function that made it adds nothing.
- **A function that only organizes code** is in the routes like any other: `World.Step->World.play->Thief.act`. See *Functions that only organize*.

Paths are interned: the same call stack through the same handle is one path object, found by a hash of the program counters and compared exactly. `Fork`, `Branch` and `Here` return the same handle every time they are called at the same place through the same handle, and allocate nothing after the first time. Names are resolved from program counters once per path, on the first query.

The table of paths is bounded by the code: it stops growing when every path has been taken. This holds only while tags and `Branch` names come from a fixed set. An ID in a name would add a path per entity, forever.

The call stack is captured whole, however deep, by every growing call: `Grow`, and also `Here`, `Branch` and `Fork`, whether a leaf grows through their handle afterwards or not. Up to 64 frames it is captured without allocating. A handle that is made for every tile of a map in every frame is paid for in every frame; a function makes its handle after the check that returns early.

## Functions that only organize

Every function between the frame function and a `Grow` line is in the route: one that decides something, and one that only organizes code (the body of a frame function that was moved into its own function, a loop over entities, a helper that does bookkeeping before it grows a leaf). Nothing leaves a function out.

So routes change when code is moved or a function is renamed, and tests that name those routes fail although the program behaves as before. That is accepted (decision 11). What keeps it cheap:

- A test asserts the whole route (decision 21), so a function that is added above fails it. The failing tests print the new routes; when the state they assert beside the route is as before, the game is as before, and the routes in the tests are updated.
- `Ends` compares only the ends of routes, for tests in which the way to the rules is not the point.
- A function whose name must not matter gets a name that stays, with `Branch`.
- A helper that several causes share comes after its cause in the route, so the cause can still be named: `breathe->fall.Down`, `scorch->fall.Down`.

`Inline`, which v0.2.0 and v0.3.0 had, left the calling function out of the routes grown through the handle it returned. It was removed in v0.4.0. A program that calls it does not compile; without the call, the function is in the routes. On disk nothing changed: a dump holds the steps of each path, so a recording made with `Inline` loads as it was written.

## Growing

- `Grow(tag, metadata...)` stores a leaf with the tag, the metadata, the current tick and the interned path. Function names are not resolved.
- Metadata is a list of key-value pairs, as in `errors` and `log/slog`. A value without a string key before it is stored under `"arg<index>"`; a key without a value is stored as `nil`. A leaf without metadata has a nil map.
- The leaf keeps the values it is given. Callers pass plain values, not pointers to objects that change.
- Leaves keep the order in which they grew. A path taken twice has two leaves.

## Nil tree

Every method works on a nil `*Tree`. `Grow`, `Tick`, `Start` and `Input` do nothing; `Here`, `Branch`, `Fork`, the filters (`Only`, `Without`, `Tagged`, `Where`, `During`, `Around`, `First`, `Last`, `Filter`), `Takes` and `TakeAt` return nil; reads return nothing (`Counts`, `TagCounts`, `CountsBy` and `SequelCounts` an empty map; `Never` all the routes it was given; `Ends` all the ends as missing); `String` returns `(empty tree)`; `Dump` returns nil. A game that does not record leaves its tree nil.

The cost of `Grow` on a nil tree is a nil check, plus whatever the Go compiler does to pass the arguments: a number passed as metadata is boxed, which allocates 8 bytes.

## Reading

All reading methods read the whole tree, whichever handle they are called on.

**`HasRoute(route)`** is true when the route of some leaf contains the given route as a part that starts and ends at a separator. `.` and `->` are both separators, so a struct name, a function name, a `Branch` name and a tag each count as one name.

For the leaf `Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth`:

| Given route | Matches |
|---|---|
| `Game.Tick->EnemyAI.decide->EnemyAI.flee.LowHealth` | yes |
| `EnemyAI.flee.LowHealth` | yes |
| `decide->EnemyAI.flee` | yes |
| `LowHealth`, `.LowHealth` | yes |
| `Tick->EnemyAI` | yes |
| `flee.Low` | no: `Low` is only part of the name `LowHealth` |
| `Tick->Enemy` | no: `Enemy` is only part of the name `EnemyAI` |
| `Game.Tick->EnemyAI.flee` | no: a step in the middle cannot be left out |
| empty string | no |

(`errors` uses a plain substring test, in which `flee.Low` would match.)

**`Routes()`** returns each different route once, in the order it first grew. It describes the shape of the tree: comparing it with a list of expected routes checks both what happened and that nothing else did.

**`Counts()`** returns how often a leaf grew along each route: a map whose keys are the routes of `Routes`. **`TagCounts()`** returns how often each tag grew, along whatever route. Both count the leaves that the tree holds: all of them on a tree that `Load` returned, those since the last `Dump` on a tree that records. On a part of a tree: `tree.Only("Barrel.explode").TagCounts()`. Counted over many games they show what never happens and what happens far too often, which no single assertion asks about.

**`CountsBy(key)`** returns how often each value stands under a key of the metadata: by whom, of which kind, at which place. Leaves without the key are not counted. A key of the result is the value as text: a string as it is, anything else as the JSON that `Dump` writes for it, so `3` and `3.0` are both `"3"`. On one outcome: `tree.Only("Elephant.startle.Startled").CountsBy("by")`.

**`Find(route)`** returns the leaves whose route matches, in the order they grew: to count, to read metadata, to compare ticks.

**`Sequels(from, same, to...)`** asks what came of each leaf along the route `from`. For each of them, in the order they grew, it gives the first leaf that grew after it (in a later tick, or later in the same one) along one of the routes `to`; `To` names the first of the routes `to` that this leaf is along. `same` is a key of the metadata: only a leaf with an equal value under it follows, compared as `Where` compares, and a leaf along `from` without the key is left out. With `same` empty any leaf follows. Without routes `to` the next leaf of any kind follows, and `To` is its tag. A sequel does not cross the start of a take: the tree takes the ticks at which `Start` was called from its tape, so a tree that a filter returned, which has no tape, looks on. Each leaf is answered by itself, so one leaf can be the `Next` of several. `Sequel.Ticks` is the ticks between the two, and -1 when nothing followed. **`SequelCounts`** counts the values of `To`; the key `""` counts the leaves that nothing followed.

**`Never(routes...)`** returns those of the routes along which no leaf grew, in the order given. A tag is a route, so a game hands it the list of its tags.

**`Ends(ends...)`** compares the routes of `Routes` with ends: an end matches a route that ends with it, from the start of a name (the start of the route, or after `.` or `->`). It returns the ends that match no route, in the order given, and the routes that no end matches, in the order of `Routes`. An empty end matches nothing. One end may match several routes.

**Filters** return a new tree with a part of the leaves, in the order they grew. The result is a copy: leaves grown later on either tree do not appear on the other. They combine, each cutting what the one before it left: `tree.Only("Door").Where("col", 15).During(60, 120).Routes()`.

| Filter | Keeps the leaves |
|---|---|
| `Only(route)` | whose route has the given route (as `HasRoute`) |
| `Without(route)` | whose route does not have it. An empty route matches nothing, so `Without("")` keeps all |
| `Tagged(tags...)` | with one of the tags, whatever their route. No tag keeps none |
| `Where(key, values...)` | whose metadata has the key and, when values are given, one of them under it |
| `During(first, last)` | of the ticks from `first` to `last` inclusive |
| `Around(route, before, after)` | that grew at most `before` ticks before a leaf of the route, in its tick, or at most `after` ticks after it. Negative numbers count as 0 |
| `First(n)`, `Last(n)` | the first or the last `n`; all when there are fewer, none for `n` below 1 |
| `Filter(keep)` | that `keep` accepts. A nil `keep` accepts all |

`Where` compares values as the JSON that `Dump` writes, so that a tree that records and the tree that `Load` makes of its file give the same answer: `3`, `int64(3)` and `3.0` are equal, a struct equals the map it loads as, `"3"` is not `3`, and a value that JSON cannot hold is compared as its text (`fmt.Sprint`), which is what `Dump` writes for it. `Filter` gets the leaves as they are: on a loaded tree the numbers of the metadata are `float64`.

`Around` is for what led to something and what came of it: `tree.Around("Barrel.explode", 60, 0)` is the second before each explosion. `Tagged` with the leaves in order tells a story; `Where` tells the story of one thing; `Last` shows how a game ended.

**`Leaves()`** returns every leaf the tree holds, in the order they grew. Leaves grown on other goroutines are placed where they happened to arrive.

**`String()`** draws the tree, one step or leaf per line, in the order they first grew:

```
Game.Tick
├── EnemyAI.decide
│   └── EnemyAI.flee
│       └── [LowHealth] hp=12
└── Physics.step
    └── [Grounded] x120
```

A leaf is its tag in brackets followed by its metadata, keys sorted. Leaves with the same tag at the same place are one line with their number instead of their metadata.

## Ticks

`Tick()` increments the tick of the tree and returns the new number. A game calls it once at the end of each frame. Leaves grown before the first call are in tick 0.

## Memory, and dumping to disk

The tree is stored as a flat slice of leaves in the order they grew. A leaf is a tag, a metadata map, a tick and a pointer to a shared path. The tree shape is worked out when it is asked for (`String`).

A tree keeps every leaf until `Dump`. That gives three modes:

1. **Off.** The tree is nil.
2. **On, kept in memory.** What tests use. Memory grows for as long as the tree lives.
3. **On, dumped.** The game calls `Dump` from time to time. Memory stays bounded however long the session runs.

`Dump(w)`:

- writes every leaf the tree holds to `w` as one line of JSON, a `TreeJson`, and then forgets them. The line also holds the tape since the last dump (see *The tape*), which is forgotten with the leaves. A tree without leaves and without a tape writes nothing.
- Each line is self-contained: the paths used by its leaves, then the leaves, each with the index of its path. The output can be cut into files between two calls, and a crash loses only what was not dumped yet.
- When the writer fails, returns an error with the tag `TagDumpWriteFailed` (its `OriginalErr` is the writer's error) and the tree keeps the leaves and the tape, in front of what grew meanwhile.
- A metadata value that JSON cannot hold (a function, a channel, a NaN) is written as its `fmt` text.
- Takes the leaves out under the lock and writes outside it, so growing does not wait for the writer. It may be called from another goroutine. Calls to `Dump` are serialized.
- The table of paths is kept across dumps, as is the tick.

`Load(r)` reads any number of such lines into one tree. Paths with the same steps in several lines become one path. When the reader fails or a line is not a dump, `Load` returns the tree of the lines before it together with an error with the tag `TagLoadDecodeFailed` and the number of the line in its metadata. The root of what grows on a loaded tree afterwards is the function that called `Load`.

`ToJson()` returns the same structure without forgetting anything. `FromJson` rebuilds a tree from it. `LogValue()` makes `log/slog` write the tree with the keys `Paths` and `Leaves`, so a logged tree unmarshals into `TreeJson`.

Numbers in the metadata of a tree that went through JSON are `float64`.

Measured (`go test -bench .`, AMD Ryzen 9 6900HX, Go 1.27):

| | |
|---|---|
| `Grow` without metadata, ten calls deep | 1.3 µs, 48 B, 1 allocation |
| `Grow` with one key-value pair | 1.5 µs, 392 B, 4 allocations |
| `Branch`, `Fork` or `Here` at a known place | 0.3–0.7 µs, no allocation |
| `HasRoute` over 6,000 leaves on 20 paths, not found | 0.23 ms |
| `Dump` of 6,000 leaves | 1.9 ms |
| `Input` of two gamepads, once a tick | 1.2–1.4 µs, 3 allocations |
| A recording of `examples/crypt` on disk | 68 bytes a leaf, and 85 bytes a tick for the tape of a player who moves all the time, 26 when the direction is rounded to two decimals; 17 times smaller with gzip |

## The tape

A recording says what happened and in which tick, but it cannot bring a game back to that moment: it holds outcomes, not what the players did. The tape holds what a deterministic game needs to play a session again: how each take started, and the input of every tick. Playing the tape up to a tick restores the state of that tick. A leaf of a recording becomes a place that a test can go to, and a session in which a person met a bug becomes a test case.

### Recording

- `Start(v)` begins a take at the current tick. `v` is what the game needs to begin it again: the level, the players, the seed of its random numbers. Called again in the same tick, it replaces the first. Inputs given before the first `Start` are a take without a start value.
- `Input(v)` stores the input of the current tick: what the rules are given in it. Called again in the same tick, it replaces the first. A tick without a call has no input.
- Both turn `v` into JSON at once. A game may pass a slice that it uses again in the next tick. (Metadata of a leaf is kept as it is given; the tape is not.) Go writes a `float64` so that it reads back as the same number, so the position of a stick survives.
- The values mean nothing to destiny. A game with several sources of input in one tick puts them in one struct.
- Inputs of ticks that follow each other and are equal as JSON are stored once, with their number. A held key costs nothing; a stick that moves is an entry every tick, and so is a direction that a bot works out again in every tick with other last decimals. A game rounds such numbers before it gives them to its rules and to `Input`.
- A value that JSON cannot hold (a function, a NaN) is not kept, and the error is: `ReadStart` of that take and `ReadInput` of that tick return it, and `Dump` writes everything else and then returns it, once. It has the tag `TagTapeEncodeFailed` and the tick in its metadata. In the file the take has no start value, or the tick no input.
- `Dump` forgets the tape with the leaves, so memory stays bounded. A tree that is never dumped keeps an entry for every change of input.
- The filters copy leaves. The tape stays with the tree that recorded or loaded it.

### On disk

`TreeJson` has two fields for the tape, left out when they are empty:

```go
type StartJson struct{ Tick int; Value json.RawMessage }             // no Value: a take without a start value
type InputJson struct{ Tick int; Repeat int; Value json.RawMessage } // Repeat: how many ticks more have the same input
```

A line of `Dump` holds the starts and the inputs since the last dump and stays self-contained. `Load` puts the lines together: equal inputs on both sides of a dump become one run again, and an input for a tick that an earlier line already gave replaces it. A tree with a tape and no leaves writes a line. Files written before the tape load as they did; a destiny without the tape reads the new files and ignores the tape. `ToJson`, `FromJson` and `LogValue` carry the tape too.

### Takes

`Takes()` returns the takes that the tree holds, in the order they began; `TakeAt(tick)` the one that began last at or before a tick, for example `TakeAt(leaf.Tick)`, or nil when none had begun.

- A `Take` is a copy: its start value, the inputs and the leaves of its ticks. What the tree records or forgets afterwards does not change it. A tree that was just dumped holds no takes; the file does.
- `First` is the tick in which the take began, `Last` the last tick of it that has an input (`First-1` when it has none).
- A take covers the ticks up to the one before the next take. The last take covers the ticks up to the last one that holds a leaf or an input.
- The tree counts ticks over the whole session. A game that counts its steps from 0 in each take is at step `tick - take.First`.
- Equal inputs that go on from one take into the next belong to each take for its own ticks.

### Playing it again

destiny does not replay. The game does, with its own rules:

```go
rec, err := destiny.Load(file)
died := rec.Find("Orc.die.Died")[0]
take := rec.TakeAt(died.Tick)

var begin Begin
take.ReadStart(&begin)
world, tree := newWorld(begin.Level, begin.Seed)

for tick := take.First; tick < died.Tick-60; tick++ { // to a second before
    var in Input
    take.ReadInput(tick, &in)
    world.Step(in)
}
```

- `ReadStart` and `ReadInput` fill `into` as `json.Unmarshal` does. They return false when the take has no start value, or the tick has no input or is not a tick of the take. They return an error with the tag `TagTapeDecodeFailed` and the tick in its metadata when the value does not fit.
- Read into a new variable for every tick: `json.Unmarshal` leaves alone what the JSON does not mention, so a variable that is used again may keep a part of the input of the tick before.
- Every method works on a nil `*Take`: the reads return false, `Diverged` returns nil.

### Diverged

`take.Diverged(replay)` compares the take with the tree of a game that played it again. The replay is a tree that started with the take: its tick 0 is the tick `First` of the recording. Tick by tick, the routes with their tags that grew in the recording are compared with those of the replay, for the ticks that the replay has ended (`Tick`) and the take covers. Within a tick the order does not count; how often a route grew does. Metadata is not compared.

It returns nil when they are the same. Otherwise it returns the first tick that differs (a tick of the recording), with the routes that are `Missing` in the replay and those that are `Extra`, sorted, once for every time.

It is the check that a replay is the session that was recorded. A game whose rules are not deterministic, or have changed since, learns in which tick it left the recording.

### Limits

- **Deterministic rules only.** The same start value and the same inputs must give the same outcomes. A clock, random numbers without a seed, the order of a map, or the timing of goroutines in the rules break that. `Diverged` says in which tick, not why.
- **A tape ages with the rules.** After a rule changes, the same inputs play out differently. A tape reproduces a bug in the code that recorded it; it is a weak test for the years after.
- **A tape ages with the names.** A function that was renamed changes its routes, so `Diverged` reports the first tick with such a leaf although the replay is right.
- **The roots must be the same.** The game that recorded and the test that replays must start their routes at the same function: `Here` at the frame function (see *Paths*).
- **No state.** There are no snapshots: going to a tick means playing the take from its first tick. Rules that take a few microseconds a step play ten minutes in a fraction of a second.
- **Goroutines.** Leaves whose tick is not fixed (see *Concurrency*) make `Diverged` report differences that are not there.

## Concurrency

A `Tree` is safe for concurrent use. One mutex guards the leaves, the tick and the table of paths; each path resolves its names once.

Leaves grown on another goroutine arrive in the slice of leaves when that goroutine runs. Their place among the leaves of other goroutines, and the tick they fall in when a frame ends meanwhile, are not fixed. Tests of such code compare sorted routes.

## Event route coverage

Run `destiny routes [flags] [packages]` in a Go project that uses Destiny. The default package pattern is `./...`. The command inventories possible event routes, runs the Go tests and compares them with evidence from that run. It never launches the program's `main` automatically. With `-main-evidence DIR` (repeatable), it reads grow-site evidence from a separately executed instrumented program. Main observations and static paths are listed together and checked against fresh test evidence. The report marks observed main rows explicitly. Existing recording commands continue to read files.

- Report routes reachable from Go test functions and from each `main` separately. List candidate tests by name and location. Follow direct calls and finite function-value targets in the selected code. Resolve local assignments, return values of factories, direct private callback parameters, and entries ranged over literal registries. Keep a gap when the targets cannot be determined. Keep the call chain from the entry point even when the recorded route starts later, for example at `Here`. A test of an inner function alone cannot check a longer recorded route. Distinguish grow sites in different packages even when their route strings agree.
- A route is **checked** when a test grew it and successfully asked for the whole route on that live leaf. **Ran** means a leaf grew without such a query. **Not run** means the source admits that route but no matching leaf was seen. Keep runtime routes even if the source analysis missed them. An exact query is evidence that a test asked for a route. The test author remains responsible for checking the answer, metadata and resulting state.
- Report source locations, sites no test reaches, dynamic tags and paths that static analysis cannot enumerate, and any cutoff. Inspect indirect and interface calls reachable from a main whose dependency closure imports Destiny even if no direct path reaches Grow. Limit warnings to calls whose argument types can carry a tree or whose signatures match locally known event-producing callbacks or methods. Report candidate returned callbacks at invocation boundaries. Recognize private read-only string arrays and finite tag-returning functions. Compare each value at its grow site against live test evidence. For an array indexed by an unchanged parameter or one of its fields, including a conventional bounds-checked enum mapper, correlate each direct production call with its constant argument. Require a live whole-route query at that exact immediate caller site as well as the tag. Report all unresolved arguments, ambiguous caller sites and missing caller evidence. Enumerate source-call obligations independently of the unbounded upstream paths through a finite dispatcher. When there are many open calls, report their total and the nearest examples per main entry point. Flag multiple Grow calls on a source line because runtime evidence identifies the line. An incomplete inventory cannot prove complete coverage. Preserve real names from `Branch`, `Here` and `Fork` in runtime evidence.
- Test instrumentation is enabled only for the coverage run through the `destiny_routes` build tag. Never modify the target's files or require a special tree in its tests. Keep test diagnostics separate from the report. A failed test run cannot certify coverage.
- Provide text and machine-readable JSON, a missing-only view that leaves totals unchanged, and `-check` to fail on gaps or an empty or incomplete inventory. Checking a route in this command complements the guide's test ledger and bot scenarios.

## Not included

- No `error` interface, `Is`, `Unwrap`, `OriginalErr` or message on a leaf. A leaf is a tag and metadata.
- No typed value on a leaf. A value goes into the metadata.
- No package-level default tree. The tree is passed explicitly.
- No automatic dumping and no background goroutine. `Grow` never touches the disk; the game calls `Dump` when it chooses.
- No limit on the number of leaves. A tree that is never dumped grows until memory runs out.
- No replaying and no state of the game. The tape holds what the game was given; the game plays it again with its own rules.
- No wrapper that recovers panics (`errors.AsyncRecover`).

## Decisions

The first draft left these open. What was chosen, and why:

1. **Go call stack or named nodes?** Both. The call stack is the default, and `Branch` puts a name in place of the function that runs a node. Without it the behaviour tree of `examples/crypt` reads `run->run->run`.
2. **How does game code reach the tree?** It is passed down explicitly, as an argument. A handle carries names and carried paths, so growing through a global would lose them. A global would also stop tests from running in parallel.
3. **The root rule.** Fixed by where the tree was made and through which handle a leaf grew, not by who reads the route. `Here` was added so that a frame function called by an engine has the same routes as one called by a test: found when the first page test of `examples/crypt` showed Glutter's ticker and scheduler in every route.
4. **Matching.** Whole names only.
5. **What a leaf carries.** A tag and metadata.
6. **Ticks.** The tree knows about frames (`Tick`, `Leaf.Tick`, `During`).
7. **Automatic dumping.** No. The game calls `Dump`.
8. **Queues and timers.** `Fork` carries a path to a later moment as well as to a goroutine.
9. **Things that must not happen.** `Routes` lists each route once so that a test can compare the whole shape, and the filters cut the tree to the part a test is about.
10. **`sync` in routes.** Frames of package `sync` are dropped like those of the runtime, so `wg.Go(func() {...})` and `go func() {...}()` give the same route.

Decided after the first release:

11. **Leaving a function out of the routes.** No. `Inline` did it from v0.2.0, by the function itself, with a handle, and was removed in v0.4.0. A game built on it showed what it cost: it was called at the top of helpers that run for every tile and every person in every step, and its walks of the call stack were more than half the time of a recorded step; its rule, never in a function that decides something, did not hold in practice, where helpers that decide and grow the leaf of their caller used it too; and what it prevented, tests that fail after code was moved, is a false alarm that the owner of this package would rather have than a second kind of function. Tests that name the end of a route do not have it.
12. **Going back to a moment of a recording.** A tape of start values and inputs beside the leaves (since v0.3.0), and no snapshots of state: destiny cannot know the state of a game, and a deterministic game derives it from its inputs. Within that: a session is cut into takes, because one tree usually lives through a menu and several levels; a value becomes JSON at once, which is safe with slices that are used again and finds equal inputs by comparing bytes; `Diverged` compares routes and how often they grew, not metadata, whose numbers come back from JSON as `float64`.
13. **Counting.** `Counts` and `TagCounts` (since v0.4.0). In two games the most useful question to a tree was not whether a route grew but how often everything did, over many games of a bot: a door that was opened and closed three hundred times in games that all ended well. It was written by hand each time.
14. **A command.** `cmd/destiny` (since v0.4.0) prints the leaves of a file with their ticks, or the counts of its routes. Finding the tick of a leaf is the first step of every replay, and should not need a program.
15. **Asking by metadata.** `Where`, `CountsBy` and the other filters (since v0.5.0). In a third game the counts said what happened too often and never why. The reason was in the metadata and in the order of the leaves: who startled the elephants (`CountsBy`), what one tiger and one gate went through (`Where`, `Tagged`), what came just before a fence broke (`Around`), how a game that hung ended (`Last`). Each of these was a small program written for the occasion. Values are compared as JSON because the question is asked of recordings as often as of live trees. The filters stay methods that return trees, so that everything that reads a tree reads a part of one.
16. **The command cuts, and reads packed files.** Since v0.5.0 `cmd/destiny` has a flag for each filter and `-by KEY` for `CountsBy`, and reads a file that was written through gzip. A game that records should pack (a recording became twenty times smaller), so a command that reads only plain files is always one step short. A packed file that was flushed and never closed, of a game that was killed or still runs, is read to its last flush without an error; one that is cut anywhere else is printed as far as it goes and is an error. `Load` itself does not unpack: it reads a reader, and the game that packed the file wraps it.
17. **Questions about whole games.** `Sequels`, `SequelCounts` and `Never` (since v0.6.0). A fourth game was built twice, once with this package and once without. A tree added to the second build afterwards found two faults that its tests had passed, both by questions that had to be programmed by hand each time: what came of each `Spotted` for the same thief (caught 412 times, never lost), and which outcomes never happened in 108 games. Both are now one call, so that they can stand in a test that fails by itself. A sequel stays within a take because several games are played on one tree.
18. **Ends.** `Ends` (since v0.6.0) compares the ends of routes. In the first build of that game, moving the body of one function made 34 of 102 tests fail with no fault: they compared routes from the root. In the build without this package no test failed. Every game had written its own helper to compare ends.
19. **The command reads many files, and asks the new questions.** Since v0.6.0 `cmd/destiny` takes several files and adds their counts, with `-tags`, `-from`/`-to`/`-same` and `-never`. The faults were found in the sums over dozens of games, and one file a game is how they are recorded. The last argument is a route when no file has that name, so that `destiny FILE ROUTE` still works.
20. **The guide leads with watching.** The same comparison showed what the package is for: its tests of single rules noticed a changed number about as often as tests of state alone (23 of 25 against 20), and broke far more often. What only the tree gave was the count over whole games, and the cause in a route. The guide says so first, told tests in v0.6.0 to assert state (changed by decision 21), and shows how a game that exists gets a tree with one `Grow` in the helper that tells its events.
21. **Every route has a test (v0.6.1).** The guide of v0.6.0 told tests to assert state and to name a route only where the cause matters, because whole routes break when code moves. The owner decided otherwise: every route that a game can take is tested, with its whole route, every value of its metadata and the state afterwards, and the work of updating the tests after a refactoring is accepted. A leaf therefore carries the parameters of its decision and its result. Because nobody tests everything unprompted, the guide gives the test package a ledger that fails the run when a route grew that no test asserted. It is a recipe in the guide and not a part of the package.
22. **A body that is stopped grows a leaf, in every frame (v0.6.2).** In one game the thieves walked through the pedestals and the statues: its spec said that only walls stop a body, so no test and no tree could object, and it was seen by playing. No game had a tag for a collision, only for the contacts that a rule was about (a guard that catches, a fence that breaks). The guide now names what a tree does not see (a rule that nobody asked for, state that is not an outcome, the picture against the rules) and has R13: the function that moves a body grows `Blocked` with what stopped it. The owner decided that the leaf grows in every frame of a contact and not only in the first, and accepts the size of the tree: the count is then the time for which the body was stopped, and no state is kept for the sake of the tree. The bots' games check that every solid kind of thing stopped somebody and that every function that moves a body was stopped; a test in the package that draws checks that every thing that is drawn standing is solid or listed as walked through, with its reason; a test of state checks that nobody stands in what is solid. These are recipes in the guide. The code of the package did not change.
