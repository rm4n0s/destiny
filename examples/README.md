# Examples

Two small 3D games made with [Glutter](https://github.com/rm4n0s/glutter) that grow a `destiny` tree, and the tests that ask the tree which paths a game took.

This directory is a Go module of its own (`github.com/rm4n0s/destiny/examples`), so that `destiny` itself does not depend on Glutter. It uses the `destiny` of the parent directory through a `replace` line in `go.mod`.

```
cd examples
go test ./...        # the rules of both games, and their pages on Glutter's test harness (no window, no GPU)
go run ./crypt       # needs Go 1.27 and a GPU renderer
go run ./bastion
```

| Game | What it is | What it shows of destiny |
|---|---|---|
| [`crypt`](crypt) | A dungeon: kill three orcs with a sword, the door opens a second later, walk out. | `Here` at the frame function; a behaviour tree named with `Branch`; the chain of consequences of one swing; three orcs through the same code, told apart by metadata; an event handled in a later frame and a timer, carried with `Fork`; `Tick` and timing across frames; the tape (`Start`, `Input`), with which a test plays a recorded game again to a second before an orc died; the games of a bot, recorded, counted (`TagCounts`) and played again without the bot. |
| [`bastion`](bastion) | A tower defence: build towers, beat three waves of creeps. | A state machine named with `Branch`; path-finding on another goroutine and its answer coming back, both carried with `Fork`; leaves of another goroutine in tests. |

Both games:

- keep their rules in `world.go`, with no window, and pass the tree down as an argument from `World.Step`;
- use [`rm4n0s/errors`](https://github.com/rm4n0s/errors) for what can fail (a level or a script of waves that cannot be read, a recording that cannot be written), and test the routes of those errors;
- have a bot that plays a whole game, which the tests use and which plays in the window with `B`;
- record the tree to a file when asked, with the shared package [`record`](record), and never hold more than a second of it in memory;
- print the tree of the last five seconds with `T`.

| Environment | Effect |
|---|---|
| `CRYPT_RECORD=<file>`, `BASTION_RECORD=<file>` | record the tree of the game in the file, a line of JSON every second; without it the tree is nil and nothing is recorded |
| `CRYPT_DEMO=1`, `BASTION_DEMO=1` | the bot plays from the start |

The tests to read first:

- `crypt/world_test.go`: `TestASwingThatKillsStartsAChain`, `TestTheMindOfAnOrc`, `TestTheLastKillOpensTheDoorAMomentLater`, `TestARecordedGameIsPlayedAgain`, `TestTheTapeOfAGameBringsBackAnyMomentOfIt`, `TestGamesOfTheBotAreRecordedCountedAndPlayedAgain`.
- `bastion/world_test.go`: `TestATowerThatClosesTheWayIsTakenBack`, `TestWithoutTowersTheBaseFalls`, `TestATowerShootsWhatComesNear`.
- `crypt/game_test.go` and `bastion/game_test.go`: the same trees, grown by the real page with Glutter's ticker above it.

`go test -run TestAWholeGame -v ./...` prints the tree of a whole game of each.
