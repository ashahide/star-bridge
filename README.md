# Star Bridge

Command a future naval starship from your terminal.

Star Bridge is a turn-based, text-driven bridge simulator. You play one bridge position: **Captain**, **Helm**, **Tactical**, **Engineering**, **Sensors** or **Electronic Warfare**. You run your station by typing commands into a shell-like prompt. Under the hood, a small physics simulation (vectors and orbits, the rocket equation, reactor and radiator heat flow, radar and jamming, Kalman-filtered tracks) decides what happens.

Time moves in discrete **ticks**, and every decision costs some. Stations can only do one thing at a time, information is never free, and each officer sees more of their own domain than the captain ever will. The captain's job is to synthesize conflicting reports into good decisions before the clock runs out.

> **Status: early development (milestone M0).** The shell, prompt and mission clock work; the simulation and stations are being built. See the [design document](docs/DESIGN.md) and its roadmap.

## Install

With Go 1.26 or newer:

```sh
go install github.com/ashahide/star-bridge/cmd/starbridge@latest
```

Prebuilt binaries for Linux, macOS and Windows will be attached to [releases](https://github.com/ashahide/star-bridge/releases) once the first version is tagged.

## Play

```sh
starbridge                 # play as captain
starbridge --role eng      # play as engineering (capt, helm, tac, eng, sens, ew)
starbridge --seed 4417     # replay a specific scenario seed
starbridge --version
```

At the prompt, type `help`. Commands can be abbreviated (`w` = `wait`), chained with `;`, and completed with Tab. Time only advances when you `wait`.

```
CAPT T+000> wait 2; whoami
T+002  2 tick(s) elapse (20 s).
Captain aboard ISV Meridian. Mission PICKET DUTY, T+002 of 090.
```

A terminal of at least 100×32 is recommended.

## Build from source

```sh
git clone https://github.com/ashahide/star-bridge
cd star-bridge
make build      # ./bin/starbridge
make test       # unit tests
make run        # build and play
```

## Project layout

```
cmd/starbridge/   entry point and flags
internal/sim/     physics: vectors, per-tick update rules, Kalman tracks, ship models
internal/game/    decision layer: roles, clock, orders, reports, doctrine
internal/shell/   command language: parser, registry, role authority
internal/ui/      Bubble Tea terminal interface
docs/DESIGN.md    design document: mechanics, models, roadmap, decisions
```

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [design document](docs/DESIGN.md) first.

## License

Apache License 2.0. See [LICENSE](LICENSE).
