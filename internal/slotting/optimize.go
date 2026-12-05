package slotting

import "sort"

// Move is one row of moves.csv.
type Move struct {
	Item, From, To string
	TrainLines     int
	Reason         string
}

// Plan is the result of a full or a budget plan.
type Plan struct {
	Slots   map[string]string // item -> location
	Moves   []Move
	Passes  int      // SLT011 passes run
	Skipped []string // budget mode: fixes not done
}

// Engine holds one assignment and scores a move or a swap by its train distance gain.
type Engine struct {
	layout map[string]Location
	pitch  int
	orders [][]string       // unique items per train order
	byItem map[string][]int // ascending order indices per item
	xy     map[string]Point
	Slot   map[string]string // item -> location
	occ    map[string]string // location -> item
	pos    map[string]Point
	dist   []int
}

// NewEngine builds an engine for the train orders and a start assignment.
func NewEngine(d *Data, p Params, orders [][]string, slots map[string]string) *Engine {
	e := &Engine{
		layout: d.Layout, pitch: p.Pitch, byItem: map[string][]int{},
		xy: map[string]Point{}, Slot: map[string]string{}, occ: map[string]string{}, pos: map[string]Point{},
	}
	for k, o := range orders {
		uniq := uniqueSorted(o)
		e.orders = append(e.orders, uniq)
		for _, id := range uniq {
			e.byItem[id] = append(e.byItem[id], k)
		}
	}
	for id, loc := range d.Layout {
		e.xy[id] = pointOf(loc, p)
	}
	for id, lid := range slots {
		e.Slot[id], e.occ[lid], e.pos[id] = lid, id, e.xy[lid]
	}
	e.dist = make([]int, len(e.orders))
	for k, o := range e.orders {
		e.dist[k] = e.orderDist(o)
	}
	return e
}

func uniqueSorted(items []string) []string {
	out := append([]string(nil), items...)
	sort.Strings(out)
	n := 0
	for k, s := range out {
		if k == 0 || s != out[n-1] {
			out[n] = s
			n++
		}
	}
	return out[:n]
}

func (e *Engine) orderDist(order []string) int {
	pts := make([]Point, 0, len(order))
	for _, id := range order {
		if pt, ok := e.pos[id]; ok {
			pts = append(pts, pt)
		}
	}
	return RouteDistance(pts, e.pitch)
}

// affected merges the order indices of item i and, when hasJ, item j.
func (e *Engine) affected(i, j string, hasJ bool) []int {
	a := e.byItem[i]
	if !hasJ {
		return a
	}
	b := e.byItem[j]
	out := make([]int, 0, len(a)+len(b))
	x, y := 0, 0
	for x < len(a) || y < len(b) {
		switch {
		case y == len(b) || (x < len(a) && a[x] < b[y]):
			out = append(out, a[x])
			x++
		case x == len(a) || b[y] < a[x]:
			out = append(out, b[y])
			y++
		default:
			out = append(out, a[x])
			x++
			y++
		}
	}
	return out
}

// Total returns the train distance of the current assignment in cm.
func (e *Engine) Total() int {
	t := 0
	for _, d := range e.dist {
		t += d
	}
	return t
}

// Allowed reports whether moving i to loc is a legal move or swap (same zone, no locked occupant).
func (e *Engine) Allowed(items map[string]Item, i, loc string) bool {
	cur, hasCur := e.Slot[i]
	if hasCur && loc == cur {
		return false
	}
	j, hasJ := e.occ[loc]
	if !hasJ {
		return true
	}
	if items[j].Locked || !hasCur {
		return false
	}
	return e.layout[cur].Zone == items[j].Zone
}

// Gain returns the distance before minus after over train orders that contain i or the occupant of loc.
func (e *Engine) Gain(i, loc string) int {
	j, hasJ := e.occ[loc]
	ks := e.affected(i, j, hasJ)
	if len(ks) == 0 {
		return 0
	}
	before := 0
	for _, k := range ks {
		before += e.dist[k]
	}
	oldI, hadI := e.pos[i]
	e.pos[i] = e.xy[loc]
	var oldJ Point
	if hasJ {
		oldJ = e.pos[j]
		e.pos[j] = oldI
	}
	after := 0
	for _, k := range ks {
		after += e.orderDist(e.orders[k])
	}
	if hadI {
		e.pos[i] = oldI
	} else {
		delete(e.pos, i)
	}
	if hasJ {
		e.pos[j] = oldJ
	}
	return before - after
}

