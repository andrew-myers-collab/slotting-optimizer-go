package slotting

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var P = DefaultParams()

// grid builds a layout of aisles x bays in one zone. Items and slots are empty.
func grid(aisles, bays int, zone string) *Data {
	d := &Data{Layout: map[string]Location{}, Items: map[string]Item{}}
	for a := 1; a <= aisles; a++ {
		for b := 1; b <= bays; b++ {
			id := fmt.Sprintf("A%02d-B%02d", a, b)
			d.Layout[id] = Location{id, a, b, zone}
			d.LayoutOrder = append(d.LayoutOrder, id)
		}
	}
	return d
}

func addItems(d *Data, zone string, locked bool, ids ...string) {
	for _, id := range ids {
		d.Items[id] = Item{zone, locked}
		d.ItemOrder = append(d.ItemOrder, id)
	}
}

func loc(a, b int) Location { return Location{fmt.Sprintf("A%02d-B%02d", a, b), a, b, "AMB"} }

func TestCoord(t *testing.T) {
	cases := []struct {
		a, b, x, y int
	}{{3, 7, 800, 1020}, {1, 1, 0, 300}}
	for _, c := range cases {
		if x, y := Coord(loc(c.a, c.b), P); x != c.x || y != c.y {
			t.Errorf("Coord(%d,%d) = (%d,%d), want (%d,%d)", c.a, c.b, x, y, c.x, c.y)
		}
	}
}

func TestRouteDistanceWorkedExamples(t *testing.T) {
	cases := []struct {
		name  string
		picks [][2]int
		p     Params
		want  int
	}{
		{"one pick", [][2]int{{1, 1}}, P, 600},
		{"two picks same aisle", [][2]int{{3, 5}, {3, 2}}, P, 3160},
		{"three picks", [][2]int{{3, 5}, {3, 2}, {1, 10}}, P, 5920},
		{"custom pitch", [][2]int{{3, 5}, {3, 2}}, Params{300, 120, 300}, 2760},
		{"no picks", nil, P, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			layout, slots := map[string]Location{}, map[string]string{}
			var items []string
			for k, ab := range c.picks {
				l := loc(ab[0], ab[1])
				layout[l.ID] = l
				id := fmt.Sprintf("I%d", k)
				slots[id] = l.ID
				items = append(items, id)
			}
			if got := OrderDistance(items, slots, layout, c.p); got != c.want {
				t.Errorf("got %d, want %d", got, c.want)
			}
		})
	}
}

func TestOrderDistanceDuplicateAndUnknownItems(t *testing.T) {
	l := loc(3, 5)
	layout, slots := map[string]Location{l.ID: l}, map[string]string{"I1": l.ID}
	once := OrderDistance([]string{"I1"}, slots, layout, P)
	if twice := OrderDistance([]string{"I1", "I1"}, slots, layout, P); twice != once {
		t.Errorf("duplicate item: %d != %d", twice, once)
	}
	if got := OrderDistance([]string{"NOPE"}, slots, layout, P); got != 0 {
		t.Errorf("unknown item: got %d, want 0", got)
	}
}

func splitFixture() map[string]*Order {
	return map[string]*Order{
		"O3": {"O3", "2026-01-02", nil}, "O1": {"O1", "2026-01-02", nil},
		"O9": {"O9", "2026-01-01", nil}, "O2": {"O2", "2026-01-03", nil},
	}
}

func ids(orders []*Order) []string {
	var out []string
	for _, o := range orders {
		out = append(out, o.ID)
	}
	return out
}

func TestSplitOrders(t *testing.T) {
	many := map[string]*Order{}
	for k := 0; k < 2000; k++ {
		id := fmt.Sprintf("O%04d", k)
		many[id] = &Order{id, "2026-01-01", nil}
	}
	cases := []struct {
		name      string
		orders    map[string]*Order
		share     float64
		wantTrain int
	}{
		{"half", splitFixture(), 0.5, 2},
		{"floor of 2.8", splitFixture(), 0.7, 2},
		{"0.7 of 2000 is exactly 1400", many, 0.7, 1400},
		{"all train", splitFixture(), 1, 4},
		{"no train", splitFixture(), 0, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			train, hold, err := SplitOrders(c.orders, c.share)
			if err != nil || len(train) != c.wantTrain || len(train)+len(hold) != len(c.orders) {
				t.Fatalf("train %d hold %d err %v", len(train), len(hold), err)
			}
		})
	}
	train, hold, _ := SplitOrders(splitFixture(), 0.5)
	if got := append(ids(train), ids(hold)...); !reflect.DeepEqual(got, []string{"O9", "O1", "O3", "O2"}) {
		t.Errorf("sort order %v", got)
	}
}

