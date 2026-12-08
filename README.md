<div align="center">

<img src="docs/assets/banner.svg" alt="Star Bridge: a starship bridge in your terminal. Every order costs time." width="100%">

[![CI](https://img.shields.io/github/actions/workflow/status/ashahide/star-bridge/ci.yml?branch=main&style=for-the-badge&label=SYSTEMS&labelColor=0a0f1e&color=8bd17c&logo=githubactions&logoColor=8bd17c)](https://github.com/ashahide/star-bridge/actions/workflows/ci.yml)
[![Go](https://img.shields.io/github/go-mod/go-version/ashahide/star-bridge?style=for-the-badge&label=GO&labelColor=0a0f1e&color=5fd7ff&logo=go&logoColor=5fd7ff)](go.mod)
[![Milestone](https://img.shields.io/badge/MILESTONE-M7%20of%2010-ffb454?style=for-the-badge&labelColor=0a0f1e)](docs/DESIGN.md#10-roadmap)
[![License](https://img.shields.io/badge/LICENSE-Apache%202.0-c8d3f5?style=for-the-badge&labelColor=0a0f1e)](LICENSE)
[![Terminal](https://img.shields.io/badge/RUNS%20IN-YOUR%20TERMINAL-e0af68?style=for-the-badge&labelColor=0a0f1e&logo=gnometerminal&logoColor=e0af68)](#-install)

**[Install](#-install)** · **[Play](#-play)** · **[Manual (wiki)](https://github.com/ashahide/star-bridge/wiki)** · **[Design](docs/DESIGN.md)** · **[Contributing](CONTRIBUTING.md)** · **[Legal](LEGAL.md)**

</div>

```text
◢ STAR BRIDGE ◣  UEN Frontier · PICKET DUTY · T+014/090   ALERT YELLOW   WEAPONS FREE
```

You take one position on a starship's bridge: **Captain**, **Helm**, **Tactical**, **Engineering**, **Sensors** or **Electronic Warfare**. You run it by typing commands at a shell-like prompt. Underneath, a small physics simulation decides what happens: orbits, the rocket equation, reactor and radiator heat, radar and jamming, and Kalman-filtered tracks.

Time moves in discrete **ticks** of 10 seconds, and every decision costs some. Stations do one thing at a time, information is never free, and each officer sees more of their own domain than the captain ever will. The captain's job is to turn incomplete, conflicting reports into good decisions before the clock runs out.

<div align="center">
<img src="docs/assets/bridge.svg" alt="The bridge in a fight: station reports, the forecast with two missiles inbound, and the XO offering options" width="100%">
<sub><b>T+025.</b> Two missiles inbound. The forecast already knows when they arrive; the XO wants a decision.</sub>
</div>

> [!NOTE]
> **Early development: milestone M7 of 10.** One mission, *Picket Duty*, is playable as captain or any station, against a raider that fights back. Balance is next. See the [roadmap](#-roadmap).

## ◆ Install

With Go 1.26 or newer:

```sh
go install github.com/ashahide/star-bridge/cmd/starbridge@latest
```

Prebuilt binaries for Linux, macOS and Windows are attached to each [release](https://github.com/ashahide/star-bridge/releases).

<details>
<summary><b>Build from source</b></summary>

```sh
git clone https://github.com/ashahide/star-bridge
cd star-bridge
make build      # ./bin/starbridge
make test       # unit tests, with the race detector
make run        # build and play
```

</details>

## ◆ Play

```sh
starbridge                      # title menu: pick a scenario and a role, read the manual
starbridge --role eng           # straight onto the bridge as Engineering (capt, helm, tac, eng, sens, ew)
starbridge --seed 4417          # replay a specific encounter
starbridge --scenario sandbox   # training run: the contact doesn't fight back
```

> [!TIP]
> Use a terminal of at least **100×32**. At **110 columns** or wider, the forecast sits beside the report board.

### ⭐ As captain

You don't fly the ship. You give **objectives** to stations piped together, and your officers work out the details and talk to each other:

```console
CAPT T+002 ⟫ sens | ew find            # Sensors and EW hunt together
CAPT T+002 ⟫ sens | tac | helm attack  # Sensors feeds fire control, Helm steadies for the shots
CAPT T+002 ⟫ link ew > helm            # a standing link: Helm jinks whenever EW warns
CAPT T+002 ⟫ @tac roe free             # weapons free
CAPT T+002 ⟫ x                         # execute: run until something needs you
```

At each turn of the fight your **XO** stops the clock and offers options, each one made of real commands with a predicted outcome. Type the number to take it:

```text
T+014 XO: CLOSING C1 at 314 km, closing 820 m/s; hull 100%. Your call:
T+014   1  Engage    @tac roe free; sens | tac | helm attack
T+014                → missiles inside 250 km (in ~8 ticks); guns at Pk ≥ 40% inside ~80 km
T+014   2  Evade     ew | helm evade
T+014   3  Go dark   eng | ew | helm hide
```

An always-on **forecast** shows what happens at the end of the next tick. It lists what each station will do and who is behind it, and what we expect from the enemy, built only from our own sensors:

| Tag | Means |
|---|---|
| `YOU` | a direct order: yours, or one the captain relayed |
| `JOB n` | an objective you gave (`sens \| tac \| helm attack`) |
| `LINK` | a standing link's cue (`link ew > helm`) |
| `AUTO` | an officer reacting on their own posture |

### 🎛 At a station

Station players get the full console (`show <panel>`) and their station's own commands. Commands can be abbreviated, so at Engineering `rad dep` is `radiators deploy`. Chain them with `;` and complete them with **Tab**.

| Station | Thinks in | Lives or dies by |
|---|---|---|
| ⭐ **Captain** | reports, trade-offs, time | choosing what to learn and when to act |
| 🧭 **Helm** | vectors, closest approach, Δv | fuel, geometry, not being where the slug arrives |
| 🎯 **Tactical** | tracks, Pk, time of flight | a firing solution good enough to spend a slug on |
| ⚛ **Engineering** | megawatts and kelvin | keeping the reactor hot and the ship cool |
| 📡 **Sensors** | uncertainty ellipses | seeing them before they see us |
| 📶 **EW** | signatures, jamming, decoys | who sees whom, and how well |

<details>
<summary><b>📸 More screens</b></summary>

<br>

**Engineering console**, with the thermal panel pinned in a pane:

<img src="docs/assets/station.svg" alt="The Engineering console with a thermal pane" width="100%">

**Victory.** Missiles away, contact broken up, the debrief, a tactical map pane and the XO pane:

<img src="docs/assets/victory.svg" alt="The bridge at the end of a won mission, with a map pane and the XO pane" width="100%">

**Title menu** and **New game**:

<img src="docs/assets/title.svg" alt="The title menu" width="49%"> <img src="docs/assets/new-game.svg" alt="The New game screen" width="49%">

**The manual**, in game (`manual xo`) and on the [wiki](https://github.com/ashahide/star-bridge/wiki):

<img src="docs/assets/manual.svg" alt="The in-game manual" width="100%">

</details>

### ❓ Help

Type `help` at any prompt, `help <topic>` for anything specific, or `manual` for the ship's manual, which has worked examples on every page. The whole manual is also on the **[wiki](https://github.com/ashahide/star-bridge/wiki)**.

## ◆ How a turn works

```mermaid
%%{init: {"theme": "base", "themeVariables": {"background": "#0a0f1e", "primaryColor": "#13203d", "primaryTextColor": "#c8d3f5", "primaryBorderColor": "#2f6f8f", "lineColor": "#5fd7ff", "fontFamily": "monospace"}}}%%
flowchart LR
    R["◆ READ<br/>reports · forecast · ask"]:::read --> D["◆ DECIDE<br/>objectives · links · XO options"]:::decide
    D --> X["◆ EXECUTE<br/>x · time advances"]:::exec
    X --> W["◆ THE WORLD MOVES<br/>orders finish · officers react · the enemy acts"]:::world
    W --> R
    classDef read fill:#13203d,stroke:#5fd7ff,color:#c8d3f5
    classDef decide fill:#13203d,stroke:#ffb454,color:#ffb454
    classDef exec fill:#13203d,stroke:#8bd17c,color:#8bd17c
    classDef world fill:#13203d,stroke:#ff6e6e,color:#c8d3f5
```

## ◆ Roadmap

| | Milestone | |
|---|---|---|
| ✅ | **M0–M4** Scaffold, physics, decisions, doctrine, a playable mission | |
| ✅ | **M5** Objectives and pipelines | `sens \| tac \| helm attack` |
| ✅ | **M6** XO and forecast | numbered decisions, next-tick forecast |
| ✅ | **M7** Standing links | `link sens > tac` |
| 🛠 | **M8** Balance | headless bot runs and tuning |
| 🔭 | **M9** Depth | named officers, more scenarios |
| 🔭 | **M10** AI captain, multiplayer | one player per station |

Details in the [design document](docs/DESIGN.md#10-roadmap) and on the [milestones](https://github.com/ashahide/star-bridge/milestones) page.

## ◆ Project layout

```text
cmd/starbridge/   entry point and flags
internal/sim/     physics: vectors, per-tick update rules, Kalman tracks, ship models
internal/game/    decision layer: roles, clock, orders, reports, doctrine, objectives, XO
internal/manual/  in-game manual chapters (also published to the wiki)
internal/shell/   command language: parser, registry, completion, panes
internal/ui/      Bubble Tea terminal interface
docs/DESIGN.md    design document: mechanics, models, roadmap, decisions
```

## ◆ Contributing

Contributions are welcome. Read [CONTRIBUTING.md](CONTRIBUTING.md) and the [design document](docs/DESIGN.md) first, then pick an issue or start a [discussion](https://github.com/ashahide/star-bridge/discussions).

## ◆ License and legal

Star Bridge is a personal, non-commercial project made for fun. It draws on naval science fiction broadly, and is not a recreation of, or affiliated with, any other work. See [LEGAL.md](LEGAL.md).

The code is licensed under the Apache License 2.0. See [LICENSE](LICENSE) and [NOTICE](NOTICE).

<div align="center"><sub>◢ STAR BRIDGE ◣ · built with <a href="https://github.com/charmbracelet/bubbletea">Bubble Tea</a> and <a href="https://github.com/charmbracelet/lipgloss">Lip Gloss</a></sub></div>
