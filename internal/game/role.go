// Package game is the decision layer: roles and stations, orders and their
// durations, the mission clock, reports, and (later) crew doctrine and
// scenarios. It owns "who knows what" and never exposes simulation truth to
// the UI.
package game

import (
	"fmt"
	"strings"
)

// Role is a position on the bridge. The player plays exactly one role; the
// role decides which shell commands are available.
type Role int

const (
	Captain Role = iota
	Helm
	Tactical
	Engineering
	Sensors
	EW
	NumRoles
)

var roleInfo = [NumRoles]struct{ short, name string }{
	{"CAPT", "Captain"},
	{"HELM", "Helm"},
	{"TAC", "Tactical"},
	{"ENG", "Engineering"},
	{"SENS", "Sensors"},
	{"EW", "Electronic Warfare"},
}

// Short is the prompt/log abbreviation, e.g. "ENG".
func (r Role) Short() string {
	if r < 0 || r >= NumRoles {
		return "?"
	}
	return roleInfo[r].short
}

// String is the full role name, e.g. "Engineering".
func (r Role) String() string {
	if r < 0 || r >= NumRoles {
		return fmt.Sprintf("Role(%d)", int(r))
	}
	return roleInfo[r].name
}

// ParseRole accepts a full name, a short name or an unambiguous prefix of
// either, case-insensitively ("eng", "engineering", "capt", "c").
func ParseRole(s string) (Role, error) {
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return 0, fmt.Errorf("empty role")
	}
	match := Role(-1)
	for r := Role(0); r < NumRoles; r++ {
		short, name := strings.ToLower(roleInfo[r].short), strings.ToLower(roleInfo[r].name)
		if s == short || s == name {
			return r, nil
		}
		if strings.HasPrefix(short, s) || strings.HasPrefix(name, s) {
			if match >= 0 && match != r {
				return 0, fmt.Errorf("role %q is ambiguous", s)
			}
			match = r
		}
	}
	if match < 0 {
		return 0, fmt.Errorf("unknown role %q (try: %s)", s, strings.Join(RoleNames(), ", "))
	}
	return match, nil
}

// RoleNames lists the lowercase short names of all roles.
func RoleNames() []string {
	out := make([]string, 0, NumRoles)
	for r := Role(0); r < NumRoles; r++ {
		out = append(out, strings.ToLower(roleInfo[r].short))
	}
	return out
}
