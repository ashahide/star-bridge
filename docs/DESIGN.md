# Star Bridge: Design Document

> Status: **living design document.** Milestones M0–M7 are implemented (§10). The numbers are tuned in playtesting and may change.

## 1. Vision

Star Bridge is a terminal game about running the bridge of a future naval starship. You make the kind of decisions a starship crew makes in naval science fiction, and a physics simulation sits underneath them.

- **Decision-driven, turn-based time.** Time moves in discrete **ticks** (1 tick = 10 simulated seconds). Nothing happens until the player advances time. Every order takes some number of ticks, and those ticks are the main resource.
- **Distinct stations.** Helm, Tactical, Engineering, Sensors and EW each have their own console, their own mental model and their own failure modes.
- **The captain synthesizes.** Each station sees *more detail* than the captain. The captain **never sees a station console directly**. The captain only gets synthesized, time-stamped, sometimes stale **reports and recommendations**, and the stations' recommendations often conflict. The captain can **query** an officer for more detail, but that costs time. To make good decisions, the captain has to weigh several partial viewpoints against each other.
- **Crew with doctrine.** Stations aren't idle puppets. Each officer runs a **doctrine** (a default posture plus a few optimized ones such as defense, speed or stealth) and acts on their own between captain orders.
- **Played by typing commands.** A shell-like prompt with a broad set of global commands that work everywhere, plus a command set specific to each station. The role you play decides what you are allowed to do (§7).
- **Real (but abstract) physics.** Vectors, the rocket equation, Stefan–Boltzmann heat rejection, a first-order reactor response, radar and inverse-square detection, and Kalman-filter tracks. The models are **fully discretized**: simple algebraic relations and difference equations applied once per tick, so the player can feel them and reason about them, and you can check every step by hand.
- **One installable binary.** Pure Go, `go install`-able, runs in any modern terminal. Open source (Apache-2.0).

### Design pillars

1. **Every choice has a cost.** You pay in time, power, heat, fuel, signature, or crew fatigue, usually in more than one.
2. **Information is a resource.** Better information is available, but getting it costs time and/or reveals you.
3. **Stations have opinions.** Each station optimizes for its own domain. The captain owns the trade-offs.
4. **Legible simulation.** Every readout comes from a real model. A player who learns the models plays better.

---

## 2. Core loop

```
 ┌─────────────────────────────────────────────────────────────────┐
 │ 1. Read the situation   (reports; query officers, which costs   │
 │                          time)                                  │
 │ 2. Decide               (objectives, links, XO options, direct  │
 │                          orders, postures, alert, ROE)          │
 │ 3. Advance time         (N ticks, or "until something happens") │
 │ 4. Orders complete, officers act on doctrine, sim updates,      │
 │    events fire, reports update                                  │
 └─────────────────────────────────────────────────────────────────┘
```

- **Stations are serial.** A station that is busy (e.g. Helm turning for 4 ticks) can't take another order until it finishes or the order is cancelled. That is why durations create real dilemmas.
- **Stations run in parallel.** Five stations can work at once. Good captains keep everyone productively busy.
- **Advancing time:** `execute -n N` runs exactly N ticks (max 30); bare `execute` (`x`) runs until a station becomes free, a warning fires, or 10 ticks pass.
- **Order durations** depend on physics (turn time = Δθ / turn rate) or on the crew (scan = 1 tick, damage control = 4 ticks). Crew-bound durations are modified by alert level and fatigue. Physics-bound ones are not.

---

## 3. Information architecture (the central mechanic)

There are three layers of knowledge, and the game never shows layer 1 to the player.

| Layer | Who sees it | Example |
|---|---|---|
| **1. Truth** | Simulation only | Enemy is at (212.4 km, 88.1 km), coolant 1,140 K |
| **2. Station knowledge** | That station's console, live | Sensors: Kalman track ±1.8 km, 3 passive hits. Tactical: *its own* fire-control track, handed off 4 ticks ago, now ±6 km |
| **3. Captain picture** | Captain console | Synthesized reports from each station, stamped with their age, plus each station's recommendation. **No direct console access** |

### Key consequences

- **Tracks are per-station.** Sensors maintains the master track. Tactical only gets one when Sensors **hands off** a copy (1 tick), or continuously while Sensors and Tactical are linked (an attack job, §4.8, or a standing `sens > tac` link, §4.10). Tactical can then sharpen it by locking its own fire-control radar (which emits). A handed-off track coasts and degrades. Tactical's estimated Pk can be *wrong* because it is computed from Tactical's belief, not the truth.
- **Reports are snapshots, and they are synthesized.** Stations report on a cadence (every 3 ticks). A report is the officer's *summary*: a status level, a headline, 2–4 key figures, and a recommendation. It never contains the raw console. A report says "as of T+14", and the captain's plot shows the contact where Sensors *thought* it was then.
- **Queries cost time.** If the captain wants more than a report, they have to ask an officer, and asking takes ticks (see §4.1 and §7.5). Information is never free on the bridge.
- **Recommendations conflict by design.** Each station has local heuristics that produce advice:
  - Engineering: "Coolant critical in 4 ticks, reduce reactor or deploy radiators."
  - EW: "Deployed radiators put our IR signature at 40×. Retract to stay dark."
  - Tactical: "Need capacitors charged, request +60 MW."
  - Sensors: "Track degrading, recommend an active scan." (This reveals us.)
  The captain resolves these. There is no "correct" button.
- **Hidden variables can be estimated, at a cost.** EW *signal analysis* (2 ticks) estimates how well the enemy is tracking *us*. Sensors *deep analysis* (3 ticks) classifies the contact and estimates its heat and damage state. Those are the inputs that let the captain decide whether to stay dark or go loud.

### Multiplayer-ready by construction

Because each station's view is built only from station-scoped state, the same architecture later supports **one human per station** over a network, as in cooperative bridge-crew games. Any station a human isn't playing is run by its AI officer under doctrine (§4.7).

---

## 4. Stations

Each station has: a **console** (detailed, live panels), an **order list**, a **report generator**, and **advice heuristics**.

### 4.1 Captain
*Plays as:* the synthesizer. The captain has no consoles, only reports, queries, and orders. The levers are few but have broad effects.

The captain has their own **busy slot**, just like every station. Queries, orders, and posture changes all spend the captain's time, so the captain must choose between *learning more* and *acting now*.

**Command orders**

