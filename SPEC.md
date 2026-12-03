# destiny — specification

This describes the package as it is implemented. [README.md](README.md) is the introduction and [AI_GUIDE.md](AI_GUIDE.md) the rules for using it. The last section lists the decisions that were open in the first draft and what was chosen.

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
func (t *Tree) Find(route string) []*Leaf
func (t *Tree) Only(route string) *Tree
func (t *Tree) During(first, last int) *Tree
func (t *Tree) Leaves() []*Leaf
func (t *Tree) Len() int
func (t *Tree) String() string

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
type TreeJson   struct{ Paths []PathJson; Leaves []LeafJson }

const (
    TagDumpEncodeFailed = "DumpEncodeFailed"
    TagDumpWriteFailed  = "DumpWriteFailed"
    TagLoadDecodeFailed = "LoadDecodeFailed"
)
```

The only dependency is `github.com/rm4n0s/errors`, for the errors of `Dump` and `Load`.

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

Paths are interned: the same call stack through the same handle is one path object, found by a hash of the program counters and compared exactly. `Fork`, `Branch` and `Here` return the same handle every time they are called at the same place through the same handle, and allocate nothing after the first time. Names are resolved from program counters once per path, on the first query.

The table of paths is bounded by the code: it stops growing when every path has been taken. This holds only while tags and `Branch` names come from a fixed set. An ID in a name would add a path per entity, forever.

The call stack is captured whole, however deep. Up to 64 frames it is captured without allocating.

## Growing

- `Grow(tag, metadata...)` stores a leaf with the tag, the metadata, the current tick and the interned path. Function names are not resolved.
- Metadata is a list of key-value pairs, as in `errors` and `log/slog`. A value without a string key before it is stored under `"arg<index>"`; a key without a value is stored as `nil`. A leaf without metadata has a nil map.
- The leaf keeps the values it is given. Callers pass plain values, not pointers to objects that change.
- Leaves keep the order in which they grew. A path taken twice has two leaves.

## Nil tree

Every method works on a nil `*Tree`. `Grow` and `Tick` do nothing; `Here`, `Branch`, `Fork`, `During` and `Only` return nil; reads return nothing; `String` returns `(empty tree)`; `Dump` returns nil. A game that does not record leaves its tree nil.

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

**`Find(route)`** returns the leaves whose route matches, in the order they grew: to count, to read metadata, to compare ticks.

**`Only(route)`** and **`During(first, last)`** return a new tree with the matching leaves, or with the leaves of the ticks from `first` to `last` inclusive. The result is a copy: leaves grown later on either tree do not appear on the other. They combine: `tree.Only("Door").During(60, 120).Routes()`.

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

- writes every leaf the tree holds to `w` as one line of JSON, a `TreeJson`, and then forgets them. A tree without leaves writes nothing.
- Each line is self-contained: the paths used by its leaves, then the leaves, each with the index of its path. The output can be cut into files between two calls, and a crash loses only what was not dumped yet.
- When the writer fails, returns an error with the tag `TagDumpWriteFailed` (its `OriginalErr` is the writer's error) and the tree keeps the leaves, in front of what grew meanwhile.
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
| `Branch` or `Fork` at a known place | 0.4–0.5 µs, no allocation |
| `HasRoute` over 6,000 leaves on 20 paths, not found | 0.23 ms |
| `Dump` of 6,000 leaves | 1.9 ms |
| A recording of `examples/crypt` on disk | 67 bytes a leaf; 18 times smaller with gzip |

## Concurrency

A `Tree` is safe for concurrent use. One mutex guards the leaves, the tick and the table of paths; each path resolves its names once.

Leaves grown on another goroutine arrive in the slice of leaves when that goroutine runs. Their place among the leaves of other goroutines, and the tick they fall in when a frame ends meanwhile, are not fixed. Tests of such code compare sorted routes.

## Not included

- No `error` interface, `Is`, `Unwrap`, `OriginalErr` or message on a leaf. A leaf is a tag and metadata.
- No typed value on a leaf. A value goes into the metadata.
- No package-level default tree. The tree is passed explicitly.
- No automatic dumping and no background goroutine. `Grow` never touches the disk; the game calls `Dump` when it chooses.
- No limit on the number of leaves. A tree that is never dumped grows until memory runs out.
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
9. **Things that must not happen.** `Routes` lists each route once so that a test can compare the whole shape, and `Only` and `During` cut the tree to the part a test is about.
10. **`sync` in routes.** Frames of package `sync` are dropped like those of the runtime, so `wg.Go(func() {...})` and `go func() {...}()` give the same route.
