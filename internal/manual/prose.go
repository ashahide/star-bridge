package manual

import "github.com/ashahide/star-bridge/internal/game"

// Hand-written chapters. Lines in ALL CAPS render as section headings.
// Keep lines under ~78 columns so they fit the reader at 80+ columns.

const quickstart = `
You have the bridge of a UEN frigate. Time stands still until you move it.
Typing, reading, previewing and asking for help never cost time.

THE FIVE COMMANDS TO LEARN FIRST
  help                 what your role can do
  help task            objectives: the captain's main tool
  execute  (or  x )    let time run until something needs you
  status               the report board (captain) or your console
  manual <chapter>     this manual, e.g.  manual objectives

Press Tab at any point for a menu of what can come next.

YOUR XO HELPS
At each turn of the fight the XO stops time and offers numbered options:
type an option's number to take it, or give your own orders. The FORECAST panel
always shows what happens at the end of the next tick, and who is behind
each action: YOU, a JOB you gave, or AUTO (an officer reacting).
See  manual xo .

AS CAPTAIN YOU SET OBJECTIVES, NOT KNOBS
On their own, your officers only REACT: they keep the plant cool, arm
point defense when missiles come, drop decoys, hold near the beacon.
Finding, attacking and evading are OBJECTIVES you give to a group of
stations, written as a pipeline:
  sens | ew find              find and identify the contact
  sens | tac | helm attack    close and kill it
  ew | helm evade             survive its fire
  eng | ew | helm hide        go dark
Stations in a pipeline LINK: they share data and act on each other's
cues. Sensors piped to Tactical feeds it a fresh track every tick; Helm
piped to Tactical holds the ship steady when Tactical has a shot.
  jobs                 what is running        break 2 / break all   stop

YOUR OTHER LEVERS
  @tac roe free          weapons free: Tactical may fire (attack needs it)
  @eng reactor 80        a single order to a single station (1 tick)
  ask tac pk             a question (answered next tick)
  posture ship defense   how officers react when not on a job

PREVIEW BEFORE YOU COMMIT
Append ? to see the cost and whether it would be refused:
  CAPT ⟫ sens | tac | helm attack ?

KEEP AN EYE ON THINGS
  pane 1 show map      a live map beside the log, updated every tick
  pane 2 jobs          who is on which job, doing what

Esc opens the menu. If you are new, read the next chapter:
manual walkthrough.

EXAMPLES
  sens | ew find; x      task Sensors and EW, then let time run
  x -n 3                 run exactly 3 ticks
  help attack            what each station does on an attack job
  @eng radiators stow ?  what would stowing the radiators cost?
  log --level=warning    only the important log lines`

const walkthrough = `
A first game of Picket Duty as captain, step by step. Your seed will differ
in detail; the shape of the fight will not.

1. SET UP YOUR SCREEN (free)
  pane 1 show map
  pane 2 jobs
The map shows you (arrow), the contact (◆) with its uncertainty ring (∘),
the beacon (⊕) and the moon (░). The jobs pane shows what each tasked
station is doing. Panes update every tick.

2. FIND THE CONTACT
  sens | ew find
  x
Sensors and EW fuse their data (passive sensitivity doubles). Within a
few ticks Sensors reports "new contact C1" and time stops: new contacts
are warnings. Sensors analyzes it; EW works out how well it sees us.

3. DECIDE WHAT YOU ARE WILLING TO DO
Weapons start on HOLD (the header badge). If you mean to fight, free them:
  @tac roe free          (or just  roe free ; Tab under @tac lists it)
Then give the attack. Sensors keeps Tactical's track fresh, Helm closes to
about 150 km, brakes onto the firing line and holds steady for each shot:
  sens | tac | helm attack
Sensors leaves the find job for the attack (a station works one job). EW
stays on find. You can pipe it into the attack instead to jam their fire
control, or put it with Helm on evade (Helm too is one job at a time).

4. ASK BEFORE YOU GAMBLE (1 tick each)
  ask sens contact-class        what is it?
  ask ew detected-by            is it tracking us?
  ask tac pk range=80km         how good would our shot be at 80 km?

5. EXPECT MISSILES
Around T+25 the raider usually fires a pair. Officers react on their own:
  SENS: missile launch detected from C1, inbound!
Tactical arms point defense, EW drops a decoy. Each hit costs 30% hull.

6. THE GUN FIGHT
The raider brakes to hold about 70 km away and fires when its Pk passes
40%. EW calls its fire-control lock:  EW: fire-control lock on us from C1!
Firing from a burning or jinking ship is about 5× less accurate: that is
what Helm in the pipeline fixes. If the fight turns, switch objectives:
  ew | helm evade               jink on EW's warnings
  break all                     everyone back to their postures

7. WIN
Destroy it, drive it more than 500 km from the beacon, or survive until
T+90. Do not stray more than 500 km from the beacon yourself (the attack
job turns back at 450 km). The debrief at the end shows hits and damage.

WHAT TO TRY NEXT TIME
  eng | ew | helm hide          go dark at the start, let it come to you
  sens | tac | helm | ew | eng attack     everyone on the kill
  task attack tac               Tactical alone: no track, no steady ship`