func TestSplitOrdersRejectsBadShare(t *testing.T) {
	for _, share := range []float64{-0.1, 1.5} {
		if _, _, err := SplitOrders(splitFixture(), share); !IsInputError(err) {
			t.Errorf("share %v: want InputError, got %v", share, err)
		}
	}
}

func TestMetersRounding(t *testing.T) {
	cases := []struct {
		cm, n int
		want  string
	}{
		{17259320, 1, "172593.20"}, {5, 1, "0.05"}, {1, 2, "0.01"}, {1, 3, "0.00"},
		{100, 0, "0.00"}, {12345, 7, "17.64"}, {7, 2, "0.04"},
	}
	for _, c := range cases {
		if got := Meters(c.cm, c.n); got != c.want {
			t.Errorf("Meters(%d,%d) = %s, want %s", c.cm, c.n, got, c.want)
		}
	}
}

func TestReductionRounding(t *testing.T) {
	cases := []struct {
		before, after int
		want          string
	}{
		{1000, 700, "30.0"}, {0, 10, "0.0"}, {100, 100, "0.0"}, {2000, 1999, "0.1"},
		{20000, 19999, "0.0"}, {20000, 20001, "-0.0"}, {6360, 7560, "-18.9"}, {1000, 999, "0.1"},
		{2000, 1001, "50.0"},
	}
	for _, c := range cases {
		if got := Reduction(c.before, c.after); got != c.want {
			t.Errorf("Reduction(%d,%d) = %s, want %s", c.before, c.after, got, c.want)
		}
	}
}

func TestFormatShare(t *testing.T) {
	for v, want := range map[float64]string{0.7: "0.7", 1: "1.0", 0: "0.0", 0.25: "0.25"} {
		if got := FormatShare(v); got != want {
			t.Errorf("FormatShare(%v) = %s, want %s", v, got, want)
		}
	}
}

func TestTurnover(t *testing.T) {
	cases := []struct {
		name  string
		items map[string]bool // id -> locked
		slots map[string]string
		f     map[string]int
		cold  bool
		want  map[string]string
	}{
		{"ranking order", map[string]bool{"a": false, "b": false, "c": false}, nil,
			map[string]int{"a": 1, "b": 3, "c": 2}, false,
			map[string]string{"b": "A01-B01", "c": "A01-B02", "a": "A01-B03"}},
		{"ties by item ID", map[string]bool{"b": false, "a": false}, nil,
			map[string]int{"a": 2, "b": 2}, false, map[string]string{"a": "A01-B01", "b": "A01-B02"}},
		{"dead items take farthest", map[string]bool{"a": false, "d": false}, nil,
			map[string]int{"a": 2}, false, map[string]string{"a": "A01-B01", "d": "A01-B05"}},
		{"locked excluded", map[string]bool{"k": true, "a": false}, map[string]string{"k": "A01-B01"},
			map[string]int{"a": 5, "k": 1}, false, map[string]string{"k": "A01-B01", "a": "A01-B02"}},
		{"zone separation", map[string]bool{"a": false}, nil,
			map[string]int{"c": 9, "a": 1}, true, map[string]string{"c": "A02-B01", "a": "A01-B01"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := grid(1, 5, "AMB")
			for id, lk := range c.items {
				addItems(d, "AMB", lk, id)
			}
			if c.cold {
				d.Layout["A02-B01"] = Location{"A02-B01", 2, 1, "COLD"}
				d.LayoutOrder = append(d.LayoutOrder, "A02-B01")
				addItems(d, "COLD", false, "c")
			}
			got, err := Turnover(d, c.slots, c.f, P)
			if err != nil || !reflect.DeepEqual(got, c.want) {
				t.Errorf("got %v (err %v), want %v", got, err, c.want)
			}
		})
	}
}