| Order | Ticks | Effect / trade-off |
|---|---|---|
| Objective to piped stations (`sens \| tac \| helm attack`) | 1 (2 for three or more stations) | The main tool: stations work a job together until it is done or broken (§4.8) |
| Standing link (`link sens > tac`) | 1 | Wires two stations together for the mission (§4.10) |
| Direct order to a station | 1 (captain) + the order's own duration (station) | Gives any station order from §4.2–4.6. Overrides doctrine for that order |
| Set station posture | 1 | Changes one station's doctrine (§4.7) |
| Ship-wide posture (e.g. "Battle stations: defense") | 2 | Sets a coordinated posture on all stations at once |
| Set alert condition (Green/Yellow/Red) | 1 | Red: crew orders ×0.75 duration, +25 MW readiness load, fatigue builds fast. Green: slower, crew recovers |
| Rules of engagement (Hold / Free) | 1 | Tactical cannot fire or launch while weapons are held, under any doctrine |
| Authorize engineering override | 1 | Allows reactor up to 120% and disables auto-SCRAM (risk of containment failure) |

**Queries (information costs time)**

| Query | Captain ticks | Station cost | Returns |
|---|---|---|---|
| Status round, all stations | 1 | none | Fresh report from every station |
| Ask a specific question | 1 | none | A targeted answer from the station's knowledge, e.g. "Engineering: ticks to critical at reactor 80%?", "Sensors: confidence the contact is a warship?", "Tactical: Pk if we close to 50 km?" |
| Detailed briefing | 2 | none | Expanded report: key figures with trends, the officer's alternatives ranked with their trade-offs, and their uncertainty |
| Cross-check ("Sensors and Tactical, reconcile your tracks") | 2 | none | Surfaces disagreement between stations' beliefs (e.g. a stale fire-control track) |

For now, queries cost only the captain's time; they never interrupt the officer (D6). Answers are framed in the officer's terms and carry the officer's uncertainty. They come from station knowledge (layer 2), never from the truth.

**Console (the only screen the captain sees):**
- the report board: station, report age, status level, headline, recommendation;
- a combined plot built from the *reported* track (with its age and uncertainty);
- the answers to recent queries;
- mission clock and objectives;
- crew fatigue, alert, ROE, and the current posture of each station;
- what each station is doing right now (order name and ticks remaining, never its console).

### 4.2 Helm (navigation)
*Plays as:* geometry and momentum. It thinks in vectors, closest approach, and Δv budget.

| Order | Ticks | Notes |
|---|---|---|
| Set heading (compass) | ⌈Δθ / turn rate⌉ | ~3°/s, so a 180° flip takes ~6 ticks |
| Set throttle 0–100% | 1 | Plume is extremely bright in IR; drive waste heat |
| Point at / away from contact, or at the beacon | by angle | Uses **Sensors' track**, so a bad track gives a bad course |
| Flip to retrograde | by angle | |
| Point prograde / radial in / radial out (relative to the nearest body) | by angle | Orbital burn directions (§5.7) |
| Evasive pattern on/off | 1 | Random lateral jinks each tick: spoils enemy firing solutions, costs fuel and heat |

**Console:** heading tape, velocity vector, speed, Δv remaining (rocket equation), fuel, CPA/TCA to contact, distance to patrol post, orbital elements around the nearest body (periapsis, apoapsis, period, or escape), and a plot with velocity leader and predicted trajectory.

### 4.3 Tactical (weapons)
*Plays as:* probability and timing. It turns a track into a firing solution.

| Order | Ticks | Notes |
|---|---|---|
| Charge capacitors on/off | 1 | Draws power from the bus |
| Fire railgun (1–4 slugs) | 1 | Needs weapons free, an FC track, and stored energy. Adds heat |
| Launch missiles (1–2) | 1 | Limited stock. Midcourse guided by FC track, terminal seeker |
| Fire-control radar lock | 2 | Needs a cue (an existing FC track). The radar emits from the first tick; the lock is acquired when the order completes. High-quality updates, but a big EM emission |
| Release lock | 1 | FC radar off |
| Point defense arm/disarm | 1 | Power draw; intercepts inbound missiles |

**Console:** capacitor charge and shots ready, magazine, FC track quality and age, **estimated Pk** (from its own covariance), time of flight, inbound missiles, ROE status.

### 4.4 Engineering
*Plays as:* the stock-and-flow manager. It cares about heat, power, and integrity.

| Order | Ticks | Notes |
|---|---|---|
| Set reactor output 0–100% (120% with override) | 1 | Reactor responds with lag τ ≈ 20 s |
| Deploy / retract radiators | 2 | Deployed: ~13× heat rejection, but huge IR signature and a bigger target |
| Emergency coolant flush (3 charges) | 1 | −250 K instantly, plus a big IR flare |
| Set power priority | 1 | Load-shedding order when demand > supply |
| Damage control (choose subsystem) | 4 | +35% integrity |
| Restart reactor (after SCRAM) | 4 | |

**Console:** reactor output vs setpoint, coolant temperature with trend and ticks-to-critical, heat in vs heat out, power bus table (demand / allocated / satisfaction per load), subsystem integrity, and sparklines.

### 4.5 Sensors
*Plays as:* the estimator. It manages uncertainty and decides when it's worth paying to see.

| Order | Ticks | Notes |
|---|---|---|
| Active scan (single pulse) | 1 | One high-quality radar return; one-tick EM spike |
| Active mode on/off | 1 | Continuous radar: great track, and we are a lighthouse |
| Hand off track to Tactical | 1 | Copies the current track into fire control |
| Deep analysis | 3 | Classification, estimated enemy heat state and damage |

**Console:** contact list, track σ position/velocity, track age, SNR history, uncertainty ellipse on the plot, range/bearing/closing rate, inbound missiles.

### 4.6 EW (electronic warfare)
*Plays as:* the signature manager. It thinks about who sees whom, and how well.

| Order | Ticks | Notes |
|---|---|---|
| Jamming on/off | 1 | Raises noise at the enemy's radar receiver. Makes us loud passively ("home on jam") |
| ECCM on/off | 1 | Cuts the effect of enemy jamming on our radar; costs power |
| EMCON on/off | 1 | Minimum emissions; forbids active sensors, FC radar, jamming |
| Launch decoy | 1 | Limited. Seduces enemy sensor measurements and missile seekers |
| Signal analysis | 2 | Estimates the enemy's track quality on *us*, and detects enemy FC lock |