const timeText = `
TICKS
Time moves in ticks of 10 seconds. Nothing happens until you type
execute  (alias  x ). Bare, it runs until something needs you: a station
you gave an order to becomes free, a warning is raised, or 10 ticks pass.
execute -n N  runs exactly N ticks (1 to 30), whatever happens.

ORDERS TAKE TIME
Every order has a duration in ticks. Crew work (a repair, a scan, an
analysis) is scaled by the alert condition:
  GREEN ×1.25 (rounded)   YELLOW ×1   RED ×0.75 (rounded, minimum 1)
Physical work, like a turn, takes as long as physics says: the ship turns
3°/s, so 30° per tick, 6 ticks for a full reversal.

ONE THING AT A TIME
Each station, and the captain, works on one order at a time. Up to 3
more can wait in its queue. Five stations work in parallel. A relayed
order costs the captain 1 tick before the station even hears it.

WHEN ORDERS TAKE EFFECT
Settings and switches act when the order STARTS: throttle, reactor,
charge, pd, active, jam, eccm, emcon, fire, launch, decoy, flush, alert.
Physical work acts when it COMPLETES: radiators, repair, restart,
handoff, analyze, turns (heading/point).
lock is both: the radar emits from its first tick, and the lock is
acquired when it completes.

FATIGUE
Fatigue (0-100) rises 1/tick at RED, 0.3 at YELLOW, and recovers 0.8 at
GREEN; failing life support adds 1/tick. Above 50, each crew order has a
(fatigue-50)% chance of a fumble that adds a tick.

REQUESTS BETWEEN STATIONS
Manning a station, you can ask another one for something the same way
the captain relays an order:  @helm throttle 0  costs 1 tick of your
station's time, then the other station carries it out.

CANCELLING
cancel  stops your current order;  cancel all  also clears the queue.
Cancelling a turn stops the ship turning where it is.

EXAMPLES
  CAPT ⟫ @eng repair drive ?
  repair drive: 1 tick (captain relays) + 4 ticks at ENG
  CAPT ⟫ alert red
  CAPT ⟫ @eng repair drive ?
  repair drive: 1 tick (captain relays) + 3 ticks at ENG
    duration adjusted for alert RED

  TAC ⟫ @helm evasive off                   a request to Helm (1 tick)
  ENG ⟫ reactor 60; radiators stow; flush    three orders, two queue
  ENG ⟫ queue                                see them
  ENG ⟫ x -n 4                               run 4 ticks`

const enemyText = `
THE ENEMY
The raider is a Hornet-class frigate, a match for our Justiciar with the
same physics and its own sensors (see  manual fleets ). It knows only what
its sensors tell it: our heat, our drive plume and our radar give us away.
It runs a simple doctrine:
  SEARCH    coast dark (radiators stowed, reactor 30%) toward the beacon
  ENGAGE    once its track on us is better than ±20 km inside 300 km:
            hand off to fire control, lock FC radar inside 220 km,
            launch missiles in pairs every 12 ticks inside 250 km,
            fire 2 slugs whenever its Pk estimate is 40% or better,
            jam when it hears our radar, jink when our FC radar is on it,
            brake to hold about 70 km away
  WITHDRAW  below 50% hull or with its weapons wrecked: full burn away
It can do one combat action per tick, like our crew. It uses decoys
against our missiles and point defense when we launch.

EXAMPLES
  ask ew detected-by     EW estimates how well it is tracking us
  @ew analyze            the same, done by EW (2 ticks)
  ask sens contact-class Sensors' analysis: class, heat, damage
  show crew              see your answer arrive in the log`

const captainText = `
THE CAPTAIN NEVER SEES A CONSOLE
Officers see far more of their own domain than you do. You get their
REPORTS: a status, a headline, a few figures and a recommendation. Each
report is a snapshot stamped with the tick it was made; stations report
every 3 ticks on their own.

EVERYTHING COSTS YOUR TIME
  @station order    relay an order: 1 tick of yours, then the station's
  report            fresh reports from everyone              1 tick
  ask st topic      one specific answer                       1 tick
  briefing st       a station's full detail and advice        2 ticks
  crosscheck a b    do two stations agree?                    2 ticks
  alert, roe, authorize                                       1 tick
  a | b objective   task stations with an objective (jobs)   1-2 ticks
  break <job>       end a job                                 1 tick
  posture st name   change how one officer reacts            1 tick
  posture ship name change how every officer reacts          2 ticks
Your own orders queue like anyone's, up to 3 behind the current one.

AUTHORITY ONLY YOU HAVE
  roe hold|free         weapons may not / may fire and launch (@tac roe)
  authorize on          Engineering may run the reactor up to 120% and
                        the SCRAM interlock is disabled (dangerous)
  alert green|yellow|red

RECOMMENDATIONS CONFLICT
Each officer optimizes their own domain. Engineering wants radiators out;
EW wants them stowed so we stay dark; Tactical wants power for the guns.
Weighing those is your job.

EXAMPLES
  sens | tac | helm attack          an objective: 2 ticks, then they work
  @sens active on; @sens scan       two relays: 2 ticks of your time
  ask eng ticks-to-critical radiators=stow reactor=30
     ENG: At 30% reactor, radiators stowed we reach 1300 K in about ...
  crosscheck sens tac
     SENS/TAC: positions differ by 3.1 km (Sensors ±0.4 km, Tactical
     ±2.0 km, age 40 s): consistent.
  briefing tac                      everything Tactical knows, 2 ticks
  alias dark = @eng radiators stow; @ew emcon on; @sens active off
  dark                              one word, three relays`

