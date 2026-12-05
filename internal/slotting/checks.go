package slotting

import (
	"fmt"
	"sort"
	"strings"
)

// Finding is one check result, for example "SLT001 WARNING: ...".
type Finding struct {
	Code, Level, Message string
}

func (f Finding) String() string { return f.Code + " " + f.Level + ": " + f.Message }

// CheckResult holds the findings and the valid current slots (item -> location).
type CheckResult struct {
	Findings     []Finding
	Slots        map[string]string
	UnknownLines int
}

// Errors returns the findings with level ERROR.
func (c CheckResult) Errors() []Finding {
	var out []Finding
	for _, f := range c.Findings {
		if f.Level == "ERROR" {
			out = append(out, f)
		}
	}
	return out
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// lockedLocations returns the current locations of locked items.
func lockedLocations(items map[string]Item, slots map[string]string) map[string]bool {
	out := map[string]bool{}
	for id, it := range items {
		if loc, ok := slots[id]; ok && it.Locked {
			out[loc] = true
		}
	}
	return out
}

// RunChecks runs SLT001 to SLT007. Findings are sorted by code; the order inside one code is stable.
func RunChecks(d *Data) CheckResult {
	var fs []Finding
	add := func(code, level, format string, a ...any) {
		fs = append(fs, Finding{code, level, fmt.Sprintf(format, a...)})
	}
	slots := map[string]string{}
	byLoc := map[string][]string{}
	for _, r := range d.SlotRows {
		if _, ok := d.Layout[r.Location]; !ok {
			add("SLT007", "ERROR", "item %s is on location %s, which is not in the layout", r.Item, r.Location)
			continue
		}
		byLoc[r.Location] = append(byLoc[r.Location], r.Item)
		slots[r.Item] = r.Location
	}
	for _, loc := range sortedKeys(byLoc) {
		if held := byLoc[loc]; len(held) > 1 {
			add("SLT002", "ERROR", "location %s holds %d items: %s", loc, len(held), strings.Join(held, ", "))
		}
	}
	for _, id := range sortedKeys(slots) {
		it, loc := d.Items[id], d.Layout[slots[id]]
		if loc.Zone != it.Zone {
			note := " (the optimizer fixes it)"
			if it.Locked {
				note = " (locked, not fixed)"
			}
			add("SLT001", "WARNING", "%s item %s is on %s location %s%s", it.Zone, id, loc.Zone, loc.ID, note)
		}
	}
	unknown := 0
	unknownIDs := map[string]bool{}
	for _, l := range d.OrderLines {
		if _, ok := d.Items[l.Item]; !ok {
			unknown++
			unknownIDs[l.Item] = true
		}
	}
	if unknown > 0 {
		add("SLT003", "WARNING", "%d order line(s) with unknown item skipped: %s",
			unknown, strings.Join(sortedKeys(unknownIDs), ", "))
	}
	locked := lockedLocations(d.Items, slots)
	for _, z := range Zones {
		movable, free := 0, 0
		for _, it := range d.Items {
			if it.Zone == z && !it.Locked {
				movable++
			}
		}
		for _, loc := range d.Layout {
			if loc.Zone == z && !locked[loc.ID] {
				free++
			}
		}
		if movable > free {
			add("SLT004", "ERROR", "zone %s: %d non-locked items but only %d free locations", z, movable, free)
		}
	}
	for _, id := range sortedKeys(d.Items) {
		if _, ok := slots[id]; ok {
			continue
		}
		if d.Items[id].Locked {
			add("SLT005", "ERROR", "locked item %s has no current slot", id)
		} else {
			add("SLT006", "WARNING", "item %s has no current slot (unslotted)", id)
		}
	}
	sort.SliceStable(fs, func(a, b int) bool { return fs[a].Code < fs[b].Code })
	return CheckResult{Findings: fs, Slots: slots, UnknownLines: unknown}
}
