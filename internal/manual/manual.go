// Package manual is the in-game manual: hand-written chapters on how to
// play and how the ship works, plus station reference chapters generated
// from the game's own catalogues so they always match the game.
package manual

import (
	"fmt"
	"strings"

	"github.com/ashahide/star-bridge/internal/game"
)

// Chapter is one manual section.
type Chapter struct {
	Slug  string // short name for `manual <slug>`
	Title string
	Lines func() []string
}

// Chapters returns the manual in reading order.
func Chapters() []Chapter {
	out := []Chapter{
		text("quickstart", "Quick start", quickstart),
		text("time", "Time, ticks and orders", timeText),
		{Slug: "missions", Title: "Missions", Lines: missionsChapter},
		text("captain", "Commanding the ship", captainText),
		{Slug: "doctrine", Title: "Crew doctrine and postures", Lines: doctrineChapter},
	}
	for st := game.Helm; st < game.NumRoles; st++ {
		out = append(out, stationChapter(st))
	}
	out = append(out,
		text("heat", "Heat, power and running dark", heatText),
		text("detection", "Signatures, detection and tracks", detectionText),
		text("weapons", "Weapons and countermeasures", weaponsText),
		text("orbits", "Gravity and orbits", orbitsText),
		text("console", "Using the console", consoleText),
	)
	return out
}

// Find returns the chapter matching slug (or a unique prefix of it).
func Find(slug string) (Chapter, bool) {
	slug = strings.ToLower(slug)
	var match []Chapter
	for _, c := range Chapters() {
		if c.Slug == slug {
			return c, true
		}
		if strings.HasPrefix(c.Slug, slug) {
			match = append(match, c)
		}
	}
	if len(match) == 1 {
		return match[0], true
	}
	return Chapter{}, false
}

// Slugs lists chapter slugs in order.
func Slugs() []string {
	var out []string
	for _, c := range Chapters() {
		out = append(out, c.Slug)
	}
	return out
}

func text(slug, title, body string) Chapter {
	return Chapter{Slug: slug, Title: title, Lines: func() []string {
		return strings.Split(strings.TrimSpace(body), "\n")
	}}
}

var stationIntro = map[game.Role]string{
	game.Helm: `
Helm flies the ship. It thinks in vectors: where we are going, how fast,
and how much delta-v (Δv) we have left to change that.

Turns are physical: the ship rotates at about 3° per second, so a 180°
flip takes about 6 ticks and Helm is busy the whole time. Burns are bright
in infrared and they cost fuel you cannot get back. Evasive jinks make us
much harder to hit at long range but they burn fuel and add heat.

Helm aims "at" or "away" from the contact using Sensors' track. A bad
track gives a bad course.`,
	game.Tactical: `
Tactical turns a track into a firing solution. It works from its OWN
fire-control track, which it only gets when Sensors hands one off (or when
it locks the fire-control radar, which needs a cue and lights us up).

The estimated Pk (chance to hit per slug) is Tactical's belief, computed
from its track's uncertainty. A stale or seduced track makes it wrong.
Railguns need charged capacitors (power) and weapons FREE from the captain.
Missiles fly midcourse on a copy of the track, then home with their own
seeker; point defense and decoys can stop them.`,
	game.Engineering: `
Engineering keeps the ship alive: reactor output, the coolant loop, the
power bus and damage control.

Everything the reactor makes ends up as heat, and the only way to get rid
of heat in space is to radiate it. Deployed radiators shed about 13× more
heat but make us bright in infrared and a bigger target. Stowed, the ship
heats up: at 40% reactor you have roughly 34 ticks before components start
to cook and ~47 before the reactor SCRAMs itself.

When demand exceeds supply, loads are fed in priority order; whatever is
at the bottom browns out.`,
	game.Sensors: `
Sensors builds and keeps the picture. Passive sensors listen for heat and
radio emissions and give soft, noisy fixes. Active radar gives sharp
fixes but tells everyone where we are.

Each contact is a Kalman-filtered track with an uncertainty (±). Without
fresh measurements the uncertainty grows; past ~150 km the track is lost.
Sensors' deep analysis classifies a contact and reads its heat and damage.`,
	game.EW: `
Electronic Warfare manages who sees whom. It knows our own signatures and
listens for the enemy's emissions: search radar, jamming, and the
fire-control lock that means we are about to be shot at.

Jamming degrades enemy radar but makes us loud. EMCON silences all our
emitters. Decoys pull enemy tracks and missile seekers away from the ship.
Signal analysis estimates how well the enemy is tracking us.`,
}

