package game

import "github.com/ashahide/star-bridge/internal/sim"

// translateEvents turns neutral sim events into what our crew would report,
// from our ship's point of view. Events we could not observe are dropped.
func (g *Game) translateEvents(evs []sim.Event) {
	me := g.Ship.ID
	for _, e := range evs {
		mine, atUs := e.Ship == me, e.Other == me
		c := Designation(e.Other)
		switch e.Kind {
		case sim.EvRailHit:
			if mine {
				g.stats.SlugsFired++
				g.stats.SlugHits++
				g.logf(Tactical, Info, "TAC: slug impact on %s! (miss distance %.0f m)", c, e.Value)
			} else if atUs {
				g.stats.HitsTaken++
				g.logf(Captain, Warning, "Railgun hit on our hull! Hull %.0f%%.", g.Ship.Hull)
			}
		case sim.EvRailMiss:
			if mine {
				g.stats.SlugsFired++
				g.logf(Tactical, Info, "TAC: slug missed %s by %.0f m.", c, e.Value)
			} else if atUs {
				g.logf(Sensors, Caution, "SENS: incoming slug, near miss.")
			}
		case sim.EvMissileLaunch:
			if mine {
				g.stats.MissilesFired++
				g.logf(Tactical, Info, "TAC: missile away, target %s.", c)
			} else if atUs {
				g.logf(Sensors, Warning, "SENS: missile launch detected from %s, inbound!", Designation(e.Ship))
			}
		case sim.EvMissileHit:
			if mine {
				g.stats.MissileHits++
				g.logf(Tactical, Info, "TAC: missile hit on %s!", c)
			} else if atUs {
				g.stats.HitsTaken++
				g.logf(Captain, Critical, "Missile impact! Damage control to stations.")
			}
		case sim.EvMissileKilled:
			if mine {
				g.stats.MissilesStopped++
				g.logf(Tactical, Info, "TAC: point defense splashed an inbound missile.")
			} else if atUs {
				g.logf(Tactical, Caution, "TAC: our missile was shot down.")
			}
		case sim.EvMissileSeduced:
			if atUs {
				g.stats.MissilesStopped++
				g.logf(EW, Info, "EW: inbound missile chasing a decoy.")
			} else if mine {
				g.logf(Tactical, Caution, "TAC: our missile was decoyed.")
			}
		case sim.EvMissileExpired:
			if mine {
				g.logf(Tactical, Caution, "TAC: missile lost, self-destructed.")
			}
		case sim.EvDecoyLaunch:
			if mine {
				g.logf(EW, Info, "EW: decoy deployed.")
			}
		case sim.EvDecoyExpired:
			if mine {
				g.logf(EW, Info, "EW: a decoy has burned out.")
			}
		case sim.EvSubsystemDamage:
			if mine {
				g.logf(Engineering, Warning, "ENG: %s damaged, integrity %.0f%%.", e.Sub, g.Ship.Integrity[e.Sub]*100)
			}
		case sim.EvScram:
			if mine {
				g.logf(Engineering, Critical, "ENG: REACTOR SCRAM! Safety interlock at %.0f K. Running on residual power.", g.Ship.CoolantT)
			}
		case sim.EvNewTrack:
			if mine {
				tr := g.Ship.Tracks[e.Other]
				g.logf(Sensors, Warning, "SENS: new contact %s, bearing %s, %s (±%s).", c,
					fmtBearing(tr.Pos.Sub(g.Ship.Pos).Angle()), fmtDist(tr.Pos.Dist(g.Ship.Pos)), fmtDist(tr.PosSigma()))
			}
		case sim.EvTrackLost:
			if mine {
				g.logf(Sensors, Caution, "SENS: lost track on %s.", c)
			}
		case sim.EvFCTrackLost:
			if mine {
				g.logf(Tactical, Caution, "TAC: fire-control track on %s has decayed; dropped.", c)
			}
		case sim.EvShipDestroyed:
			if e.Ship != me && g.Ship.Tracks[e.Ship] != nil {
				g.logf(Sensors, Warning, "SENS: contact %s has broken up!", Designation(e.Ship))
				// A wreck is no longer a contact: drop it everywhere.
				delete(g.Ship.Tracks, e.Ship)
				g.lastContact = -1000
			}
			if e.Ship != me && g.Ship.FCTarget == e.Ship && g.Ship.FCTrack != nil {
				g.Ship.FCTrack, g.Ship.FCLock = nil, false
				g.logf(Tactical, Info, "TAC: target destroyed. Fire control clear.")
			}
		}
	}
}
