# Working on Destiny

- Read [SPEC.md](SPEC.md) for the contract and [IMPLEMENTATION.md](IMPLEMENTATION.md) for the route coverage work. [AI_GUIDE.md](AI_GUIDE.md) teaches consumers how to instrument and test a game. Keep them consistent when changing behavior.
- Work on a feature or fix branch. Keep changes in this repository. The Go module in `examples/` is separate and uses the checkout through its local replacement.
- Keep the library usable with a nil tree, deterministic for a fixed order of leaves, safe for concurrent callers and cheap on a known path. Preserve the recording format and lazy path resolution in normal builds. Keep route collection opt-in.
- Prefer the standard library. Match the existing tagged errors from `github.com/rm4n0s/errors` and cover new failures. Put tests beside the code. Test behavior, exact routes, metadata and resulting state. Sort evidence from concurrent producers.
- For changes to route coverage, exercise actual Go tests in a fixture with known gaps, then check a fully covered fixture. Keep dynamic or unresolved cases visible. Never make a check green by hiding an untested event.
- Run `gofmt -l .`, `go vet ./...`, `go test -race ./...`, `go test -race -tags=destiny_routes ./...` and `CGO_ENABLED=0 go build ./...` from the root. Run relevant example tests from `examples/`. Report anything you could not verify.