func missionsChapter() []string {
	out := []string{
		"Pick a mission from the New Game screen, or start one directly:",
		"  starbridge --scenario picket --role captain --seed 4417",
		"The same seed always gives the same encounter.",
	}
	for _, sc := range game.Scenarios() {
		out = append(out, "", fmt.Sprintf("%s  (--scenario %s, %d ticks)", sc.Title, sc.Slug, sc.TickLimit), sc.Summary, "")
		out = append(out, sc.Briefing...)
	}
	out = append(out, "")
	return append(out, strings.Split(strings.TrimSpace(enemyText), "\n")...)
}

const enemyText = `
THE ENEMY
The raider is a frigate like ours, running the same physics with its own
sensors. It cannot see what we do not emit: our heat, our drive plume and
our radar are what give us away. It searches dark, engages once it has a
good track (launching missiles in pairs, locking fire-control radar,
jamming when it hears our radar) and breaks off when badly damaged.
EW hears its radar, jammer and fire-control lock. A lock on us means
slugs are coming.`

func doctrineChapter() []string {
	out := strings.Split(strings.TrimSpace(doctrineText), "\n")
	for st := game.Helm; st < game.NumRoles; st++ {
		out = append(out, "", strings.ToUpper(st.String()))
		for i, p := range game.PosturesFor(st) {
			lines := game.PostureLines(st, p)
			if i == 0 {
				lines[0] += " (default)"
			}
			out = append(out, lines...)
		}
	}
	out = append(out, "", "SHIP-WIDE POSTURES (posture ship <name>, 2 ticks)")
	for _, p := range game.ShipPostures() {
		var set []string
		for r := game.Helm; r < game.NumRoles; r++ {
			set = append(set, strings.ToLower(r.Short())+" "+p.Set[r])
		}
		out = append(out, fmt.Sprintf("  %-11s %s", p.Name, p.Summary), "              "+strings.Join(set, ", "))
	}
	return out
}

const doctrineText = `
Every station you are not manning has an officer. When they are idle they
follow their POSTURE: an ordered list of rules. The first rule whose
conditions hold, and whose order is allowed, is carried out, with the same
time cost as if you had ordered it. The log shows each one:
  ENG (balanced): radiators deploy: coolant high.

AUTHORITY
Doctrine never exceeds your authorizations: no firing under weapons HOLD,
no reactor over 100% without override, no emissions under EMCON. When an
officer wants to and can't, they say so once and put it in their report.

YOUR ORDERS COME FIRST
A direct order sets aside whatever the officer was doing. Settings you
order directly (reactor, radiators, throttle, radar, jamming...) are HELD:
doctrine leaves them alone until you set that station's posture again.

POSTURES ARE BLIND
Each posture optimizes one thing and ignores the rest. Cold-running
Engineering starves an aggressive Tactical; full-picture Sensors fights
stealthy EW. Reports flag these conflicts. Weighing them is your job.

  doctrine                  who is on which posture
  doctrine eng              Engineering's current rules
  posture eng cold-running  change it (captain, 1 tick)
  posture ship defense      change everyone (captain, 2 ticks)`

func stationChapter(st game.Role) Chapter {
	return Chapter{
		Slug:  strings.ToLower(st.Short()),
		Title: "Station: " + st.String(),
		Lines: func() []string {
			out := strings.Split(strings.TrimSpace(stationIntro[st]), "\n")
			out = append(out, "")
			return append(out, game.StationSheet(st, game.Neutral)...)
		},
	}
}

