# Star Bridge

Command a starship from your terminal.

Star Bridge is a turn-based, text-driven bridge simulator. You take one position on the bridge: **Captain**, **Helm**, **Tactical**, **Engineering**, **Sensors** or **Electronic Warfare**. You run it by typing commands at a shell-like prompt. Underneath, a small physics simulation decides what happens: orbits, the rocket equation, reactor and radiator heat, radar and jamming, and Kalman-filtered tracks.

Time moves in discrete **ticks** of 10 seconds, and every decision costs some. Stations do one thing at a time, information is never free, and each officer sees more of their own domain than the captain ever will. The captain's job is to turn incomplete, conflicting reports into good decisions before the clock runs out.

> **Status: early development (milestone M7 of 10).** One mission, *Picket Duty*, is playable as captain or any station, against a raider that fights back. Balance is next. See the [roadmap](docs/DESIGN.md#10-roadmap).

## Install

With Go 1.26 or newer:

```sh
go install github.com/ashahide/star-bridge/cmd/starbridge@latest
```

Prebuilt binaries for Linux, macOS and Windows will be attached to [releases](https://github.com/ashahide/star-bridge/releases) once the first version is tagged.

## Play

```sh
starbridge                      # title menu: pick a scenario and a role, read the manual
starbridge --role eng           # straight onto the bridge as Engineering (capt, helm, tac, eng, sens, ew)
starbridge --seed 4417          # replay a specific scenario seed
starbridge --scenario sandbox   # training run: the contact doesn't fight back
starbridge --version
```

A terminal of at least 100×32 is recommended. At 110 columns or wider, the forecast sits beside the report board.

### As captain

You don't fly the ship. You give **objectives** to stations piped together, and your officers work out the details and talk to each other:

```
CAPT T+002 ⟫ sens | ew find            Sensors and EW hunt together
CAPT T+002 ⟫ sens | tac | helm attack  Sensors feeds fire control, Helm steadies for the shots
CAPT T+002 ⟫ link ew > helm            a standing link: Helm jinks whenever EW warns
CAPT T+002 ⟫ @tac roe free             weapons free
CAPT T+002 ⟫ x                         execute: run until something needs you
```

At each turn of the fight your **XO** stops the clock and offers options, each one made of real commands with a predicted outcome. Type the number to take it:

```
T+014 XO: CLOSING C1 at 314 km, closing 820 m/s; hull 100%. Your call:
T+014   1  Engage    @tac roe free; sens | tac | helm attack
T+014                → missiles inside 250 km (in ~8 ticks); guns at Pk ≥ 40% inside ~80 km
T+014   2  Evade     ew | helm evade
T+014   3  Go dark   eng | ew | helm hide
```

An always-on **forecast** shows what happens at the end of the next tick. It lists what each station will do, tagged `YOU`, `JOB`, `LINK` or `AUTO` (an officer reacting on their own), and what we expect from the enemy, built only from our own sensors.

### At a station

Station players get their full console (`show <panel>`) and their station's own commands. Commands can be abbreviated, so at Engineering `rad dep` is `radiators deploy`. Chain them with `;` and complete them with Tab.

### Help

Type `help` at any prompt, `help <topic>` for anything specific, or `manual` for the in-game manual, which has worked examples on every page.

## Build from source

```sh
git clone https://github.com/ashahide/star-bridge
cd star-bridge
make build      # ./bin/starbridge
make test       # unit tests, with the race detector
make run        # build and play
```

## Project layout

```
cmd/starbridge/   entry point and flags
internal/sim/     physics: vectors, per-tick update rules, Kalman tracks, ship models
internal/game/    decision layer: roles, clock, orders, reports, doctrine, objectives, XO
internal/manual/  in-game manual chapters
internal/shell/   command language: parser, registry, completion, panes
internal/ui/      Bubble Tea terminal interface
docs/DESIGN.md    design document: mechanics, models, roadmap, decisions
```

## Contributing

Contributions are welcome. Please read [CONTRIBUTING.md](CONTRIBUTING.md) and the [design document](docs/DESIGN.md) first.

## License and legal

Star Bridge is a personal, non-commercial project made for fun. It draws on naval science fiction broadly, and is not a recreation of, or affiliated with, any other work. See [LEGAL.md](LEGAL.md).

The code is licensed under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).
