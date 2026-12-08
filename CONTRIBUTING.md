# Contributing to Star Bridge

Thanks for your interest! The game is early, so the [design document](docs/DESIGN.md) is the best place to start. It describes the mechanics, the simulation models, the command language and the roadmap.

## Ground rules

- **Package boundaries matter.** `sim` knows nothing about stations or UI. `game` decides who knows what and never hands ground truth to the UI. `shell` turns text into orders. `ui` only renders. Keep new code on the right side of these lines.
- **Determinism.** All randomness goes through the game's seeded RNG, so a seed plus a command log replays exactly. Don't use the global `math/rand` functions in `sim` or `game`.
- **Physics should be legible.** Prefer simple algebraic relations and per-tick difference equations (no ODE solvers or substeps; see design §5) with documented constants and units (SI internally). Add a test that checks the model against a known result.
- **Design changes go in the doc.** If you change a mechanic, update `docs/DESIGN.md`, and add an entry to its decisions log when it settles a question.

## Branches

- `main` holds released, stable work. Release tags (`v*`) are cut from it.
- `develop` is where work comes together. Open pull requests against `develop`.
- Name feature branches after what they do, e.g. `m8-balance` or `fix-pane-resize`.

## Workflow

```sh
make fmt    # gofmt (make fmt-check to only check)
make vet    # go vet
make test   # go test -race ./...
make build
```

CI checks formatting (on Linux), runs vet and the tests on Linux, macOS and Windows (with the race detector except on Windows), and builds the binary. Please keep pull requests focused, and include tests for new behavior.

## Adding a command

- **Station and captain orders** are `OrderDef`s in `internal/game` (`orders.go`, `captain.go`, `links.go`): verb, role, arguments, a base tick cost or a physical duration, and `Check`/`Start`/`Complete` functions. The shell registers every order as a command automatically, with abbreviation, completion, role checks and the `?` preview.
- **Global and view commands** (`help`, `execute`, `pane`, ...) are registered in `internal/shell/globals.go` with a name, aliases, usage, a one-line summary, the roles that may use them (nil means every role) and a `Run` function.

See design §7 for the command grammar, and add the command to the in-game manual (`internal/manual`) with an example.