const quickstart = `
You are on the bridge of a frigate. Time stands still until you move it.

1. Type  help  to see what your role can do.
   Type  help eng  (or helm, tac, sens, ew) for everything one station can do.
2. Type  execute  (or just  x ) to run time until something happens,
   or  execute -n 5  to run exactly 5 ticks.
3. As captain, give orders through your officers:
     @sens active on        turn on active radar
     @sens handoff          give Tactical the contact's track
     roe free               allow weapons fire
     @tac fire 2            fire two railgun slugs
4. Ask questions when you need detail:
     ask eng ticks-to-critical
     ask tac pk range=50km
5. Append ? to any command to see what it would cost without doing it:
     @tac fire 2 ?

6. Pin views that update every tick:  pane 1 show map ,  pane 2 show crew .

Press Esc (or type  menu ) for the menu, and  manual <chapter>  to jump here.
Every order costs ticks. The whole game is about spending them well.`

const timeText = `
TICKS
Time moves in ticks of 10 seconds. Nothing happens until you type
execute  (alias  x ): it runs until a station becomes free, a warning is
raised, or 10 ticks pass.  execute -n N  runs exactly N ticks (max 30).
Typing, reading and previewing are always free.

ORDERS TAKE TIME
Every order has a duration. Crew work (a repair, a scan, an analysis) is
scaled by the alert condition: RED makes the crew faster, GREEN slower.
Physical work (a turn) takes as long as physics says.

ONE THING AT A TIME
Each station, and the captain, works on one order at a time. Further
orders queue (up to 3). Five stations can work in parallel: a good
captain keeps everyone productively busy.

WHEN ORDERS TAKE EFFECT
Settings and switches (throttle, reactor, jamming, firing) take effect as
the order starts; the station stays busy for its duration. Physical work
(radiators, repairs, radar lock, hand-off, analysis) takes effect when it
completes.

CANCELLING
cancel  stops your current order;  cancel all  also clears the queue.`

const captainText = `
THE CAPTAIN NEVER SEES A CONSOLE
Officers see far more of their own domain than you do. You get their
REPORTS: a status, a headline, a few figures and a recommendation. Each
report is a snapshot stamped with the tick it was made. Stations report
every 3 ticks on their own.

RECOMMENDATIONS CONFLICT
Each officer optimizes their own domain. Engineering wants radiators out;
EW wants them stowed so we stay dark; Tactical wants power for the guns.
Weighing those is your job.

EVERYTHING COSTS YOUR TIME
  @station order    relay an order: 1 tick of yours, then the station's time
  posture st name   change an officer's doctrine (1 tick; ship: 2 ticks)
  report            fresh reports from everyone (1 tick)
  ask st topic      a specific answer (1 tick)      e.g. ask helm cpa
  briefing st       a station's full detail and advice (2 ticks)
  crosscheck a b    do two stations agree? (2 ticks) e.g. crosscheck sens tac
  alert, roe, authorize   ship-wide decisions (1 tick each)

You have a queue too: "@sens active on; @sens handoff" relays both, one
tick apiece. Use  status  for the board,  show map  for the plot built
from the last Sensors report, and  show crew  to see who is busy.

ALERT CONDITION
GREEN: slow crew, recovering fatigue. YELLOW: normal. RED: crew orders
take 25% less time, systems draw extra power, and fatigue builds. Tired
crews fumble orders.`

const heatText = `
THE COOLANT LOOP
Each tick: temperature changes by (heat in − heat out) × 10 s / heat
capacity. Heat in is the reactor's full thermal output plus drive waste.
Heat out is radiated: ε·σ·A·T⁴, so it rises steeply with temperature and
with radiator area A.

THRESHOLDS
  1,100 K  warning
  1,300 K  components start taking random heat damage
  1,450 K  reactor SCRAM: output falls to zero (unless overridden)
  1,700 K  containment failure: the ship is lost

TOOLS
  reactor N         less power, less heat (the reactor lags: ~39% per tick)
  radiators deploy  ~13× more cooling, ~13× brighter in IR, bigger target
  flush             −250 K instantly, but a bright IR flare (3 uses)
  restart           after a SCRAM, once below 1,100 K (comes back at 20%)

POWER
The reactor's electric output feeds loads in priority order. Change the
order with  priority <load> . Starved loads perform worse: a starved
weapons bus charges slowly, starved sensors see less.

RUNNING DARK
Stowed radiators and a cold drive make us very hard to see, but the heat
has nowhere to go. Running dark is always on a clock.`