// refineFixture: x has 3 single-line orders on A01-B01, w has 2 on A02-B02.
// The best test for w is a swap with y on A01-B02: gain 2 * 800 = 1600 cm.
func refineFixture() (*Data, [][]string, map[string]string) {
	d := grid(2, 2, "AMB")
	addItems(d, "AMB", false, "w", "x", "y", "z")
	orders := [][]string{{"x"}, {"x"}, {"x"}, {"w"}, {"w"}}
	slots := map[string]string{"x": "A01-B01", "y": "A01-B02", "z": "A02-B01", "w": "A02-B02"}
	return d, orders, slots
}

func TestRefineOneSwapSavesKnownCM(t *testing.T) {
	d, orders, slots := refineFixture()
	e := NewEngine(d, P, orders, slots)
	if e.Total() != 3*600+2*1640 {
		t.Fatalf("start total %d", e.Total())
	}
	passes := Refine(e, d, TrainLines(orders), P)
	if e.Total() != 3*600+2*840 || e.Slot["w"] != "A01-B02" || e.Slot["y"] != "A02-B02" || passes != 2 {
		t.Errorf("total %d, w %s, y %s, passes %d", e.Total(), e.Slot["w"], e.Slot["y"], passes)
	}
}

func TestRefineGainBelowOneCMNotApplied(t *testing.T) {
	d, _, _ := refineFixture()
	slots := map[string]string{"x": "A01-B01", "w": "A01-B02", "y": "A02-B01", "z": "A02-B02"}
	orders := [][]string{{"x"}, {"x"}, {"w"}}
	e := NewEngine(d, P, orders, slots)
	Refine(e, d, TrainLines(orders), P)
	if !reflect.DeepEqual(e.Slot, slots) {
		t.Errorf("slots changed: %v", e.Slot)
	}
}

func TestRefineNeverSwapsLockedItem(t *testing.T) {
	d, orders, slots := refineFixture()
	d.Items["y"] = Item{"AMB", true}
	e := NewEngine(d, P, orders, slots)
	Refine(e, d, TrainLines(orders), P)
	if e.Slot["y"] != "A01-B02" {
		t.Errorf("locked y moved to %s", e.Slot["y"])
	}
}

// budgetFixture: x (3 lines) on A02-B02, w (2 lines) on A02-B01; A01-B01 and A01-B02 are free.
func budgetFixture() (*Data, [][]string, map[string]string) {
	d := grid(2, 2, "AMB")
	addItems(d, "AMB", false, "x", "w")
	return d, [][]string{{"x"}, {"x"}, {"x"}, {"w"}, {"w"}}, map[string]string{"x": "A02-B02", "w": "A02-B01"}
}

func TestBudgetPlan(t *testing.T) {
	cases := []struct {
		name string
		max  int
		want []Move
	}{
		{"zero budget gives no moves", 0, nil},
		// x to A01-B01 saves 3 * 1040 = 3120 cm, the largest single gain.
		{"steepest choice", 1, []Move{{"x", "A02-B02", "A01-B01", 3, "BUDGET"}}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d, orders, slots := budgetFixture()
			plan, err := BudgetPlan(d, slots, orders, P, c.max)
			if err != nil || !reflect.DeepEqual(plan.Moves, c.want) {
				t.Errorf("moves %v err %v, want %v", plan.Moves, err, c.want)
			}
		})
	}
}

func TestBudgetNeverExceedsMaxMoves(t *testing.T) {
	for m := 0; m < 4; m++ {
		d, orders, slots := budgetFixture()
		plan, err := BudgetPlan(d, slots, orders, P, m)
		if err != nil || len(plan.Moves) > m {
			t.Errorf("max %d: %d moves (err %v)", m, len(plan.Moves), err)
		}
	}
}

