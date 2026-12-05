package slotting

import (
	"math/big"
	"sort"
	"strconv"
)

// Point is a pick position: the aisle number and the depth y in cm.
type Point struct{ Aisle, Y int }

// Coord returns (x, y) in cm for a location.
func Coord(loc Location, p Params) (int, int) {
	return (loc.Aisle - 1) * p.Pitch, p.Front + (loc.Bay-1)*p.Bay
}

func pointOf(loc Location, p Params) Point {
	_, y := Coord(loc, p)
	return Point{loc.Aisle, y}
}

// RouteDistance returns the return-routing distance in cm:
// 2 * (farthest aisle - 1) * pitch + 2 * sum of the deepest y per visited aisle.
func RouteDistance(points []Point, pitch int) int {
	// Orders are short, so a slice scan is faster than a map.
	deepest := make([]Point, 0, len(points))
	for _, pt := range points {
		found := false
		for k := range deepest {
			if deepest[k].Aisle == pt.Aisle {
				if pt.Y > deepest[k].Y {
					deepest[k].Y = pt.Y
				}
				found = true
				break
			}
		}
		if !found && pt.Y > -1 {
			deepest = append(deepest, pt)
		}
	}
	if len(deepest) == 0 {
		return 0
	}
	maxAisle, sum := deepest[0].Aisle, 0
	for _, d := range deepest {
		if d.Aisle > maxAisle {
			maxAisle = d.Aisle
		}
		sum += d.Y
	}
	return 2*(maxAisle-1)*pitch + 2*sum
}

// OrderDistance returns the route distance of one order. An item counts once;
// items without a valid location are ignored.
func OrderDistance(items []string, slots map[string]string, layout map[string]Location, p Params) int {
	seen := map[string]bool{}
	var pts []Point
	for _, id := range items {
		if seen[id] {
			continue
		}
		seen[id] = true
		lid, ok := slots[id]
		if !ok {
			continue
		}
		if loc, ok := layout[lid]; ok {
			pts = append(pts, pointOf(loc, p))
		}
	}
	return RouteDistance(pts, p.Pitch)
}

// dockLess orders locations by (x + y, aisle, bay): nearest to the dock first.
func dockLess(a, b Location, p Params) bool {
	ax, ay := Coord(a, p)
	bx, by := Coord(b, p)
	if ax+ay != bx+by {
		return ax+ay < bx+by
	}
	if a.Aisle != b.Aisle {
		return a.Aisle < b.Aisle
	}
	return a.Bay < b.Bay
}

// zoneLocations returns the location IDs of one zone, minus blocked ones, nearest to the dock first.
func zoneLocations(d *Data, z string, blocked map[string]bool, p Params) []string {
	var locs []Location
	for _, id := range d.LayoutOrder {
		if loc := d.Layout[id]; loc.Zone == z && !blocked[id] {
			locs = append(locs, loc)
		}
	}
	sort.SliceStable(locs, func(a, b int) bool { return dockLess(locs[a], locs[b], p) })
	ids := make([]string, len(locs))
	for k, loc := range locs {
		ids[k] = loc.ID
	}
	return ids
}

// Order is one order: its earliest date and its known items (duplicates kept).
type Order struct {
	ID, Date string
	Items    []string
}

// GroupOrders groups order lines by order ID. Unknown items are removed (SLT003).
func GroupOrders(d *Data) map[string]*Order {
	orders := map[string]*Order{}
	for _, l := range d.OrderLines {
		o, ok := orders[l.OrderID]
		if !ok {
			o = &Order{ID: l.OrderID, Date: l.Date, Items: []string{}}
			orders[l.OrderID] = o
		}
		if l.Date < o.Date {
			o.Date = l.Date
		}
		if _, known := d.Items[l.Item]; known {
			o.Items = append(o.Items, l.Item)
		}
	}
	return orders
}

// SplitOrders sorts orders by (date, order ID). The first floor(share * count) are the train set.
func SplitOrders(orders map[string]*Order, share float64) (train, holdout []*Order, err error) {
	if !(share >= 0 && share <= 1) {
		return nil, nil, inputErr("--train-share must be between 0 and 1")
	}
	all := make([]*Order, 0, len(orders))
	for _, o := range orders {
		all = append(all, o)
	}
	sort.Slice(all, func(a, b int) bool {
		if all[a].Date != all[b].Date {
			return all[a].Date < all[b].Date
		}
		return all[a].ID < all[b].ID
	})
	// Use the shortest decimal form of share, as the original does, so 0.7 * 10 is exactly 7.
	r, _ := new(big.Rat).SetString(strconv.FormatFloat(share, 'g', -1, 64))
	r.Mul(r, new(big.Rat).SetInt64(int64(len(all))))
	n := new(big.Int).Quo(r.Num(), r.Denom()).Int64()
	return all[:n], all[n:], nil
}

// FormatShare prints a float the way the original prints it ("0.7", "1.0").
func FormatShare(v float64) string {
	abs := v
	if abs < 0 {
		abs = -abs
	}
	if abs != 0 && (abs < 1e-4 || abs >= 1e16) {
		return strconv.FormatFloat(v, 'e', -1, 64)
	}
	s := strconv.FormatFloat(v, 'f', -1, 64)
	for _, c := range s {
		if c == '.' {
			return s
		}
	}
	return s + ".0"
}