const reportsText = `
ANATOMY OF A REPORT
  ENG  T+036 ▲ Coolant 1062 K (+18 K/t), reactor 70%.
  │     │    │ └ headline: the one thing the officer wants you to know
  │     │    └ status: ● nominal  ▲ caution/warning  ■ critical
  │     └ when the report was made (it ages; reports refresh every 3 ticks)
  └ station
briefing <station> adds figures, detail and a recommendation:
  Recommend: Deploy radiators or cut the reactor, or we start cooking.

WHAT EACH STATION REPORTS
  HELM  heading and speed, fuel and Δv, closest approach (CPA) to the
        contact, distance to the beacon and the patrol zone edge
  TAC   fire-control track and its error, estimated Pk per slug, range
        and flight time, capacitors, missiles, weapons free/hold, PD
  ENG   coolant temperature and trend, reactor output, power vs demand,
        radiators, flushes left, damage, time to critical heat
  SENS  contact bearing, range, error and closing speed; analysis results
  EW    how far away we can be detected, enemy emitters heard
Every station also shows its doctrine posture, anything doctrine is held
back from doing ("wants to fire 2, but weapons are on HOLD"), settings
you hold by direct order, and posture conflicts with other stations.

THE CAPTAIN'S MAP IS SECONDHAND
show map  plots the contact from the last Sensors REPORT, dead-reckoned
(coasted) to now. Its ring grows with the report's age. A fresh report
round ( report , 1 tick) sharpens it.

EXAMPLES
  status                 the board
  show reports           every report with all its figures
  report; x              fresh reports, then let the tick pass
  briefing eng           Engineering's full story`

const doctrineText = `
Every station you are not manning has an officer. Officers do two kinds
of work:
  OBJECTIVES (jobs)  what you task them with: find, attack, evade, hide.
                     See manual objectives.
  POSTURES           how they REACT when not on a job: keep the plant
                     cool, arm point defense, drop decoys, hold station.
A posture is an ordered list of rules. When an officer is idle, the first
rule whose conditions hold, and whose order is allowed, is carried out,
with the same time cost as if you had ordered it. A job's rules replace
the posture while the job runs. Each action is logged with its reason
(in the bridge log with  chatter on ; always in  log  and  show crew ):
  ENG (balanced): radiators deploy: coolant high.
Rules read top to bottom; earlier rules win. Conditions use the station's
own knowledge only (see manual ref-doctrine for every condition).

AUTHORITY
Officers never exceed your authorizations: no firing under weapons HOLD,
no reactor over 100% without override, no emissions under EMCON. When an
officer wants to and can't, they say so once and it stays in their report.

YOUR ORDERS COME FIRST
A direct order sets aside whatever the officer was doing. Settings you
order directly (reactor, radiators, throttle, course, charge, pd, radar,
fire-control radar, jamming, eccm, emcon, priority) are HELD: officers
leave them alone until you set that station's posture again.
Actions (fire, repair, scan, handoff, decoy...) are never held.

POSTURES ARE BLIND
Each posture optimizes one thing and ignores the rest. Cold-running
Engineering starves the capacitors; defensive EW's jammer gives away a
ship that is trying to hide. Reports flag these conflicts.

THE POSTURES`

const objectivesText = `
THE CAPTAIN'S MAIN TOOL
Officers only react on their own. To make the ship DO something, give a
group of stations an objective, written as a pipeline:
  station | station | ... objective
The stations drop their postures and work the objective together until
you end it. A running objective is a JOB; each has a number.
  jobs                 what is running, who is doing what
  break 2              end job 2 (break attack, break all)
Tasking takes 1 tick of your time, 2 for three or more stations.

ONE JOB PER STATION
A station can work one job. Putting it in a new job takes it out of the
old one; a job left without a station that can carry it ends.

LINKS
Stations piped together share data and cue each other. These are real
effects, not flavor:
  sens → tac   Sensors' track feeds fire control every tick, so Tactical
               never shoots from a stale copy and no hand-offs are needed
  sens + ew    (find) EW's emitter bearings fused into Sensors' picture:
               passive sensitivity ×2, contacts found further out
  helm + tac   (attack) Helm cuts the drive and stops jinking when
               Tactical has a shot. A ship accelerating at a shoots with
               dispersion × (1 + a/0.5 m/s²): full burn ×4.7, jinking ×2.
  ew → helm    (evade) Helm jinks on EW's warnings only; without EW in
               the pipe it jinks all the time, burning fuel and heat
The pipeline reads left to right as data flowing from station to station.

WHAT YOU SEE
  Job 2: sens | tac | helm attack. Sensors feeds fire control. Helm
  steadies for Tactical's shots.
Officers' job actions are routine log lines (chatter on to see them);
jobs  and  show crew  always show them. If you man a station that is in a
job, you get the job's cues and your crewmates' messages instead:
  JOB 2 ATTACK → you: fire 2 → steady platform, Pk ≥ 40%.
  HELM → you: steady, take the shot.

THE OBJECTIVES`

const objectivesExamples = `
EXAMPLES
  sens | ew find                  1 tick, then Sensors and EW hunt
  @tac roe free; sens | tac | helm attack
  sens | tac | helm attack ?      preview: cost and checks
  ew | helm evade                 Helm leaves the attack for evasion
  eng | ew | helm | sens | tac hide
  jobs                            who is doing what
  break attack                    everyone on it back to their postures
  help attack                     the rules each station follows`

const doctrineExamples = `
EXAMPLES
  doctrine                        who is on which posture
  doctrine eng                    Engineering's current rules, in words
  doctrine tac cold                a posture's rules before you pick it
  posture eng cold-running        1 tick
  posture ship run-silent         2 ticks, every officer at once
  @eng reactor 90                 held: balanced won't change it back...
  posture eng balanced            ...until you re-issue the posture`