const detectionText = `
SIGNATURES
Infrared: everything we radiate, plus the drive plume (enormous), plus
flares from coolant flushes. Electromagnetic: radar, fire-control radar,
jamming. EMCON cuts EM to almost nothing.

PASSIVE DETECTION
Signal falls off with range squared. A cold, coasting ship is seen at
roughly 150–200 km; a burning drive from thousands of km. Passive fixes
are soft: errors of hundreds of meters to kilometers.

ACTIVE RADAR
Falls off with range to the fourth power, so it reaches ~300 km, but its
fixes are sharp. Jamming raises the noise at the enemy's receiver; up close
the radar burns through it.

TRACKS
Each station's belief about a contact is a track: a position, a velocity
and an uncertainty (±). Measurements shrink the ±; time without them grows
it. Sensors keeps the master track. Tactical works from its own copy,
handed off at a moment in time, so it ages. crosscheck sens tac shows
whether the two still agree.

BODIES BLOCK SIGHT
A moon between two ships blocks sensors, radar and jamming entirely.`

const weaponsText = `
RAILGUN
Slugs fly at 8 km/s. Tactical aims where its track says the target will
be; the slug goes where the target really is. The miss comes from track
error, unknown target acceleration (burns and evasive jinks) and
dispersion. Inside ~100 km a good lock hits almost every time; at 200 km
an evasive target is very hard to hit. Each slug needs 0.5 GJ of
capacitor charge and adds heat.

MISSILES
Missiles boost toward the target on a copy of the fire-control track,
keeping 40% of their burn for the end game. Inside ~40 km their seeker
takes over and homes on whatever it sees. Undefended targets are nearly
always hit.

POINT DEFENSE
Armed point defense engages missiles inside 15 km; kill chance grows with
the time a missile spends inside that range (about 40% per missile).

DECOYS
A decoy is a bright emitter. It competes for enemy sensor measurements
(dragging their track off us) and can seduce missile seekers when they
acquire. Two decoys cut missile hits to roughly a third.

RULES OF ENGAGEMENT
Tactical cannot fire or launch while the captain holds weapons. roe free
releases them.`

const orbitsText = `
The simulation is 2D. Planets and moons are on fixed paths and pull on
ships, missiles and decoys with point-mass gravity, applied every tick.

Helm can report our orbit around the nearest body: lowest and highest
point (periapsis and apoapsis), period, or that we are escaping. A
periapsis below the surface means a collision course.

Point orders follow the orbit:
  prograde / retrograde     along / against our velocity relative to the body
  radial-in / radial-out    toward / away from the body

Gravity here is gentle compared to the drive: it bends paths over many
ticks rather than dominating them.`

const consoleText = `
COMMAND LINE
  verb args            e.g.  reactor 60   heading 090   radiators stow
  a ; b                run several commands in order
  @station command     captain: relay an order       @eng flush
  command ?            preview cost and checks, do nothing
  "quoted words"       group words into one argument

Verbs and values can be abbreviated when unambiguous: "rad dep" means
"radiators deploy". Numbers take units: 60%, 50km, 090deg.

KEYS
  Tab          complete commands, values, stations, panels and topics
  Up/Down      command history
  PgUp/PgDn    scroll the output
  Esc          open the menu
  Ctrl+C       quit

USEFUL GLOBALS
  help [station|command]   what you can do
  status / show <panel>    your dashboard / a console panel
  log [station] [--level=warning] [-n N]
  execute [-n N]           run the clock (x for short)
  queue, cancel [all], history, brief, clear
  alias name = commands    e.g. alias dark = @eng radiators stow; @ew emcon on
  pane N command           pin a view to pane N (1-4); it updates every tick
                           pane 1 show map   pane 2 show crew   pane 3 log --level=caution
  pane N close / pane close all
  manual [chapter]         this manual
  menu                     the menu`