// Apply moves i to loc and swaps with the occupant if there is one. It returns the occupant.
func (e *Engine) Apply(i, loc string) (string, bool) {
	j, hasJ := e.occ[loc]
	old, hadOld := e.Slot[i]
	if hadOld {
		delete(e.occ, old)
	}
	e.Slot[i], e.occ[loc], e.pos[i] = loc, i, e.xy[loc]
	if hasJ {
		e.Slot[j], e.occ[old], e.pos[j] = old, j, e.xy[old]
	}
	for _, k := range e.affected(i, j, hasJ) {
		e.dist[k] = e.orderDist(e.orders[k])
	}
	return j, hasJ
}

// TrainLines counts the train lines per item (f_i).
func TrainLines(orders [][]string) map[string]int {
	f := map[string]int{}
	for _, o := range orders {
		for _, id := range o {
			f[id]++
		}
	}
	return f
}

// byTurnover sorts items by (lines descending, item ID).
func byTurnover(ids []string, f map[string]int) []string {
	out := append([]string(nil), ids...)
	sort.Slice(out, func(a, b int) bool {
		if f[out[a]] != f[out[b]] {
			return f[out[a]] > f[out[b]]
		}
		return out[a] < out[b]
	})
	return out
}

func selectItems(items map[string]Item, keep func(id string, it Item) bool) []string {
	var out []string
	for id, it := range items {
		if keep(id, it) {
			out = append(out, id)
		}
	}
	return out
}

func firstN(s []string, n int) []string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Turnover is SLT010: per zone, the n-th item by turnover takes the n-th nearest free location.
// Items with no train lines take the farthest locations. Locked items stay.
func Turnover(d *Data, slots map[string]string, f map[string]int, p Params) (map[string]string, error) {
	blocked := lockedLocations(d.Items, slots)
	out := map[string]string{}
	for id, it := range d.Items {
		if loc, ok := slots[id]; ok && it.Locked {
			out[id] = loc
		}
	}
	for _, z := range Zones {
		locs := zoneLocations(d, z, blocked, p)
		group := byTurnover(selectItems(d.Items, func(_ string, it Item) bool { return it.Zone == z && !it.Locked }), f)
		if len(group) > len(locs) {
			return nil, inputErr("SLT004: zone %s has %d items for %d locations", z, len(group), len(locs))
		}
		var active, dead []string
		for _, id := range group {
			if f[id] > 0 {
				active = append(active, id)
			} else {
				dead = append(dead, id)
			}
		}
		for k, id := range active {
			out[id] = locs[k]
		}
		for k, id := range dead {
			out[id] = locs[len(locs)-len(dead)+k]
		}
	}
	return out, nil
}

func nearLocations(d *Data, e *Engine, p Params, n int) map[string][]string {
	blocked := lockedLocations(d.Items, e.Slot)
	near := map[string][]string{}
	for _, z := range Zones {
		near[z] = firstN(zoneLocations(d, z, blocked, p), n)
	}
	return near
}

// Refine is SLT011. Each pass applies the best move or swap for each of the top 30 items
// among the 60 locations nearest the dock. It stops after a pass with no change, or after
// 5 passes. It returns the number of passes run.
func Refine(e *Engine, d *Data, f map[string]int, p Params) int {
	const maxPasses, nCand, nNear = 5, 30, 60
	near := nearLocations(d, e, p, nNear)
	cands := firstN(byTurnover(selectItems(d.Items, func(id string, it Item) bool {
		_, slotted := e.Slot[id]
		return !it.Locked && slotted
	}), f), nCand)
	passes := 0
	for passes < maxPasses {
		passes++
		applied := 0
		for _, i := range cands {
			found, bestG, bestLoc := false, 0, ""
			for _, loc := range near[d.Items[i].Zone] {
				if !e.Allowed(d.Items, i, loc) {
					continue
				}
				// Largest gain wins; ties go to the lowest location ID.
				if g := e.Gain(i, loc); g >= 1 && (!found || g > bestG || (g == bestG && loc < bestLoc)) {
					found, bestG, bestLoc = true, g, loc
				}
			}
			if found {
				e.Apply(i, bestLoc)
				applied++
			}
		}
		if applied == 0 {
			break
		}
	}
	return passes
}