var stationIntro = map[game.Role]string{
	game.Helm: `
Helm flies the ship. It thinks in vectors: where we are going, how fast,
and how much delta-v (Δv) we have left to change that.

The drive gives about 1.9 m/s² (19 m/s per tick) at full throttle and
burns 1.36 t of fuel per tick doing it: a full tank is about 110 ticks of
burning, or 2.1 km/s of Δv. Fuel never comes back.

Turns are physical: 3°/s, so 30° per tick. A 180° flip takes 6 ticks and
Helm is busy the whole time. The drive pushes along the bow, so turning
comes before burning.

Burns are bright: a full burn is seen thousands of km away. Evasive jinks
add random sideways thrust (35% of full) every tick; they make us hard to
hit at long range, cost fuel, add drive heat, and draw drive power.

"point at/away" uses Sensors' track; "point beacon" our own navigation;
prograde/retrograde/radial use our orbit around the nearest body.`,
	game.Tactical: `
Tactical turns a track into a firing solution. It works from its OWN
fire-control (FC) track, which it gets when Sensors hands one off. That
copy ages: without the FC radar it only gets worse.

lock turns on the FC radar: a narrow beam that needs a cue (an FC track
better than ±20 km), then gives very sharp fixes. It emits: the enemy's
EW hears it. Decoys far from the target cannot fool a locked FC radar.

The estimated Pk (chance one slug hits) is Tactical's belief from its
track's uncertainty and an assumed target acceleration of 0.5 m/s². A
stale track or a jinking target makes it optimistic.

Railguns need charged capacitors: 2 GJ hold 4 slugs; charging draws
60 MW and refills about 1.2 slugs per tick. Missiles are fire-and-forget
on a copy of the FC track. Point defense guards against missiles.`,
	game.Engineering: `
Engineering keeps the ship alive: reactor output, the coolant loop, the
power bus and damage control.

The reactor turns 35% of its heat into electricity; the rest, plus drive
waste, goes into the coolant. Radiators are the only way out. Deployed
they shed about 13× more heat than stowed, but make us bright in infrared
and 1.8× bigger as a target.

At 40% reactor: deployed settles near 865 K; stowed reaches heat damage
(1,300 K) in about 34 ticks and SCRAMs (1,450 K) at about 47. The reactor
follows its setting with a lag: 39% of the gap closes each tick.

When demand exceeds supply, loads are fed in priority order; whatever is
at the bottom browns out (see manual power).`,
	game.Sensors: `
Sensors builds and keeps the picture. Passive sensors listen for heat and
radio emissions: free and silent, but noisy fixes. Active radar gives
sharp fixes out to about 240 km but tells everyone where we are.

Each contact is a tracked estimate with an uncertainty (±). Without fresh
measurements the uncertainty grows; past ±150 km the track is dropped.
Sensors hands tracks to Tactical (handoff) and analyzes contacts
(analyze, 3 ticks, needs a track better than ±10 km): class, coolant
temperature, radiators, thrust and visible damage.`,
	game.EW: `
Electronic Warfare manages who sees whom. It knows our own signatures and
listens for the enemy's emissions: search radar, jamming, and the
fire-control lock that means slugs are coming.

jam raises the noise in enemy radars (until they burn through, about
100 km) but makes us loud. eccm cuts enemy jamming to a third, for 30 MW.
emcon silences all our emitters: radar, FC radar and jammer.
decoys are bright emitters that drag enemy tracks and missile seekers off
the ship. analyze estimates how well the enemy is tracking us.`,
}

var stationExamples = map[game.Role]string{
	game.Helm: `
EXAMPLES
  heading 090               turn to east (3 ticks from north)
  point away; throttle 60   turn tail and open the range
  point beacon              face the patrol beacon
  evasive on                start jinking
  show nav                  heading, velocity, fuel, CPA, beacon
  show map                  plot of the contact from Sensors' track
  As captain:  ask helm cpa     ask helm beacon     @helm throttle 0`,
	game.Tactical: `
EXAMPLES
  charge on                 start filling the capacitors
  lock                      FC radar on (needs a hand-off first)
  fire 2 ?                  check cost and refusals first
  fire 2                    two slugs now
  launch 2                  two missiles
  pd on                     arm point defense
  show weapons              caps, magazine, solution, Pk, inbound
  As captain:  ask tac pk range=60km     @tac fire 2     @tac roe free
  Request:     @helm throttle 0     (from the Tactical console, 1 tick)`,
	game.Engineering: `
EXAMPLES
  reactor 30                less power, less heat
  radiators stow            go dark (2 ticks); watch the heat clock
  flush                     -250 K now; bright flare (3 per mission)
  priority weapons          feed the guns before everything else
  repair drive              4 ticks, +35% integrity
  restart                   after a SCRAM, once below 1,100 K
  show thermal              coolant, trend, time to critical
  As captain:  ask eng ticks-to-critical reactor=60 radiators=stow`,
	game.Sensors: `
EXAMPLES
  scan                      one radar pulse: a sharp fix, 1 tick loud
  active on                 continuous radar
  handoff                   give Tactical the current track
  analyze                   identify the contact (3 ticks)
  show contacts             every contact with bearing, range, error
  show track                the primary track with its plot
  As captain:  ask sens track-confidence     @sens active off`,
	game.EW: `
EXAMPLES
  emcon on                  go silent (kills radar, FC radar, jammer)
  jam on                    degrade their radar; we become loud
  eccm on                   fight their jamming
  decoy                     launch one decoy (4 per mission)
  analyze                   how well are they tracking us? (2 ticks)
  show signature            how far away we can be seen, and why
  show emissions            what we hear from them
  As captain:  ask ew detected-by     @ew emcon on`,
}

