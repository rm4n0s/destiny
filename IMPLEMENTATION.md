# Destiny implementation steps

## Event route coverage for Go

The contract is in [SPEC.md](SPEC.md#event-route-coverage). Work in this module. The separate `examples` module uses a local replacement for Destiny.

1. **Inventory possible routes.** Use the Go toolchain's active files and types. Follow direct calls from tests and `main`, keeping the two origins separate. Resolve receiver methods, aliases and constant tags. Report grow sites outside test reach, dynamic paths and bounded searches. Test two callers of one tag and a branch no test takes.
2. **Collect evidence.** Run the selected Go tests once without the result cache. Observe real leaves and successful whole-route queries on those leaves in the instrumented build. Verify that shorter queries, unrelated trees, loaded recordings and production queries cannot confer coverage. Keep the uninstrumented library's allocation and concurrency guarantees.
3. **Compare and report.** Join by grow site and exact route. Show checked, ran and not run, plus unresolved sites. Provide human and JSON output, a missing-only view, and a check for automation. Exercise a passing suite with gaps, a repaired suite and a failing suite. Keep the existing recording command working.
4. **Teach the workflow.** Add a runnable example, update README and the AI guide, and put contributor instructions in AGENTS.md. Run formatting, vet, race tests, a CGO-disabled build and the command against the example and a real consumer. Record limitations alongside the command.

## Follow-up verification (v0.7.1)

5. Report indirect and interface boundaries reachable from main even when no direct path reaches a Grow call. Report ambiguous same-line Grow sites. Verify with a fixture that calls an interface whose receiver holds a tree and contains two same-line events. Run the existing route fixtures and all contributor checks.

6. Summarize large sets of unresolved main calls by entry point and exclude builtins, conversions and directly invoked function literals from indirect-call warnings.

## Main evidence and finite tag domains (v0.8.0)

7. Eliminate unrelated main roots using their actual dependency closure. Narrow indirect boundaries to calls which can carry the tree or match known event-producing callables. Attribute returned callbacks to possible indirect invocation sites and leave unknown dispatch visible.
8. Add repeatable `-main-evidence DIR`. Compare exact grow sites and whole paths from an actual tagged program run against fresh test evidence. Keep static possibilities, flag stale/missing evidence and reject evidence from test binaries as main evidence.
9. Recognize package-private read-only arrays of fixed string tags and finite return functions. Show each enumerated value and its independent live route evidence. Preserve a diagnostic where caller-to-tag correlations are unresolved. Test mutation, missing values, complete and incomplete main evidence.
