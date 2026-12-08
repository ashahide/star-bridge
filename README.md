# Star Bridge

Command a future naval starship from your terminal.

Star Bridge is a turn-based, text-driven bridge simulator. You play one bridge position: **Captain**, **Helm**, **Tactical**, **Engineering**, **Sensors** or **Electronic Warfare**. You run your station by typing commands into a shell-like prompt. Under the hood, a small physics simulation (vectors and orbits, the rocket equation, reactor and radiator heat flow, radar and jamming, Kalman-filtered tracks) decides what happens.

Time moves in discrete **ticks**, and every decision costs some. Stations can only do one thing at a time, information is never free, and each officer sees more of their own domain than the captain ever will. The captain's job is to synthesize conflicting reports into good decisions before the clock runs out.

> **Status: early development (milestone M7).** Playable: the Picket Duty mission against a raider that fights back, as captain or any station. The captain commands by objectives given to piped stations (`sens | tac | helm attack`); officers react on their own. Panes, Tab completion and a full manual. An XO frames each decision with numbered options, and an always-on forecast shows what happens next tick (from our sensors only). Standing links (`link sens > tac`) wire stations together for the whole mission. Balance (M8) is next. See the [design document](docs/DESIGN.md) and its roadmap.

## Install

With Go 1.26 or newer:

```sh
go install github.com/ashahide/star-bridge/cmd/starbridge@latest
```

Prebuilt binaries for Linux, macOS and Windows will be attached to [releases](https://github.com/ashahide/star-bridge/releases) once the first version is tagged.

## Play

```sh
starbridge                 # title menu: pick a role, read the manual
starbridge --role eng      # skip the menu, play as engineering (capt, helm, tac, eng, sens, ew)
starbridge --seed 4417     # replay a specific scenario seed
starbridge --scenario sandbox   # training: the contact doesn't fight back
starbridge --version
```

At the prompt, type `help`. Commands can be abbreviated (`rad dep` = `radiators deploy`), chained with `;`, and completed with Tab. Time only advances when you `execute` (`x`): bare, it runs until something needs you; `execute -n 5` runs exactly 5 ticks.

```
CAPT T+000 ⟫ execute
── executed 3 tick(s): warning from SENS. T+003 ──
T+003 SENS: new contact C1, bearing 037, 283 km (±4.0 km).
CAPT T+003 ⟫ @sens active on; @sens handoff
CAPT: @sens active on, 1 tick.
CAPT: @sens handoff queued (position 1, behind @sens active on).
CAPT T+003 ⟫ ask eng ticks-to-critical reactor=90
CAPT T+003 ⟫ @tac fire 2 ?
fire 2: 1 tick (captain relays) + 1 tick at TAC
  would be refused now: weapons are on HOLD (captain: roe free)
```

As captain you never see the station consoles: you read reports, ask questions and relay orders, and each of those costs you time. Station players get their full console with `show <panel>`.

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
internal/manual/  in-game manual chapters
internal/shell/   command language: parser, registry, role authority
internal/ui/      Bubble Tea terminal interface
docs/DESIGN.md    design document: mechanics, models, roadmap, decisions
```

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [design document](docs/DESIGN.md) first.

## License

Apache License 2.0. See [LICENSE](LICENSE).