const heatText = `
THE COOLANT LOOP
Every tick, one rule:
  T(next) = T + 10 s × (heat in − heat out) / C        C = 250 MJ/K
  heat in  = reactor electric output / 0.35  +  200 MW × thrust
  heat out = ε σ A T⁴   (ε 0.9, σ Stefan-Boltzmann, A radiator area)
A = 20,000 m² deployed, 1,500 m² stowed. Heat out rises with T⁴: a hot
ship sheds heat much faster than a cool one, so temperature settles where
heat out equals heat in (the equilibrium).

EQUILIBRIUM AND TIME TO TROUBLE (from 650 K)
  reactor   deployed settles at   stowed: damage at / SCRAM at
    25%          ~770 K               ~63 ticks / ~122 ticks
    40%          ~865 K               ~34 ticks /  ~47 ticks
    70%          ~995 K               ~18 ticks /  ~23 ticks
   100%         ~1090 K               ~13 ticks /  ~16 ticks
Railgun shots add 30% of their 0.5 GJ to the coolant; full burns add up
to 200 MW.

THRESHOLDS
  1,100 K  warning; a reactor restart needs coolant below this
  1,300 K  components take random heat damage each tick
  1,450 K  reactor SCRAM: output falls to zero (unless overridden)
  1,700 K  containment failure: the ship is lost

RUNNING DARK
Stowed radiators shrink our heat signature about 13× and our hit radius
from 108 m to 60 m. The price is a clock. Flushing coolant (−250 K)
buys time, but the flare is as bright as a burn for a moment.

EXAMPLES
  ask eng ticks-to-critical radiators=stow            how long can we hide?
  ask eng ticks-to-critical reactor=25 radiators=stow  and at minimum power?
  @eng radiators stow; @eng reactor 25                go dark
  ENG ⟫ show thermal      the projection line counts down to critical`

const powerText = `
THE BUS
The reactor makes up to 500 MW of electricity (setting × 500 MW × reactor
integrity). It is shared by five loads, fed in PRIORITY order; a load that
gets less than it asks for works proportionally worse.

TYPICAL DEMAND
  Life support  15 MW + alert readiness (YELLOW +10, RED +25)
  Drive         60 MW × throttle (or 35% while evasive)
  Sensors       10 MW, +50 MW with active radar
  Weapons       60 MW charging, +25 MW point defense, +40 MW FC radar
  EW            80 MW jamming, +30 MW ECCM
Default priority: life support, sensors, weapons, EW, drive.

WHAT A BROWNOUT DOES
  Drive      less thrust          Sensors   shorter detection range
  Weapons    slower charging, FC radar weaker
  EW         weaker jamming       Life      fatigue builds faster

EXAMPLES
  ask eng power-margin        supply vs demand
  @eng priority weapons       guns first, everything else after
  @eng reactor 80             more power... and more heat
  ENG ⟫ show power            every load, its demand and satisfaction`

const motionText = `
EVERY TICK
  1. turn up to 30° toward the ordered heading
  2. burn: Δv = Isp·g0·ln(m0/m1), exact rocket equation over the tick
  3. velocity += thrust Δv + gravity × 10 s
  4. position += velocity × 10 s (the NEW velocity)
The ship weighs 2,000 t dry plus up to 150 t of fuel. Thrust 4 MN,
Isp 3,000 s: about 1.86 m/s² full, 2.0 m/s² nearly empty.

WHAT THAT MEANS
  19 m/s of speed change per tick at full throttle
  1.36 t of fuel per tick at full throttle (110 ticks per tank)
  stopping from 700 m/s takes about 37 ticks and ~130 km (plus ~40 km
  coasting while you flip)
  a 180° turn takes 6 ticks, during which you are not burning

CLOSEST APPROACH (CPA)
Helm projects the contact's track and ours as straight lines and reports
the minimum distance and when it happens. A burn by either ship changes it.

EXAMPLES
  ask helm cpa            when and how close
  ask helm fuel           fuel, Δv, ticks of full burn left
  @helm point away; @helm throttle 50
  @helm throttle 0        coast (the drive is our brightest signature)`

const detectionText = `
SIGNATURES
  Infrared  everything we radiate (ε σ A T⁴), plus the drive plume
            (5 GW at full thrust), plus flares from flushes and decoys
  EM        100 kW baseline; +100 MW radar; +100 MW FC radar;
            +1 GW jamming; EMCON cuts everything to 2 kW

PASSIVE DETECTION
  SNR = (IR × 10⁴ + EM × 5×10⁴) / range²      detection: SNR ≥ ~3
Rough passive detection ranges of a ship like ours:
  cold, radiators stowed, 600 K      ~190 km
  normal, radiators out, 650 K       ~780 km
  radar on                         ~1,500 km
  jamming or full burn             ~4,000 km
Passive fixes are soft: error ≈ range × 0.02 / √SNR (at least 50 m).

ACTIVE RADAR
  SNR = 10²² / range⁴ / (1 + jamming noise)
Reaches about 240 km (FC radar, 4× gain: ~340 km). Error ≈ range × 0.001
/ √SNR (at least 3 m). Each tick, detection succeeds with probability
1 − e^(−SNR/2).

BODIES BLOCK SIGHT
A moon between two ships blocks sensors, radar, jamming and slugs.

EXAMPLES
  ask ew detected-by       EW's estimate of how well they see us
  EW ⟫ show signature      our IR, EM and detectability, and why
  @sens scan               one sharp radar fix; we are loud for a tick
  @ew emcon on             silence (passive sensors still work)`