func TestBudgetUnslottedFixCountsAgainstBudget(t *testing.T) {
	d, orders, slots := budgetFixture()
	addItems(d, "AMB", false, "u")
	e := NewEngine(d, P, orders, slots)
	skipped, err := Budget(e, d, TrainLines(orders), P, 0)
	if err != nil || !reflect.DeepEqual(skipped, []string{"u"}) {
		t.Errorf("skipped %v err %v", skipped, err)
	}
	if _, err := Budget(e, d, TrainLines(orders), P, -1); !IsInputError(err) {
		t.Errorf("negative budget: want InputError, got %v", err)
	}
}

// checkFixture is a clean input: two AMB items and one COLD item in place.
func checkFixture() *Data {
	d := &Data{Layout: map[string]Location{}, Items: map[string]Item{}}
	for _, l := range []Location{{"A01-B01", 1, 1, "AMB"}, {"A01-B02", 1, 2, "AMB"}, {"A02-B01", 2, 1, "AMB"},
		{"A02-B02", 2, 2, "AMB"}, {"A03-B01", 3, 1, "COLD"}} {
		d.Layout[l.ID] = l
		d.LayoutOrder = append(d.LayoutOrder, l.ID)
	}
	addItems(d, "AMB", false, "I1", "I2")
	addItems(d, "COLD", false, "C1")
	d.SlotRows = []SlotRow{{"I1", "A01-B01"}, {"I2", "A01-B02"}, {"C1", "A03-B01"}}
	d.OrderLines = []OrderLine{{"O1", "2026-01-01", "I1"}, {"O2", "2026-01-02", "I2"}}
	return d
}

func codes(fs []Finding) []string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Code)
	}
	return out
}

func TestChecksRules(t *testing.T) {
	cases := []struct {
		rule   string
		change func(d *Data)
		want   []string
		errors int
	}{
		{"clean input", func(d *Data) {}, nil, 0},
		{"SLT001 zone mismatch", func(d *Data) { d.SlotRows[2].Location = "A02-B01" }, []string{"SLT001"}, 0},
		{"SLT002 shared location", func(d *Data) { d.SlotRows[1].Location = "A01-B01" }, []string{"SLT002"}, 1},
		{"SLT003 unknown order item", func(d *Data) {
			d.OrderLines = append(d.OrderLines, OrderLine{"O3", "2026-01-03", "ZZZ"})
		}, []string{"SLT003"}, 0},
		{"SLT004 zone capacity", func(d *Data) {
			addItems(d, "COLD", false, "C2")
		}, []string{"SLT004", "SLT006"}, 1},
		{"SLT005 locked item with no slot", func(d *Data) { addItems(d, "AMB", true, "I3") }, []string{"SLT005"}, 1},
		{"SLT006 unslotted item", func(d *Data) { addItems(d, "AMB", false, "I3") }, []string{"SLT006"}, 0},
		{"SLT007 location not in layout", func(d *Data) { d.SlotRows[1].Location = "Z99-B99" },
			[]string{"SLT006", "SLT007"}, 1},
	}
	for _, c := range cases {
		t.Run(c.rule, func(t *testing.T) {
			d := checkFixture()
			c.change(d)
			res := RunChecks(d)
			if got := codes(res.Findings); !reflect.DeepEqual(got, c.want) || len(res.Errors()) != c.errors {
				t.Errorf("codes %v errors %d, want %v errors %d", got, len(res.Errors()), c.want, c.errors)
			}
		})
	}
}

func TestChecksMessages(t *testing.T) {
	d := checkFixture()
	d.Items["C1"] = Item{"COLD", true}
	d.SlotRows[2].Location = "A02-B01"
	d.OrderLines = append(d.OrderLines, OrderLine{"O3", "2026-01-03", "ZZZ"}, OrderLine{"O4", "2026-01-03", "AAA"})
	res := RunChecks(d)
	want := []string{
		"SLT001 WARNING: COLD item C1 is on AMB location A02-B01 (locked, not fixed)",
		"SLT003 WARNING: 2 order line(s) with unknown item skipped: AAA, ZZZ",
	}
	var got []string
	for _, f := range res.Findings {
		got = append(got, f.String())
	}
	if !reflect.DeepEqual(got, want) || res.UnknownLines != 2 {
		t.Errorf("got %q (unknown %d)", got, res.UnknownLines)
	}
}

