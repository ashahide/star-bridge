package game

import "fmt"

// Fleets: who flies what, and what the ships are called. Every ship in the
// game today is a frigate on the same spec (sim.DefaultSpec); the other
// classes are the catalog future scenarios draw on.
//
// Naming schema:
//
//	player   <prefix> <name>        UEN Gallant, a Justiciar-class frigate
//	         class names are Latin words; ship names are formal virtues
//	         and the vocabulary of exploration
//	enemy    <class> <hull number>  Hornet 07, a Hornet-class frigate
//	         class names are the UEN's reporting names: insects. The enemy's
//	         own names for its ships are unknown.

// Faction is a navy and how its ships are named.
type Faction struct {
	Prefix  string // hull prefix before a ship's name: "UEN"
	Name    string
	About   string
	Classes []ShipClass
	// Names are individual ship names. A faction without them is known by
	// class and hull number.
	Names []string
}

// ShipClass is a design of ship.
type ShipClass struct {
	Name    string // "Justiciar"
	Type    string // "frigate"
	Meaning string // what the name means
	Role    string
	// InService marks the classes flown in the game today.
	InService bool
}

// Designation is the class in full: "Justiciar-class frigate".
func (c ShipClass) Designation() string { return c.Name + "-class " + c.Type }

// UEN is the player's navy.
var UEN = Faction{
	Prefix: "UEN",
	Name:   "United Earth Navy",
	About:  "Earth's navy: patrols, escort and survey out to the edge of settled space.",
	Classes: []ShipClass{
		{Name: "Vigil", Type: "picket", Meaning: "Latin: a watch, a watchman", Role: "early warning on the edge of a patrol zone"},
		{Name: "Custos", Type: "corvette", Meaning: "Latin: guardian", Role: "escort and inshore patrol"},
		{Name: "Justiciar", Type: "frigate", Meaning: "Latin justiciarius: an officer of justice", Role: "the line's workhorse: patrol, picket, interdiction", InService: true},
		{Name: "Explorator", Type: "survey ship", Meaning: "Latin: scout, explorer", Role: "long-range survey, lightly armed"},
		{Name: "Praetor", Type: "destroyer", Meaning: "Latin: leader, magistrate", Role: "squadron leader, heavier guns and missiles"},
		{Name: "Legatus", Type: "cruiser", Meaning: "Latin: envoy; a legion's commander", Role: "flagship of a task group"},
	},
	Names: []string{
		"Gallant", "Fortitude", "Expedition", "Resolute", "Steadfast", "Valiant",
		"Vigilance", "Tenacity", "Perseverance", "Audacity", "Constancy", "Providence",
		"Venture", "Pathfinder", "Wayfarer", "Undaunted", "Indomitable", "Diligence",
		"Forbearance", "Assurance", "Prospect", "Frontier", "Zenith", "Candor",
	},
}

// Hive is the enemy: an insect-like species. Its classes carry the UEN's
// insect reporting names, and its ships are known by hull number.
var Hive = Faction{
	Name:  "Hive",
	About: "An insect-like species from beyond the settled systems. Its warships raid UEN pickets.",
	Classes: []ShipClass{
		{Name: "Mite", Type: "scout", Meaning: "a tiny arachnid", Role: "fast, unarmed reconnaissance"},
		{Name: "Locust", Type: "corvette", Meaning: "a swarming grasshopper", Role: "raids in numbers"},
		{Name: "Wasp", Type: "missile boat", Meaning: "a stinging insect", Role: "missile strikes from standoff"},
		{Name: "Hornet", Type: "frigate", Meaning: "the largest wasp", Role: "the raider seen most often: a match for a Justiciar", InService: true},
		{Name: "Cicada", Type: "EW ship", Meaning: "the loudest insect", Role: "jamming and decoys for a raiding group"},
		{Name: "Mantis", Type: "destroyer", Meaning: "an ambush predator", Role: "ambush from cold, close-range guns"},
		{Name: "Scarab", Type: "cruiser", Meaning: "an armored beetle", Role: "heavily armored raid leader"},
	},
}

// Frigate is the class of a faction flown in the game today.
func (f Faction) Frigate() ShipClass {
	for _, c := range f.Classes {
		if c.InService {
			return c
		}
	}
	panic("fleets: no class in service for " + f.Name)
}

// mix spreads a seed's bits so nearby seeds pick unrelated names.
func mix(seed uint64, salt uint64) uint64 {
	z := seed + salt*0x9e3779b97f4a7c15
	z = (z ^ z>>30) * 0xbf58476d1ce4e5b9
	z = (z ^ z>>27) * 0x94d049bb133111eb
	return z ^ z>>31
}

// PlayerShipName names the player's ship for a seed: "UEN Gallant". It is
// derived from the seed alone, so it does not disturb the simulation's
// random numbers.
func PlayerShipName(seed uint64) string {
	return UEN.Prefix + " " + UEN.Names[mix(seed, 1)%uint64(len(UEN.Names))]
}

// EnemyShipName names an enemy hull for a seed: "Hornet 07".
func EnemyShipName(seed uint64) string {
	return fmt.Sprintf("%s %02d", Hive.Frigate().Name, 1+mix(seed, 2)%40)
}