const tracksText = `
WHAT A TRACK IS
A track is a station's best estimate of a contact: position, velocity and
how uncertain both are (the ±, one standard deviation). It is a Kalman
filter with a constant-velocity model:
  between measurements the estimate coasts and the ± GROWS, faster if the
  target might be accelerating (we assume up to 2 m/s²);
  each measurement pulls the estimate toward it and SHRINKS the ±.

WHO HAS WHICH TRACK
  Sensors   the master track, updated every tick it detects the contact
  Tactical  its own fire-control copy, from a hand-off; it only improves
            with the FC radar locked, otherwise it ages
  Captain   the track in the last Sensors report, coasted to now
crosscheck sens tac  measures how far apart Sensors' and Tactical's
estimates are. A track worse than ±150 km is dropped.

DECOYS AND TRACKS
A decoy competes for measurements: some ticks the enemy measures the
decoy instead of us, dragging its estimate away. Fire-control radar is
range-gated: only decoys within max(3σ, 2 km) of its prediction can fool it.

EXAMPLES
  ask sens track-confidence     error, age, quality of the master track
  crosscheck sens tac           is Tactical's copy stale?
  @sens handoff                 give Tactical a fresh copy
  SENS ⟫ show track             the track and its plot`

const weaponsText = `
HOW A SHOT WORKS
Tactical aims where its FC track says the target will be when the slug
arrives (slugs fly at 8 km/s: 12.5 s to cover 100 km). The slug goes
where the target REALLY is. The miss is the sum of:
  track error (position, and velocity × flight time)
  the target's unknown acceleration × flight time² / 2 (burns, jinks)
  dispersion: 0.2 mrad, i.e. 20 m per 100 km (worse when damaged)
It hits if the miss is smaller than the target's radius: 60 m, or 108 m
with radiators deployed.

SHOOT FROM A STEADY SHIP
Dispersion grows with our own acceleration a when we fire:
  dispersion × (1 + a / 0.5 m/s²)
Full burn (1.9 m/s²): ×4.7. Jinking (~0.5 m/s²): ×2. Coasting: ×1.
Tactical's Pk estimate includes it. Helm piped into an attack job
(sens | tac | helm attack) holds the ship steady for each shot.

ESTIMATED PK
Tactical's Pk is 1 − exp(−R² / 2σ²) with σ² the sum of the variances above
(assuming 0.5 m/s² target acceleration).

WHY RANGE MATTERS: DRIFT DURING FLIGHT
A jinking ship pushes sideways at about 0.65 m/s². In flight time t it
drifts a·t²/2, and nobody can predict which way:
  range    flight time   jink drift   dispersion
   50 km      6.3 s         13 m          10 m
  100 km     12.5 s         51 m          20 m
  150 km     18.8 s        115 m          30 m
  200 km     25.0 s        205 m          40 m
Against a 60 m target, drift beyond ~60 m means most slugs miss. Inside
~100 km jinking stops helping much; beyond ~150 km it is decisive.

COSTS
Each slug takes 0.5 GJ (4 in a full bank; recharging 1.2/tick at 60 MW),
puts 150 MJ into the coolant, and does 12 hull damage plus a chance of
damaging a subsystem. Weapons must be FREE.

EXAMPLES
  ask tac pk                    our chance now
  ask tac pk range=60km         if we closed to 60 km
  @tac lock; x; @tac fire 2     sharpen the solution, then shoot
  @helm evasive on              make THEM miss`

const missilesText = `
MISSILES
6 per mission. A missile leaves at 100 m/s, then boosts at 250 m/s²
toward the target on a copy of the FC track, keeping 40% of its 60 s of
burn for the end game. Inside 40 km its own seeker takes over and homes
on whatever it sees best. It does 30 hull damage. It self-destructs
after 400 s.

POINT DEFENSE
Armed PD engages missiles inside 15 km of the ship:
  P(kill) = 1 − exp(−0.25/s × seconds the missile spends inside 15 km)
scaled by weapons integrity and power. A missile closing at 3 km/s spends
5 s inside: 71%. At 6 km/s: 2.5 s, 46%. Slow missiles die. PD draws 25 MW
and must be armed BEFORE the missile arrives.

DECOYS
4 per mission. A decoy is ejected at 200 m/s and burns bright (3 GW IR,
100 MW EM) for 120 s. It competes with the ship for enemy sensor fixes
and can seduce a missile seeker when it acquires (inside 40 km): the
seeker homes on whichever looks brighter. A seduced missile is not
engaged by point defense, but it is not hitting us either.

EXAMPLES
  @tac launch 2           a salvo of two (FC track needed, weapons free)
  @tac pd on              before the missiles arrive, not after
  @ew decoy               one decoy
  ask tac magazine        charged slugs, missiles left, PD state`

const ewText = `
WHAT EW HEARS
EW listens for enemy emissions (anything loud enough for passive SNR 3):
search radar, jamming, and a fire-control lock on us. Each is called out
in the log when it starts. A lock means slugs are coming.

JAMMING
Our jammer adds noise to enemy radars: noise = 3×10¹¹ / range². Their
radar burns through at about 100 km (160 km if they use ECCM). Jamming
costs 80 MW and makes us visible at thousands of km.

ECCM
Cuts the effect of enemy jamming on our radars to a third. 30 MW.

EMCON
Emissions control: no radar, no FC radar, no jamming, EM down to 2 kW.
Passive sensors still work. Doctrine and orders that emit are refused
while EMCON is on.

SIGNAL ANALYSIS
analyze (2 ticks) estimates how well the contact is tracking us, ±30%,
and whether its FC radar is on us.

EXAMPLES
  @ew emcon on              go quiet
  @ew jam on; @ew eccm on   loud and hard to track
  ask ew detected-by        are they tracking us?
  EW ⟫ show emissions       every emitter we hear`