func TestLoadErrors(t *testing.T) {
	good := map[string]string{
		"layout.csv": "location_id,aisle,bay,zone\nA01-B01,1,1,AMB\n",
		"items.csv":  "item,zone,locked\nI1,AMB,0\n",
		"slots.csv":  "item,location_id\nI1,A01-B01\n",
		"orders.csv": "order_id,order_date,item\nO1,2026-01-01,I1\n",
	}
	cases := []struct {
		name, file, body, want string
	}{
		{"valid input", "", "", ""},
		{"BOM and blank line", "layout.csv", "\xef\xbb\xbflocation_id,aisle,bay,zone\n\nA01-B01,1,1,AMB\n", ""},
		{"empty file", "items.csv", "", "missing column(s): item, zone, locked"},
		{"missing column", "slots.csv", "item\nI1\n", "missing column(s): location_id"},
		{"bad integer", "layout.csv", "location_id,aisle,bay,zone\nA01-B01,x,1,AMB\n", "line 2: 'x' is not an integer"},
		{"zero bay", "layout.csv", "location_id,aisle,bay,zone\nA01-B01,1,0,AMB\n", "line 2: '0' must be 1 or more"},
		{"bad zone", "items.csv", "item,zone,locked\nI1,FROZEN,0\n", "zone 'FROZEN' is not AMB or COLD"},
		{"bad locked flag", "items.csv", "item,zone,locked\nI1,AMB,2\n", "locked must be 0 or 1"},
		{"duplicate location", "layout.csv", "location_id,aisle,bay,zone\nA,1,1,AMB\nA,1,2,AMB\n", "line 3: duplicate location A"},
		{"slot of unknown item", "slots.csv", "item,location_id\nQ,A01-B01\n", "item Q is not in items.csv"},
		{"two slot rows", "slots.csv", "item,location_id\nI1,A01-B01\nI1,A01-B01\n", "item I1 has more than one row"},
		{"bad date", "orders.csv", "order_id,order_date,item\nO1,2026-13-01,I1\n", "bad date '2026-13-01'"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			for name, body := range good {
				if name == c.file {
					body = c.body
				}
				if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			p := func(n string) string { return filepath.Join(dir, n) }
			_, err := Load(p("layout.csv"), p("items.csv"), p("slots.csv"), p("orders.csv"))
			if c.want == "" {
				if err != nil {
					t.Fatalf("unexpected error %v", err)
				}
				return
			}
			if !IsInputError(err) || !strings.Contains(err.Error(), c.want) {
				t.Errorf("got %v, want an InputError with %q", err, c.want)
			}
		})
	}
}

func TestLoadMissingFile(t *testing.T) {
	_, err := Load("missing.csv", "x", "y", "z")
	if !IsInputError(err) || !strings.HasPrefix(err.Error(), "missing.csv: ") {
		t.Errorf("got %v", err)
	}
}

func TestTopMovesAndMoveLine(t *testing.T) {
	moves := []Move{{"B", "", "A01-B01", 3, "BUDGET"}, {"A", "A02-B02", "A01-B02", 3, "SWAP"},
		{"C", "X", "Y", 9, "TURNOVER"}, {"D", "X", "Y", 1, "T"}, {"E", "X", "Y", 1, "T"}, {"F", "X", "Y", 0, "T"}}
	top := TopMoves(moves)
	if got := ids2(top); !reflect.DeepEqual(got, []string{"C", "A", "B", "D", "E"}) {
		t.Errorf("top %v", got)
	}
	if got := MoveLine(moves[0]); got != "B            (none) -> A01-B01  lines    3  BUDGET" {
		t.Errorf("line %q", got)
	}
}

func ids2(ms []Move) []string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Item)
	}
	return out
}

func TestCSVFieldQuoting(t *testing.T) {
	for in, want := range map[string]string{"A01": "A01", "a,b": `"a,b"`, `q"t`: `"q""t"`, "": ""} {
		if got := csvField(in); got != want {
			t.Errorf("csvField(%q) = %q, want %q", in, got, want)
		}
	}
}