**Console:** our IR and EM signatures, estimated detection range against us, enemy emissions detected, jamming/ECCM state, decoys in flight.

### 4.7 Crew autonomy and doctrine

Every station is crewed by an **officer** who acts on their own whenever their station is idle. What they do is set by a **posture** (doctrine). Each station has a **Default** posture and a few **optimized** postures. Each posture is a small, readable rule set: conditions, then the orders the station issues itself.

**Rules of autonomy**
- A direct captain order always takes priority. The officer finishes it, then goes back to their posture.
- Doctrine can never exceed the captain's authorizations: no firing under Weapons Hold, no reactor >100% without override, no emissions under EMCON.
- Self-issued orders use the same order definitions, durations, and costs as captain orders. Autonomy saves the captain's *attention*, not the ship's time.
- Each self-issued order is logged with its reason ("ENG (cold-running): radiators stow: running dark."). These routine lines reach the bridge log with `chatter on`; the next report explains them either way.
- Doctrine is deliberately *good but not optimal*. Each posture optimizes for one thing and is blind to the others, which is why the captain has to synthesize.

**Postures are reactive.** Since the objectives milestone, postures only cover self-preservation and housekeeping: heat, point defense, decoys, ECCM, station-keeping. Anything proactive (hunting, hand-offs, locking, firing, maneuvering to attack) is an objective the captain assigns (§4.8). An unattended ship survives but does not fight.

| Station | Default | Other postures |
|---|---|---|
| Helm | **Hold**: stay near the beacon, open the range if the contact will pass close | **Evasive** (hold, and jink when threatened), **Economy** (no burns) |
| Tactical | **Ready**: keep capacitors charged, PD when missiles are inbound | **Defensive** (PD always armed), **Cold** (no charging) |
| Engineering | **Balanced**: coolant under 1,100 K, meet demand | **Max power**, **Cold running**, **Damage control** |
| Sensors | **Passive** | **Full picture** (continuous radar) |
| EW | **Standard**: ECCM when jammed, a decoy against inbound missiles | **Stealth** (EMCON), **Defensive** (jam when targeted, decoys early) |

**Ship-wide postures** (2 ticks): routine, run-silent, defense, battle (hot plant, radar on, PD armed).

**Implementation note:** postures are data: an ordered list of `Rule{If, Do, Why, Tell}` values (D16), evaluated against **station knowledge only**. Adding a posture means adding a rule list in `internal/game/doctrine.go`, with no new logic.

### 4.8 Objectives, pipelines and links

The captain's main tool. An **objective** is given to a group of stations written as a **pipeline**: `sens | ew find`, `sens | tac | helm attack`, `ew | helm evade`, `eng | ew | helm hide`. A running objective is a **job** (numbered; `jobs` lists them, `break N|name|all` ends them). Tasking costs the captain 1 tick (2 for three or more stations). A station works one job at a time; a job's rules **replace** the station's posture while it runs, and include the safety rules that station needs.

Stations piped together **link**, with mechanical effects:

| Link | Effect |
|---|---|
| sens → tac | Sensors' track feeds fire control every tick (no hand-offs) |
| sens + ew (find) | Emitter bearings fused: passive sensitivity ×2 |
| helm + tac (attack) | Helm cuts the drive and stops jinking when Tactical has a shot; railgun dispersion × (1 + a/0.5 m/s²) for own acceleration a |
| ew → helm (evade) | Helm jinks only on EW's warnings; without EW it jinks constantly |
| eng → tac (attack) | Engineering puts weapons first on the power bus |
| eng + ew (hide) | Engineering and EW run dark together (radiators stowed, EMCON) |

Officers in a job talk to each other ("HELM → TAC: steady, take the shot"). A player manning a station in a job gets the job's cues and those messages; players at stations can also send **requests** to other stations (`@helm throttle 0`, 1 tick of their station's time).

Objectives are data (`Objective`: rules per station, using the same rule engine as postures, plus `with-<station>` membership conditions).

### 4.9 The XO and the forecast

Two things answer "what will happen, and what should I do?":

- **Forecast** (beside the report board when the main column is 110+ columns wide, under it on consoles 32+ rows tall, otherwise swapped in with Ctrl+F; also `forecast`/`fc` and panes): the end of the next tick, built only from our knowledge. An XO line says what happens if the captain does nothing; then threats (inbound missiles with arrival, the contact's projected range from Sensors' track, an enemy fire-control lock EW hears, predicted crossings of missile and gun ranges, closest approach); then each station's current or planned action tagged **YOU** (direct order), **JOB n** (an objective), **LINK** (a standing link, §4.10) or **AUTO** (posture); then our heat and guns.
- **XO decision points.** The encounter has phases judged from our knowledge: SEARCH, CONTACT, CLOSING, ENGAGED, DAMAGED, WITHDRAWING. A move to a more serious phase is immediate; back down must hold 3 ticks. Each change is a warning (execute stops there) and the XO offers up to four options. Each option is the real commands it runs plus an expectation computed from our tracks (e.g. engage: "missiles inside 250 km in ~8 ticks; guns at Pk ≥ 40% inside ~65 km with a lock, steady"). Typing the number runs the commands and logs the expectation. Options already in effect are left out. Station players get the forecast, not the captain's options.

### 4.10 Standing links

Objectives link their stations only while the job runs. **Standing links** are wired by the captain (`link sens > tac`, 1 tick) and last until `unlink`, whatever the stations are doing:

| Link | Kind | Effect |
|---|---|---|
| sens > tac | data | fire control gets Sensors' track every tick |
| ew > sens | data | EW's bearings fused: passive sensitivity ×2 |
| ew > helm | cue | Helm jinks when EW warns, stops when clear |
| tac > helm | cue | Helm cuts the drive and stops jinking when Tactical is about to fire (a fire order pending, or a player at Tactical) |
| eng > tac | cue | Engineering puts weapons first and covers their power |

Each station can **feed one** station and **listen to one**, so links are choices: EW feeds Sensors (find them) or Helm (dodge); Helm listens to EW (dodge) or Tactical (shoot). A clashing link replaces the old one, with a note. Cue links add rules ahead of the receiving officer's posture (not while that officer works a job, whose rules already coordinate); their actions are tagged **LINK** in the forecast. A player manning a cued station gets "EW → you: …". The XO offers "Wire links" early in an encounter.