const damageText = `
HULL AND SUBSYSTEMS
The hull has 100 points. Slugs do 12, missiles 30. At 0 the ship is lost.
Each hit also damages one subsystem, chosen at random (deployed radiators
are twice as likely to be hit). Integrity 0-100% scales what it does:
  Reactor     maximum output          Drive      thrust
  Radiators   heat rejection          Sensors    detection
  Weapons     charging, dispersion    EW         jamming, ECCM, hearing
  Life Support  crew fatigue
Heat above 1,300 K also damages random subsystems each tick.

REPAIR
repair <subsystem> takes 4 ticks (crew time, scaled by alert) and adds
35% integrity. Damage-control posture repairs first.

EXAMPLES
  ENG ⟫ show damage          integrity bars for every subsystem
  ENG ⟫ repair radiators
  posture eng damage-control
  ask eng power-margin       a damaged reactor makes less power`

const orbitsText = `
GRAVITY
Planets and moons are on fixed paths and pull on ships, missiles and
decoys with point-mass gravity every tick: g = GM / r². Kessel (Picket
Duty) has GM 4.9×10¹² m³/s² and a 1,000 km radius; at the beacon's orbit
(2,500 km from its center) gravity is about 0.8 m/s² and orbital speed
about 1.4 km/s.

WHAT YOU NOTICE
Everything near the moon falls around it together, so relative motion
is what matters in a fight. Over tens of ticks gravity bends paths:
a straight-line intercept curves. Coming too close means a collision.

ORBIT REPORTS
Helm reports our orbit around the nearest body: lowest and highest
altitude (periapsis, apoapsis), eccentricity and period, or "escape".
A periapsis below the surface is a collision course.

POINTING ALONG THE ORBIT
  prograde / retrograde     along / against velocity relative to the body
  radial-in / radial-out    toward / away from the body
Burning prograde raises the far side of the orbit; retrograde lowers it.

EXAMPLES
  ask helm periapsis
  @helm point prograde; @helm throttle 20
  HELM ⟫ show orbit`

const consoleText = `
COMMAND LINE
  verb args            reactor 60   heading 090   radiators stow
  a ; b                run several commands in order
  @station command     captain: relay an order       @eng flush
  command ?            preview cost and checks, do nothing
  "quoted words"       group words into one argument
Verbs and values can be abbreviated when unambiguous: "rad dep" means
"radiators deploy". Numbers take units: 60%, 50km, 090deg.

KEYS
  Tab          open the menu of what can come next, with descriptions:
               Tab or Up/Down to move, Enter to pick, Esc to close;
               keep typing to filter it. One match fills in directly.
  Up/Down      command history (when the menu is closed)
  PgUp/PgDn    scroll the log
  Enter        on an empty line: show all streaming text at once
  Ctrl+F       swap the forecast in for the reports (small consoles)
  Ctrl+L       clear the log
  Ctrl+A/E/U   start of line / end of line / clear the line
  Esc          open the menu
  Ctrl+C       quit

USEFUL GLOBALS
  help [station|command]   what you can do
  status / show <panel>    your dashboard / a console panel
  log [station] [--level=warning] [-n N]
  queue, cancel [all], history, brief, clear
  alias name = commands    e.g. alias dark = @eng radiators stow; @ew emcon on
  textspeed slow|normal|fast|instant   how fast new text types out
  chatter on|off           show officers' routine actions in the log
  manual [chapter]         this manual
  menu                     the menu

EXAMPLES
  rad st; x -n 2           stow radiators, run two ticks
  log eng -n 5             Engineering's last five log lines
  alias hot = @eng reactor 90; @tac charge on
  textspeed fast`

const panesText = `
WHAT A PANE IS
A pane pins one view command next to the log. It re-runs every tick, so
it always shows the present. Up to 4 panes. On consoles 120+ columns wide
they stack beside the log; narrower, they sit in a row above it. Lines
that changed since your last command are highlighted.

VIEWS THAT CAN GO IN A PANE
  show <panel>   status   log [...]   queue   doctrine [...]   whoami
  jobs   links   xo   forecast (fc)

PANE HISTORY
Each pane remembers what it showed at every tick (up to 120). Step back
to see how things looked before:
  pane 1 back [N]     N ticks further into the past (default 1)
  pane 1 fwd [N]      toward the present
  pane 1 live         back to the present
  pane 1 prev         swap back to the command it showed before
While a pane shows the past its title says so, e.g. "1 · show map · T+031".

EXAMPLES
  pane 1 show map
  pane 2 log --level=caution
  pane 3 doctrine tac
  pane 1 back 5        the map five ticks ago
  pane 1 live
  pane close all`

const glossary = `
job           an objective in progress, numbered; see  jobs
link          what piped stations do for each other (manual objectives)
objective     find, attack, evade, hide: a goal given to stations
pipeline      stations joined by | with an objective: sens | ew find
alert         ship condition (green/yellow/red): crew speed vs fatigue
analysis      Sensors' identification of a contact
apoapsis      highest point of an orbit
bearing       compass direction to something: 000 north, 090 east
burn-through  range inside which a radar beats the enemy's jamming
cap(acitor)s  energy store for the railgun: 2 GJ, 0.5 GJ per slug
contact       something Sensors tracks; designated C1, C2...
coolant       the loop that carries reactor heat to the radiators
CPA           closest point of approach: how near, and when
crosscheck    compare two stations' beliefs about the same thing
decoy         a bright expendable emitter that drags tracks and seekers
doctrine      what idle officers do on their own (see posture)
Δv            delta-v: how much speed change the remaining fuel buys
ECCM          electronic counter-countermeasures: resist jamming
EMCON         emissions control: no radar, no jamming
EW            electronic warfare
FC            fire control: the railgun's targeting track and radar
flush         emergency coolant dump: −250 K, bright IR flare
held          a setting you ordered directly; doctrine won't touch it
hand-off      Sensors giving Tactical a copy of its track
IR            infrared: heat signature
Isp           specific impulse: fuel efficiency of the drive (3,000 s)
jink          random sideways thrust when evasive
lock          fire-control radar locked on the target
Pk            probability of kill (here: of a hit) per shot
PD            point defense against missiles
periapsis     lowest point of an orbit; below the surface = collision
posture       a station's doctrine: an ordered list of rules
prograde      along our orbital velocity; retrograde is against it
radial        toward (in) or away from (out) the body we orbit
relay         the captain passing an order to a station (1 tick)
ROE           rules of engagement: weapons hold or free
SCRAM         emergency reactor shutdown at 1,450 K
seeker        a missile's own sensor for the last 40 km
σ (sigma), ±  one standard deviation: the uncertainty of an estimate
SNR           signal-to-noise ratio: how clearly a sensor sees
standoff      the range an attacker tries to hold
tick          10 seconds of game time
track         an estimate of a contact's position and velocity, with ±`