// Budget is SLT012: steepest moves and swaps from the current layout, with at most
// maxMoves items away from their current location. Unslotted items and zone mismatches
// go first and count against the budget. It returns the items it could not place.
func Budget(e *Engine, d *Data, f map[string]int, p Params, maxMoves int) ([]string, error) {
	const nCand, nNear = 20, 60
	if maxMoves < 0 {
		return nil, inputErr("--max-moves must be 0 or more")
	}
	orig := map[string]string{}
	for k, v := range e.Slot {
		orig[k] = v
	}
	moved := map[string]bool{}
	differs := func(item, loc string) bool {
		o, ok := orig[item]
		return !ok || o != loc
	}
	countAfter := func(i, loc string) int {
		n := len(moved)
		change := func(item, to string) {
			if differs(item, to) {
				n++
			}
			if moved[item] {
				n--
			}
		}
		change(i, loc)
		if j, hasJ := e.occ[loc]; hasJ {
			change(j, e.Slot[i])
		}
		return n
	}
	do := func(i, loc string) {
		j, hasJ := e.Apply(i, loc)
		changed := []string{i}
		if hasJ {
			changed = append(changed, j)
		}
		for _, item := range changed {
			if differs(item, e.Slot[item]) {
				moved[item] = true
			} else {
				delete(moved, item)
			}
		}
	}

	var skipped []string
	fixes := selectItems(d.Items, func(id string, it Item) bool {
		loc, ok := e.Slot[id]
		return !it.Locked && (!ok || d.Layout[loc].Zone != it.Zone)
	})
	allLocs := map[string][]string{}
	for _, z := range Zones {
		allLocs[z] = zoneLocations(d, z, nil, p)
	}
	for _, i := range byTurnover(fixes, f) {
		free, ok := "", false
		for _, loc := range allLocs[d.Items[i].Zone] {
			if _, taken := e.occ[loc]; !taken {
				free, ok = loc, true
				break
			}
		}
		if !ok || countAfter(i, free) > maxMoves {
			skipped = append(skipped, i)
			continue
		}
		do(i, free)
	}

	near := nearLocations(d, e, p, nNear)
	cands := firstN(byTurnover(selectItems(d.Items, func(_ string, it Item) bool { return !it.Locked }), f), nCand)
	for step := 0; step < maxMoves; step++ {
		found, bestG, bestI, bestLoc := false, 0, "", ""
		for _, i := range cands {
			for _, loc := range near[d.Items[i].Zone] {
				if !e.Allowed(d.Items, i, loc) || countAfter(i, loc) > maxMoves {
					continue
				}
				// Largest gain wins; ties go to the lowest item ID, then the lowest location ID.
				g := e.Gain(i, loc)
				if g >= 1 && (!found || g > bestG || (g == bestG && (i < bestI || (i == bestI && loc < bestLoc)))) {
					found, bestG, bestI, bestLoc = true, g, i, loc
				}
			}
		}
		if !found {
			break
		}
		do(bestI, bestLoc)
	}
	return skipped, nil
}

// buildMoves lists every item whose location changed, sorted by item ID.
func buildMoves(orig, final map[string]string, f map[string]int, reason func(string) string) []Move {
	var out []Move
	for _, id := range sortedKeys(final) {
		from, ok := orig[id]
		if !ok || from != final[id] {
			out = append(out, Move{id, from, final[id], f[id], reason(id)})
		}
	}
	return out
}

// FullPlan runs SLT010 and then SLT011.
func FullPlan(d *Data, slots map[string]string, train [][]string, p Params) (*Plan, error) {
	f := TrainLines(train)
	start, err := Turnover(d, slots, f, p)
	if err != nil {
		return nil, err
	}
	e := NewEngine(d, p, train, start)
	passes := Refine(e, d, f, p)
	moves := buildMoves(slots, e.Slot, f, func(id string) string {
		if e.Slot[id] != start[id] {
			return "SWAP"
		}
		return "TURNOVER"
	})
	return &Plan{Slots: e.Slot, Moves: moves, Passes: passes}, nil
}

// BudgetPlan runs SLT012 with at most maxMoves moved items.
func BudgetPlan(d *Data, slots map[string]string, train [][]string, p Params, maxMoves int) (*Plan, error) {
	f := TrainLines(train)
	e := NewEngine(d, p, train, slots)
	skipped, err := Budget(e, d, f, p, maxMoves)
	if err != nil {
		return nil, err
	}
	moves := buildMoves(slots, e.Slot, f, func(string) string { return "BUDGET" })
	return &Plan{Slots: e.Slot, Moves: moves, Skipped: skipped}, nil
}
