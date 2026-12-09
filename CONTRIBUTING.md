# Contributing to Star Bridge

Thanks for your interest! The game is early, so the [design document](docs/DESIGN.md) is the best place to start. It describes the mechanics, the simulation models, the command language and the roadmap.

## Ground rules

- **Package boundaries matter.** `sim` knows nothing about stations or UI. `game` decides who knows what and never hands ground truth to the UI. `shell` turns text into orders. `ui` only renders. Keep new code on the right side of these lines.
- **Determinism.** All randomness goes through the game's seeded RNG, so a seed plus a command log replays exactly. Don't use the global `math/rand` functions in `sim` or `game`.
- **Physics should be legible.** Prefer simple algebraic relations and per-tick difference equations (no ODE solvers or substeps; see design §5) with documented constants and units (SI internally). Add a test that checks the model against a known result.
- **Design changes go in the doc.** If you change a mechanic, update `docs/DESIGN.md`, and add an entry to its decisions log when it settles a question.

## Branches

- `main` holds released, stable work. Every push to it is tested, tagged and released (see CI/CD below).
- `develop` is where work comes together. Open pull requests against `develop`.
- Name feature branches after what they do, e.g. `m8-balance` or `fix-pane-resize`.

### Branch rules

`main` and `develop` only change through pull requests, and a pull request can merge only when its required checks pass. Force-pushes and deletion are blocked. Maintainers (repository admins) can bypass in an emergency.

| Branch | Required checks |
|---|---|
| `develop` | Lint · Test (ubuntu-latest) · Vulnerabilities · Analyze (Go) |
| `main` | all of the above · Test (macos-latest) · Test (windows-latest) · Wiki |

Release pull requests (`develop` → `main`) have their own template: `gh pr create --base main --head develop --template release.md`.

## Workflow

```sh
make fmt    # gofmt (make fmt-check to only check)
make vet    # go vet
make test   # go test -race ./...
make build
```

## CI/CD

Checks get stricter on the way to `main`, and delivery only happens from `main`.

| Workflow | When | What |
|---|---|---|
| **CI** (quick) | pull requests into `develop` | gofmt, `go mod tidy`, vet, staticcheck and the GoReleaser config; tests on Linux with a coverage summary; govulncheck |
| **CI** (full) | pull requests into `main`, pushes to `main` | the quick checks, plus tests on macOS and Windows, and the **wiki** built from the game (published on `main`) |
| **CodeQL** | pull requests into and pushes to `develop` and `main`, weekly | code scanning, under Security → Code scanning |
| **Release** | every push to `main` | tests, tags the next version, then compiles binaries for every platform and publishes them as a GitHub release |

Dependabot opens monthly updates for Go modules and Actions against `develop`.

Every merge into `main` is a release; nobody tags by hand. The version comes from the release PR's title:

| PR title | Version |
|---|---|
| `Release v0.8.0: fleets` | v0.8.0, as named (a feature release bumps X or Y) |
| anything else | the latest release with Z + 1, e.g. v0.7.2 → v0.7.3 |

A named version must be newer than the latest release. The workflow can also be run by hand from Actions with a version.

## Adding a command

- **Station and captain orders** are `OrderDef`s in `internal/game` (`orders.go`, `captain.go`, `links.go`): verb, role, arguments, a base tick cost or a physical duration, and `Check`/`Start`/`Complete` functions. The shell registers every order as a command automatically, with abbreviation, completion, role checks and the `?` preview.
- **Global and view commands** (`help`, `execute`, `pane`, ...) are registered in `internal/shell/globals.go` with a name, aliases, usage, a one-line summary, the roles that may use them (nil means every role) and a `Run` function.

See design §7 for the command grammar, and add the command to the in-game manual (`internal/manual`) with an example.