const xoText = `
TWO QUESTIONS, ALWAYS ANSWERED
"What will happen if I do nothing?" and "what should I decide now?"

THE FORECAST
Beside (wide consoles) or under (tall consoles) the report board; on
small consoles Ctrl+F swaps it in. Also  forecast  (fc) and  pane 2 fc .
It shows the END OF THE NEXT TICK, built only from what the ship knows:
our orders and officers' plans, Sensors' tracks, what EW hears. It never
knows what the enemy will actually do; it projects its track.
  XO    Running: attack (job 2). Tactical fires at Pk ≥ 40%; ...
  MSL   2 missile(s) inbound, nearest 120 km, impact in ~1 tick (PD armed)
  C1    ~231 km next tick (closing 796 m/s; ±143 m)
  C1    inside 150 km (railgun range) in ~4 ticks
  YOU     TAC  idle; job 2 wants fire 2 → steady platform, Pk ≥ 40%
  JOB 2   HELM will point at: closing to firing range
  AUTO    ENG  will radiators deploy: coolant high
  SHIP  coolant 1041 → 1060 K; heat damage in ~9 ticks
The TAG says who is behind each action:
  YOU     a direct order (yours, or one the captain relayed)
  JOB n   an objective you gave (manual objectives)
  LINK    a standing link's cue (manual links)
  AUTO    an officer reacting on their posture (manual doctrine)
The first line (XO) is the plain answer to "if I do nothing".

PHASES
The XO reads the fight from our sensors:
  SEARCH       no contact held
  CONTACT      a contact, still far off
  CLOSING      inside ~320 km, or about to reach missile range
  ENGAGED      missiles inbound, its fire control on us, or under 150 km
  DAMAGED      hull at half or worse
  WITHDRAWING  it is opening the range after a fight
Moving to a more serious phase is immediate; easing off must hold for
3 ticks.

DECISION POINTS
When the phase changes, execute stops and the XO offers options:
  XO: CLOSING C1 at 318 km, closing 777 m/s; hull 100%. Your call:
    1  Engage    @tac roe free; sens | tac | helm attack
                 → missiles inside 250 km (in ~8 ticks); guns at Pk ≥ 40%
                   inside ~65 km with a lock, steady (in ~25 ticks)
    2  Evade     ew | helm evade
    3  Go dark   eng | ew | helm hide
Type the number to run those commands, or type your own: the options are
ordinary commands, so they teach you the language. Options already in
effect are left out. The expectations come from our own tracks and
estimates and can be wrong.

EXAMPLES
  xo                 the XO's read and options again
  2                  take option 2
  fc                 the full forecast in the log
  pane 2 xo          keep the options in view
  x                  carry on: the XO line says what that means`

const linksText = `
JOBS LINK FOR A WHILE; STANDING LINKS LINK FOR GOOD
A pipeline (sens | tac | helm attack) links its stations only while the
job runs. A standing link lasts until you remove it, job or no job.
  link sens > tac       wire it (1 tick of your time)
  unlink sens > tac     remove it; unlink all removes every link
  links                 what is wired

THE FIVE LINKS
  sens > tac   DATA  fire control gets Sensors' track every tick
  ew > sens    DATA  EW's emitter bearings fused: passive sensitivity ×2
  ew > helm    CUE   Helm jinks when EW warns of a threat, stops when clear
  tac > helm   CUE   Helm holds steady when Tactical is about to fire
  eng > tac    CUE   Engineering puts weapons first, covers their power
A DATA link changes what a station knows. A CUE link gives the officer
a rule that comes ahead of their posture (a job's own rules still win).

ONE IN, ONE OUT
Each station feeds at most one other and listens to at most one. EW
can help Sensors find the enemy OR tell Helm when to dodge; Helm can
dodge for EW OR hold steady for Tactical. Wiring a clashing link
replaces the old one:
  CAPT: Link ew>helm: Helm jinks when EW warns ... Replaces ew>sens.

WHAT YOU SEE
The forecast tags a link's actions LINK, and its XO line lists them:
  XO    No jobs; links ew>helm. Nobody will attack: ...
  LINK  HELM will evasive on: EW warns of a threat
If you man a linked station, the feeding officer tells you:
  EW → you: threat, jink (evasive on).

LINKS SUPPORT; THEY DO NOT ACT
Nobody fires because of a link. Links pay off when someone shoots: an
attack job, your own  @tac fire 2 , or a player at Tactical.

EXAMPLES
  link ew > sens        hear them sooner while you search
  link sens > tac       fire control never stale when you order fire
  link tac > helm       then  @tac fire 2 : Helm steadies first
  link ew > helm        a defensive crew without an evade job
  help link             all links and their rules`
