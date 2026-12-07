# Contributing to Star Bridge

Thanks for your interest! The game is early, so the [design document](docs/DESIGN.md) is the best place to start. It describes the mechanics, the simulation models, the command language and the roadmap.

## Ground rules

- **Package boundaries matter.** `sim` knows nothing about stations or UI. `game` decides who knows what and never hands ground truth to the UI. `shell` turns text into orders. `ui` only renders. Keep new code on the right side of these lines.
- **Determinism.** All randomness goes through the game's seeded RNG, so a seed plus a command log replays exactly. Don't use the global `math/rand` functions in `sim` or `game`.
- **Physics should be legible.** Prefer simple algebraic relations and per-tick difference equations (no ODE solvers or substeps; see design §5) with documented constants and units (SI internally). Add a test that checks the model against a known result.
- **Design changes go in the doc.** If you change a mechanic, update `docs/DESIGN.md`, and add an entry to its decisions log when it settles a question.

## Workflow

```sh
make fmt    # gofmt
make vet    # go vet
make test   # go test -race ./...
make build
```

CI runs formatting, vet and tests on Linux, macOS and Windows. Please keep pull requests focused, and include tests for new behavior.

## Adding a command

Commands live in `internal/shell`. Each one declares its name, aliases, usage, a one-line summary, which roles may use it (nil means every role), and a `Run` function. The shell handles abbreviation, completion, role checks and error messages. See `globals.go` for examples and design §7 for the command grammar.