Links are support, not action: alone they change little (nobody shoots without an attack job or a `fire` order); they pay off with manual orders, station players, and alongside jobs.

---

## 5. Simulation models

Everything lives in `internal/sim`, with no UI dependencies, and is deterministic given a seed.

**Fully discrete time (D12).** The simulation has no ODE solver and no substeps. State exists only at tick boundaries `k`, and each tick applies one explicit update rule per quantity with Δt = 10 s. Every rule is a difference equation or an algebraic relation. Continuous physics shows up only where a closed form exists for a single tick (rocket equation, first-order lag, straight-line closest approach). That keeps the model:
- **aligned with play:** the world changes exactly when decisions resolve;
- **legible:** each readout can be explained as "last tick's value plus this tick's change";
- **cheap and exactly reproducible:** one update per tick, integer tick counters, seeded RNG.

### 5.1 Ship state (per-tick update)

State at tick `k`: position **r**, velocity **v**, heading θ, fuel m_f, coolant temperature T, reactor electric output P_e, and capacitor energy E. Each tick applies these updates in order:

| # | Update | Model |
|---|---|---|
| 1 | Allocate power from `P_e[k]` (§5.2) | Gives each load its satisfaction `sat` for this tick |
| 2 | `θ[k+1] = θ[k] + clamp(wrap(θ* − θ[k]), ±ω_max·Δt)` | Rate-limited turn; a turn finishes on the tick it comes within reach |
| 3 | `m[k+1] = m[k] − min(m_f, |F|·Δt / (Isp·g₀))` | Propellant used this tick |
| 4 | `Δv_thrust = Isp·g₀·ln(m[k]/m[k+1])` along heading (plus lateral jink) | Exact rocket equation over the tick |
| 5 | `v[k+1] = v[k] + Δv_thrust + Σ g_i(r[k])·Δt` | Velocity first… |
| 6 | `r[k+1] = r[k] + v[k+1]·Δt` | …then position (semi-implicit / symplectic Euler: orbits stay bounded over hundreds of ticks) |
| 7 | `P_e[k+1] = P_e[k] + α·(s·P_max·I_reactor − P_e[k])`, `α = 1 − e^(−Δt/τ)` | First-order reactor lag in discrete form (α ≈ 0.39 per tick for τ = 20 s); s is the setpoint, I_reactor the reactor's integrity |
| 8 | `T[k+1] = T[k] + Δt·(P_e/η + Q_drive − εσA(T[k]⁴ − T_bg⁴)) / C` | Lumped coolant loop with Stefan–Boltzmann rejection (explicit step; stable for the game's constants, checked by a test) |
| 9 | `E[k+1] = min(E_max, (1 − λΔt)·E[k] + P_charge·sat·Δt)` | Capacitor bank with leakage |

Starting constants: m_dry 2,000 t, fuel 150 t, thrust 4 MN (~0.19 g), Isp 3,000 s, P_max 500 MWe at η = 35% efficiency (the coolant loop carries the reactor's full thermal power P_e/η), C = 2.5×10⁸ J/K, radiators 20,000 m² deployed vs 1,500 m² stowed.

Design targets these produce:
- Reactor at 40% with radiators **deployed** gives an equilibrium of ~865 K (safe).
- The same reactor with radiators **stowed** heads toward ~1,650 K and crosses critical (1,300 K) in ~34 ticks and trips the SCRAM at ~47. **Running dark has a clock on it.**
- Thresholds: 1,100 K warning; >1,300 K random subsystem degradation; 1,450 K auto-SCRAM (unless overridden); 1,700 K containment failure (game over).

### 5.2 Power bus
Loads: Life Support, Drive, Sensors, Weapons (charging + PD + FC radar), EW. Each has demand from its current state. Supply is P_e. Allocation follows Engineering's **priority order**. Each load gets a **satisfaction** in [0, 1] that scales its performance (thrust, sensor gain, charge rate, PD kill chance, jam power). Unsatisfied life support raises crew fatigue.

### 5.3 Signatures and detection
- **IR signature** = radiated heat (εσAT⁴) + plume (∝ throttle) + transients (coolant flush).
- **EM signature** = baseline + active radar + FC radar + jamming (EMCON minimizes).
- **Passive SNR** ∝ eff · (IR·G_ir + EM·G_em) / R².
- **Active SNR** ∝ eff / (R⁴ · (1 + J)), where jamming noise J ∝ P_jam / R². This gives natural **burn-through** at short range.
- P_detect = 1 − e^(−SNR/2). Measurement σ = R·k/√SNR (passive k ≈ 0.02, active k ≈ 0.001).
- **Decoys** compete for each measurement in proportion to signature, so tracks can get seduced.

Resulting ranges (the manual's reference chapters print the exact values): a cold, coasting ship is passively detected at ~150–200 km, and a burning drive at ~4,000 km. Search radar reaches ~240 km (fire-control radar ~340 km); jamming pushes search radar in to ~100 km, or ~160 km with ECCM.

### 5.4 Tracking
Per-axis constant-velocity Kalman filter (state `[p, v]`, process noise from assumed target acceleration). Tracks coast between measurements, and their covariance grows. Prediction includes **known gravity** from scenario bodies (it is charted), so only unmodelled thrust counts as process noise. A track is dropped when σ exceeds ~150 km.

### 5.5 Weapons
- **Railgun:** time of flight from estimated range / slug speed (8 km/s). The aim point is the FC track extrapolated. The actual miss is the distance between the true target position (including its *real* acceleration and jinks) and the aim point, plus dispersion. A hit lands if the miss is less than the target's effective radius (larger with radiators deployed). Calibration with a perfect track against a stowed target: ~100% inside 100 km either way; at 150 km 85% vs 71% evasive; at 200 km 66% vs 3% evasive. **Evasion and burns matter at long range, not up close.**
- **Tactical's displayed Pk** = 1 − exp(−r² / 2σ²), with σ² = σ_pos² + (σ_vel·tof)² + (½·a_guess·tof²)² + dispersion². That is an *estimate*, and it can be optimistic.
- **Missiles:** point masses with limited burn (250 m/s², 60 s). Guidance is evaluated once per tick: zero-effort-miss correction across the line of sight, plus a boost along it until 40% of the burn is left in reserve for terminal homing. Midcourse uses the launcher's coasted FC track, and the terminal seeker uses truth inside ~40 km. Missiles move once per tick like ships. A hit is resolved **within the tick** in closed form: if the straight-line relative path passes within the target radius plus the miss the seeker can still correct (`½·a_max·t²`, where t is the seeker's homing time before closest approach, computed from where the path enters seeker range), it hits. Seduction by decoys is rolled at seeker acquisition. Point defense rolls once per tick, with kill chance `1 − e^(−λ·t_inside)` for the time the missile spends inside 15 km. Calibration: undefended targets are nearly always hit; point defense kills ~40%; two decoys cut hits to ~30%.
- **Damage:** hull points plus a random subsystem integrity hit. Integrity scales the subsystem's performance.

### 5.6 Crew
- **Fatigue** builds with alert level and life-support shortfall, and recovers at Green. Above a threshold, orders can *fumble* (+1 tick).
- *(Later)* named officers with traits, skills, injuries.

### 5.7 Gravity and mild orbital mechanics

The game stays **2D**, with a light orbital layer:

- **Bodies on rails.** A scenario may define a few gravitating bodies (a moon, a gas giant, a station). Each is either fixed or on a precomputed circular orbit. They are never integrated, so they stay cheap and predictable.
- **Point-mass gravity on ships, missiles, and slugs:** `g_i(r) = −GM_i (r − r_i) / |r − r_i|³`, summed over bodies, evaluated at `r[k]`, and applied in the same per-tick velocity update as thrust (§5.1, step 5). Missile guidance also accounts for it.
- **Orbital elements for Helm.** From specific energy `ε = v²/2 − GM/r` and angular momentum `h = r × v` relative to the dominant body: semi-major axis, eccentricity, periapsis/apoapsis, period, or "escape trajectory" when ε ≥ 0. Shown in `show orbit`, answered by `ask helm periapsis`, and used in Helm's advice ("Periapsis 180 km below the surface: impact in 22 ticks").
- **Trajectory projection.** Officers run the same per-tick update forward on our ballistic path (no thrust) for CPA and collision warnings.
- **Line-of-sight occlusion.** Bodies block sensors: if the line between two objects crosses a body's radius, there is no detection, no radar, and no jamming. Hiding behind a moon is a real tactic, and it costs trajectory and time.
- **Collision.** Crossing a body's radius destroys the ship (a defeat condition).

Scale targets for "mild": gravity is small next to the drive (a small moon at a few thousand km gives ~0.1–0.5 m/s², versus ~1.9 m/s² for the drive). Orbital periods are hundreds of ticks, so within one scenario orbits **bend** trajectories without dominating them. Example: a moon-class body (GM ≈ 4.9×10¹² m³/s²) at r = 2,000 km gives v_circ ≈ 1.6 km/s and a period of ≈ 800 ticks.

---

## 6. Scenarios

**One-off scenarios only** for now; there is no campaign or persistence between missions. Scenarios are data-driven definitions: briefing, time limit, initial world, objectives, and enemy doctrine. Each scenario starts from a seed, so it can be replayed and shared ("seed 4417 is brutal").

Two scenarios exist: **Sandbox**, a training run where the contact does not fight back, and **Picket Duty**, the real mission (the default).

**Picket Duty:** An unknown contact is coasting dark toward your patrol beacon. Hold within 500 km of the beacon until relief arrives (T+90), or neutralize the contact.
- Win: enemy destroyed / enemy withdraws beyond 500 km / relief arrives.
- Lose: hull 0 / containment failure / collision with a body / outside the patrol zone for more than 5 ticks.

The enemy runs the **same ship model** with a simple doctrine state machine (search, engage, withdraw). It has its own sensors and tracks on *us*, so our signature management really matters.

**Fleets and names.** The player serves in the **United Earth Navy (UEN)**. Its ships are named "UEN" plus a formal word of courage or exploration (UEN Gallant, UEN Fortitude, UEN Expedition), and its classes take Latin names (Justiciar-class frigate, Custos-class corvette). The enemy is **the Hive**, an insect-like species known only through UEN intelligence: its classes carry insect reporting names (Hornet-class frigate, Locust-class corvette) and its ships go by class and hull number (Hornet 07). Both names come from the seed alone, without touching the simulation's random numbers, so a seed always gives the same ships and the same encounter. The catalog lives in `internal/game/fleets.go` and the manual's fleets chapter is generated from it. Only the frigates fly today; the other classes are there for future scenarios.

Scenarios can define gravitating bodies (§5.7). Picket Duty takes place near a small moon: the beacon sits in a slow orbit, the contact's approach curves, and the moon offers a place to hide from sensors at the cost of a more complicated trajectory.

**Current baseline (Picket Duty, weapons free, 40 seeds).** A captain who gives no orders survives to relief about half the time. `sens | tac | helm attack` wins ~37 of 40. Standing links alone change little; they pay off alongside jobs and manual fire orders. Tuning against targets is M8.

Future one-off scenarios: escort, blockade run, search-and-rescue in a debris field, gravity-well slingshot, and multi-contact fleet actions.

---

## 7. Interface: the bridge shell

The game is played by **typing commands** into a shell-like prompt, the way you would operate a real ship's console. The screen gives you context, and the shell is how you act.

### 7.1 Principles

- **One shell, one grammar, everywhere.** A small set of **global commands** works at every station. Each **role adds its own command set**, and the role you are playing defines exactly what you can do.
- **Your role is your permission set.** Typing a command that belongs to another station doesn't fail silently. It tells you who owns it and how to get it done (e.g. as captain, order that officer).
- **Typing never advances time; only time commands do.** You can read, query panels, plan and check costs freely. The clock moves only with `execute`. Orders that take ticks (including the captain's own queries) start immediately but only progress when time advances (D10).
- **Every order shows its cost before it runs.** Append `?` to see how long it takes and whether it would be refused now.
- **Commands are the single source of action.** Shell commands, officer doctrine, and (later) network players all produce the same `Order` objects (§8). The shell is a thin, testable layer.

### 7.2 Screen layout

```
 ◢ STAR BRIDGE ◣   UEN Frontier · PICKET DUTY · T+014/090   ALERT YELLOW   WEAPONS FREE
╭─◆ STATION REPORTS ─────────────────────╮╭─◆ FORECAST · end of T+015 ───────────────╮
│ HELM T+012 ● Heading 212, 1.40 km/s.   ││ XO   Running: attack (job 2). Tactical   │
│ TAC  T+012 ● No fire-control track.    ││      fires at Pk ≥ 40%; ...              │
│ ENG  T+012 ● Coolant 788 K (+9 K/t).   ││ C1   ~311 km next tick (closing 777 m/s) │
│ SENS T+012 ▲ C1 bearing 238, 332 km.   ││ [JOB 2] HELM will point at: closing      │
│ EW   T+012 ● Detectable to ~1148 km.   ││ SHIP coolant 802 → 808 K                 │
╰────────────────────────────────────────╯╰──────────────────────────────────────────╯
╭─◆ BRIDGE LOG ─────────────────────────────────────────────────────────────────────╮
│ T+014 XO: CLOSING C1 at 318 km, closing 777 m/s; hull 100%. Your call:            │
│ T+014   1  Evade     ew | helm evade                                              │
│ T+014   2  Go dark   eng | ew | helm hide                                         │
╰───────────────────────────────────────────────────────────────────────────────────╯
╭─◆ COMMAND · CAPTAIN · standing by ────────────────────────────────────────────────╮
│ CAPT T+014 ⟫                                                                      │
│ ⏎ execute · Tab commands & options · ↑↓ history · PgUp/PgDn log · help · manual   │
╰───────────────────────────────────────────────────────────────────────────────────╯
```

- **Header:** ship, scenario, mission clock, alert, ROE.
- **Dashboard:** the default summary for your role. For the captain that is the report board; for a station it is a compact version of its console (§4.2–4.6). Beside or under it, the **forecast** (§4.9; Ctrl+F swaps it in on small consoles). Add more views with `pane` (§7.4).
- **Output:** scrollback of command results, officer replies, and events (filterable with `log`).
- **Prompt:** `ROLE T+NNN ⟫`. Tab opens a completion menu of commands, arguments and XO options, each with a one-line description.

### 7.3 Grammar

```
command   := verb { arg } { --flag[=value] }
          |  "@" station ( command )          # route a command to another station (captain)
line      := command { ";" command }           # queue several commands in order
```

- **Verbs and arguments** are lowercase words with unique-prefix abbreviation (`rad dep` = `radiators deploy`). Numbers take optional units (`range 50km`, `heading 090`, `reactor 80%`).
- **Key-value arguments** for queries: `ask eng ticks-to-critical reactor=80`.
- **`;` queues commands.** Each station (including the captain) keeps an **order queue of up to 3 orders**: queued orders start in sequence as the station becomes free. `cancel` clears the queue.
- **`@station`** is shorthand for `order station …` (captain only): `@eng reactor 60` = `order eng reactor 60`.
- **Preview:** append `?` to any command to see how long it takes and whether it would be refused now, without executing it: `@tac fire 2 ?` → "fire 2: 1 tick (captain relays) + 1 tick at TAC · would be refused now: weapons are on HOLD (captain: @tac roe free)".
- **Pipelines** give objectives: `sens | tac | helm attack` is `task attack sens|tac|helm` (§4.8).
- **Aliases** for repeated sequences: `alias quiet = posture eng cold-running; @ew emcon on; posture sens passive` (everything after `=` is the body, `;` included).

### 7.4 Global commands (every role)

| Command | Time cost | Purpose |
|---|---|---|
| `help [cmd]`, `?` | free | Commands available to your role; detailed help per command |
| `whoami` | free | Your role, authority, and current busy/queue state |
| `status` | free | Your role's summary (for captain: the report board as of last reports) |
| `show <panel>` | free | Print a panel from **your role's** knowledge into the output (e.g. `show map`, `show power`) |
| `doctrine [station]` | free | Postures and their rules, and what each officer is set to |
| `jobs` / `links` | free | Running objectives (§4.8) / standing links (§4.10) |
| `xo` | free | The XO's read of the situation and the current numbered options (§4.9) |
| `forecast` (alias `fc`) | free | What happens at the end of the next tick (§4.9) |
| `pane <1-4> <view>` / `pane <n> close` | free | Pin a read-only view (`show`, `status`, `log`, `queue`, `doctrine`, `whoami`, `jobs`, `links`, `xo`, `forecast`) to a numbered pane inside the bridge screen; it re-renders every tick. Panes sit beside the log on wide consoles (≥120 columns) and in a row above it otherwise |
| `pane <n> back [N]` / `fwd [N]` / `live` / `prev` | free | Pane history: step through the per-tick snapshots (120 kept), return to live, or restore the pane's previous command |
| `textspeed slow\|normal\|fast\|instant` | free | How fast new log text types out; Enter on an empty line shows it all |
| `chatter on\|off` | free | Show officers' routine doctrine actions in the log |
| `manual [chapter]` (alias `man`) | free | Full-screen ship's manual: how to play, every station (generated from the order catalogue), the physics |
| `menu` (or Esc) | free | Pause menu: resume, new game, manual, quit |
| `log [station] [--level=warn] [-n N]` | free | Filter the event log |
| `history` | free | Command history (also ↑/↓ at the prompt) |
| `queue` / `cancel [all]` | free | Inspect or clear your order queue / current order |
| `execute [-n N]` (aliases `exec`, `x`) | advances time | The only time command. Bare: run until a station becomes free, a warning fires, or 10 ticks pass. `-n N`: run exactly N ticks (max 30) |
| `alias`, `unalias` | free | Command macros |
| `brief` | free | Re-read the scenario briefing and objectives |
| `clear` | free | Clear output |
| `quit` / `exit` | free | Leave the game |

### 7.5 Role command sets

Every role command is either an **order** (uses your busy slot for its duration) or a **view** (free, only shows your own knowledge). The commands below map 1:1 to the orders in §4.

**Captain**

| Command | Ticks | Notes |
|---|---|---|
| `order <station> <command…>` / `@station …` | 1 + station's duration | Routes any station command; overrides that officer's doctrine for this order |
| `<st> \| <st> … <objective>` / `task <objective> <st\|st…>` | 1 (2 for three or more stations) | Give an objective: find, attack, evade, hide (§4.8) |
| `break <n\|name\|all>` | 1 | End a job |
| `link <from> > <to>` / `unlink <from> > <to>\|all` | 1 | Wire or remove a standing link (§4.10) |
| `<n>` | as the option's commands | Take the XO's option n (§4.9) |
| `posture <station> <name>` | 1 | Set an officer's doctrine (§4.7) |
| `posture ship <routine\|run-silent\|defense\|battle>` | 2 | Coordinated ship-wide posture |
| `alert <green\|yellow\|red>` | 1 | |
| `roe <hold\|free>` (also `@tac roe …`) | 1 | Weapons release |
| `authorize <on\|off>` (also `@eng authorize …`) | 1 | Engineering safety override |
| `report` | 1 | Status round: fresh reports from every station |
| `ask <station> <topic> [k=v…]` | 1 | Targeted question; answer from station knowledge |
| `briefing <station>` | 2 | Detailed briefing: key figures with trends, alternatives ranked with trade-offs |
| `crosscheck <stA> <stB>` | 2 | Surface disagreement between stations' beliefs |

`ask` topics are defined per station and tab-completable: `helm cpa|fuel|periapsis|beacon`, `tac pk [range=50km]|magazine`, `eng ticks-to-critical [reactor=80]|power-margin`, `sens track-confidence|contact-class`, `ew detected-by|signature`.

**Helm:** `heading <deg>` · `throttle <0-100>` · `point <at|away|beacon|prograde|retrograde|radial-in|radial-out>` · `evasive <on|off>` · views: `show nav`, `show map`, `show orbit`
**Tactical:** `charge <on|off>` · `fire [1-4]` · `launch [1-2]` · `lock` / `unlock` · `pd <on|off>` · views: `show weapons`, `show map`
**Engineering:** `reactor <0-120>` (over 100 needs the override) · `radiators <deploy|stow>` · `flush` · `priority <load>` (moves one load to the top) · `repair <subsystem>` · `restart` · views: `show power`, `show thermal`, `show damage`
**Sensors:** `scan` · `active <on|off>` · `handoff` · `analyze` · views: `show contacts`, `show track`, `show map`
**EW:** `jam <on|off>` · `eccm <on|off>` · `emcon <on|off>` · `decoy` · `analyze` · views: `show signature`, `show emissions`

Officers acting under doctrine issue these same commands, and their actions are logged in the same words with the reason (e.g. `ENG (cold-running): radiators stow: running dark.`). That makes the AI legible and teaches the command language.

### 7.6 Authority and errors

Every command declares which roles may use it. The shell checks, in order:
1. **Known command?** If not: "unknown command `radiator`. Did you mean `radiators`?" (suggestions come from your own role's commands).
2. **Your role?** If the command belongs to another station: "`reactor` is an Engineering command. As captain: `@eng reactor 60`." If you are not the captain: "Not your station. Engineering owns `reactor`."
3. **Authorization?** "`fire` requires WEAPONS FREE. Captain has set HOLD."
4. **Preconditions?** "`fire`: no fire-control track. Ask Sensors for a `handoff`, or link `sens > tac`."
5. **Busy?** The order is queued: "Queued behind `repair drive` (2t left). Position 1."

Errors are themselves in-world. They teach the ship's chain of command and data flow.

### 7.7 Quality of life

- A Tab completion menu for verbs, stations, enum values, panels, `ask` topics, links and XO options, with a description of each; ↑/↓ history.
- `x` is all it takes to advance a turn, and typing a digit takes an XO option, so turns stay quick. Enter on an empty line finishes text that is still typing out.
- Keys: Ctrl+F swaps the forecast in on small consoles, PgUp/PgDn scroll the log, Esc opens the menu.
- *Planned (M8):* headless replays from a seed plus a file of commands, for tests and balance runs.

### 7.8 Widgets

Panels render with threshold-colored bar gauges, sparklines (`▁▂▃▄▅▆▇█`), a heading tape (HUD strip), a character-grid tactical plot with range rings and an uncertainty ring, a power table, and the report board. Colors encode status level (nominal / caution / warning / critical). Station consoles (§4.2–4.6) are made of these panels; the captain only sees panels built from reports.

---

## 8. Architecture

```
cmd/starbridge/        main: flags (--role, --seed, --scenario, --version)
internal/sim/          physics: vec, per-tick ship update, power, thermal, detection,
                       tracks (Kalman), missiles, decoys, railgun, world tick
internal/game/         decision layer: stations, order defs (duration / checks /
                       effects), order lifecycle, station knowledge, reports,
                       queries & answers, doctrine/postures, alert / ROE,
                       fatigue, objectives and links, XO and forecast,
                       enemy AI, scenarios, outcome checks, history
internal/manual/       in-game manual: hand-written and generated chapters
internal/shell/        command language: lexer/parser, command registry
                       (verbs, args, roles, run), authority checks,
                       completion menu, aliases, preview (`?`), panes
internal/ui/           Bubble Tea model: header, dashboard, forecast, log,
                       prompt; panel widgets
docs/                  this document
```

**Boundaries:**
- `sim` knows nothing about stations or UI.
- `game` owns *who knows what*. It builds station-scoped views and reports, and never hands truth to the UI.
- `shell` turns text into `Order`s and view requests. It checks the player's role against each command's allowed roles, and never touches `sim` directly.
- `ui` renders only what `game` exposes for the player's role.
- Orders are data: `OrderDef{Verb, Role, Summary, Args, Base, Physical, Check, Start, Complete, Describe, Captain}` in `internal/game`. The shell registers every order as a command automatically, so adding a capability means adding one definition. Officer doctrine emits the same orders, so AI actions read like typed commands in the log. This also makes networked play and replays (seed + order log) straightforward.
- Global and view commands (`help`, `execute`, `pane`, …) are registered in `internal/shell/globals.go`.

**Determinism:** a seeded PCG RNG plus an ordered order log gives exact replays. That is useful for bug reports and balance tests.

**Testing:** unit tests for the update rules (thermal equilibrium, rocket equation, reactor lag, orbit stability, Kalman convergence), game tests (durations, busy stations, auth checks), shell tests (parsing, abbreviations, role permissions, error messages), and UI tests (layout, streaming, completion). Scripted replays and headless "bot" playthroughs that check balance targets are planned for M8.

---

## 9. Distribution

- `go install github.com/ashahide/star-bridge/cmd/starbridge@latest`
- Every push to `main` is a release: the workflow tests, tags the version (named in the release PR title, otherwise the next patch) and GoReleaser publishes Linux/macOS/Windows binaries, with the version via ldflags.
- GitHub Actions: `go vet`, `go test -race`, build matrix.
- Pure Go, no cgo.

---

## 10. Roadmap

| Milestone | Scope |
|---|---|
| **M0 Scaffold** ✅ | Module, CI, README, this doc, empty UI with header / output / prompt |
| **M1 Physics core** ✅ | Per-tick ship update, power bus, thermal, detection, tracks, gravity bodies and occlusion, world tick, plus tests |
| **M2 Decision layer + shell** ✅ | Orders, captain and station busy model and queues, advance modes, log, reports, queries; command parser, registry, role permissions, global commands, completion |
| **M3 Crew doctrine** ✅ | Posture rule engine, default and optimized postures, ship-wide postures |
| **M4 Playable slice** ✅ | Captain role end to end, station roles playable, Picket Duty, enemy AI, win/lose |
| **M5 Objectives** ✅ | Reactive postures; captain objectives as pipelines (find, attack, evade, hide); links between piped stations; station-to-station requests; Tab completion menu |
| **M6 XO and forecast** ✅ | End-of-tick forecast from our own knowledge (stations tagged YOU / JOB n / AUTO; contact, missiles, crossings, heat); encounter phases; XO decision points with numbered options, real commands and predicted effects |
| **M7 Standing links** ✅ | `link sens > tac`: five data and cue links the captain wires up, independent of objectives; one feed out and one in per station; LINK tag in the forecast; cues for station players; XO "Wire links" option |
| **M8 Balance** | Headless bot runs, tuning against the calibration targets above |
| **M9 Depth** | Named officers and traits, more one-off scenarios, scenario authoring guide |
| **M10 AI captain / multiplayer** | AI captain that gives orders to a human playing a station, then one player per station over the network |

---

## 11. Decisions log

| # | Decision | Date |
|---|---|---|
| D1 | The captain never sees station consoles directly. The captain gets synthesized reports and recommendations, and querying an officer costs time | 2026-12-06 |
| D2 | Stations act on their own under doctrine: a default posture plus a few optimized postures (defense, speed, stealth, …) that the captain sets | 2026-12-06 |
| D3 | One-off scenarios only for now; no campaign | 2026-12-06 |
| D4 | The game is played by typing commands in a shell-like prompt: global commands work everywhere, and each role has its own command set that limits what it can do | 2026-12-06 |
| D5 | The player can pick any role (captain or a station). Captain is the primary experience; an AI captain for station roles comes later (M10) | 2026-12-06 |
| D6 | Captain queries cost only the captain's time; they don't interrupt officers | 2026-12-06 |
| D7 | Reports are honest: they carry real uncertainty, but officers never misreport | 2026-12-06 |
| D8 | 2D simulation with mild orbital mechanics: bodies on rails, point-mass gravity, orbital elements, line-of-sight occlusion | 2026-12-06 |
| D9 | Plain win/loss outcomes for now; no scoring | 2026-12-06 |
| D10 | The clock only advances on the explicit time command (`execute`), even while the captain is busy | 2026-12-06 |
| D11 | Each station (and the captain) has an order queue of up to 3 orders | 2026-12-06 |
| D12 | The simulation is fully discretized: one explicit update rule per quantity per tick (Δt = 10 s). No ODE integration and no substeps | 2026-12-06 |
| D13 | Order timing: settings and toggles (throttle, reactor, jam, alert, fire, decoy, …) take effect when the order **starts**, and the station stays busy for the duration. Physical work (radiators, repairs, hand-off, analysis, reactor restart) takes effect when it **completes**. An FC lock is both: the radar emits from the start, and the lock is acquired at completion. Captain relays deliver the order at the end of the captain's tick | 2026-12-06 |
| D14 | Until the AI captain exists (M10), a player in a station role sails under standing orders: weapons free | 2026-12-06 |
| D15 | A direct order on a *setting* (reactor, radiators, throttle, course, radar, jamming, EMCON, FC radar, …) is **held**: doctrine leaves it alone until the captain sets that station's posture again. Actions (fire, repair, scan, …) are not held. A direct order preempts any doctrine order in progress. `execute` does not stop for doctrine's own work | 2026-12-06 |
| D16 | Doctrine rules are data: `If` (space-separated conditions over named, knowledge-only metrics, e.g. `coolant>1050 !radiators`), `Do` (an order line, with `{param}` placeholders) and `Why`. The station the player mans runs no doctrine | 2026-12-06 |
| D17 | One time command, `execute` (alias `x`): bare runs until something needs the player; `-n N` runs exactly N ticks. Replaces `wait`/`next` | 2026-12-06 |
| D18 | Fire-control radar is range-gated: only decoys within max(3σ, 2 km) of the predicted target can steal its measurements. Search sensors stay fully seducible. Without the gate one decoy permanently blinded an attacker's fire control | 2026-12-06 |
| D19 | Scenarios are Go data (`Scenario`: briefing, clock, setup, checks). The enemy runs a search/engage/withdraw state machine on its own knowledge, one combat action at a time, and brakes into a ~70 km standoff | 2026-12-06 |
| D20 | New log text types out (default 150 chars/s, set with `textspeed`; capped at 8 s per command) and dashboard/pane lines that changed since the last command are highlighted, so the player can see what a command changed. Never blocks input | 2026-12-06 |
| D21 | Panes keep one snapshot per tick (120 ticks) at their last drawn size, taken by a game end-of-tick hook. Looking back is free and stays on the same moment as time passes | 2026-12-06 |
| D22 | The manual's reference chapters take their numbers from `sim.DefaultSpec()` and the sim constants, so most cannot drift from the game (a few descriptive lines are still hand-written); every hand-written chapter ends with examples | 2026-12-06 |
| D23 | Postures are reactive only; proactive work is captain objectives given as pipelines (`sens \| tac \| helm attack`). Piped stations link with real effects (FC feed, sensor fusion, steady platform, cued evasion). Firing while accelerating widens dispersion so Helm–Tactical coordination matters | 2026-12-06 |
| D24 | The captain always sees an end-of-tick forecast built from our knowledge only, with every action tagged YOU / JOB n / AUTO, and the XO turns phase changes into numbered decisions whose options are real commands with predicted effects | 2026-12-06 |
| D25 | Standing links are a constrained choice (one feed out, one in per station) and add cue rules ahead of postures but never override a job; they support action rather than replace it | 2026-12-08 |
| D26 | Naming schema: UEN ships are "UEN <virtue or word of exploration>" in Latin-named classes; Hive classes carry insect reporting names and its ships go by hull number. Names derive from the seed alone, so they never perturb the simulation | 2026-12-08 |

## 12. Open questions

None right now. Add new questions here as they come up.
