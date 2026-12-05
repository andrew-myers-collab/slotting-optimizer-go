package slotting

import (
	"fmt"
	"os"
	"sort"
	"strings"
)

// TravelModel is the one-line description of the route model.
const TravelModel = "return routing from the dock (0,0) along the front cross aisle: " +
	"distance = 2*X + 2*sum(deepest y per visited aisle)"

// OutputFiles lists the files that Optimize writes, in report order.
var OutputFiles = []string{"proposed_slots.csv", "moves.csv", "simulation.csv", "report.txt"}

// Options are the optimize settings. MaxMoves < 0 is not allowed; nil means a full plan.
type Options struct {
	MaxMoves   *int
	TrainShare float64
	Params     Params
}

// Result is the summary of one optimize run.
type Result struct {
	Data   *Data
	Checks CheckResult
	Plan   *Plan
	Sim    []SimRow
	Top    []Move
	Paths  []string
	Text   string
}

// IOError is a failure to write an output file.
type IOError struct{ Err error }

func (e *IOError) Error() string { return e.Err.Error() }

// JoinPath joins a folder and a file name the way the original prints paths: no cleanup.
func JoinPath(dir, name string) string {
	if dir == "" || strings.HasSuffix(dir, "/") || strings.HasSuffix(dir, string(os.PathSeparator)) {
		return dir + name
	}
	return dir + string(os.PathSeparator) + name
}

// csvField quotes a field only when it holds a comma, a quote, or a line break.
func csvField(s string) string {
	if strings.ContainsAny(s, ",\"\r\n") {
		return `"` + strings.ReplaceAll(s, `"`, `""`) + `"`
	}
	return s
}

func writeCSV(path string, header []string, rows [][]string) error {
	var b strings.Builder
	for _, row := range append([][]string{header}, rows...) {
		for k, v := range row {
			if k > 0 {
				b.WriteByte(',')
			}
			b.WriteString(csvField(v))
		}
		b.WriteByte('\n')
	}
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

// TopMoves returns the 5 largest moves by train lines (ties: item ID).
func TopMoves(moves []Move) []Move {
	top := append([]Move(nil), moves...)
	sort.Slice(top, func(a, b int) bool {
		if top[a].TrainLines != top[b].TrainLines {
			return top[a].TrainLines > top[b].TrainLines
		}
		return top[a].Item < top[b].Item
	})
	if len(top) > 5 {
		top = top[:5]
	}
	return top
}

// MoveLine formats one move for the report and the demo.
func MoveLine(m Move) string {
	from := m.From
	if from == "" {
		from = "(none)"
	}
	return fmt.Sprintf("%-11s%8s -> %-8s lines %4d  %s", m.Item, from, m.To, m.TrainLines, m.Reason)
}

func orderItems(orders []*Order) [][]string {
	out := make([][]string, len(orders))
	for k, o := range orders {
		out[k] = o.Items
	}
	return out
}

// Optimize runs the checks, the plan, and the simulation, and writes the four output files.
func Optimize(layout, items, slots, orders, out string, opt Options) (*Result, error) {
	d, err := Load(layout, items, slots, orders)
	if err != nil {
		return nil, err
	}
	res := RunChecks(d)
	if errs := res.Errors(); len(errs) > 0 {
		lines := make([]string, len(errs))
		for k, f := range errs {
			lines[k] = f.String()
		}
		return nil, inputErr("checks failed:\n%s", strings.Join(lines, "\n"))
	}
	trainOrders, holdOrders, err := SplitOrders(GroupOrders(d), opt.TrainShare)
	if err != nil {
		return nil, err
	}
	train, hold := orderItems(trainOrders), orderItems(holdOrders)
	p := opt.Params
	var plan *Plan
	var title string
	if opt.MaxMoves == nil {
		plan, err = FullPlan(d, res.Slots, train, p)
		title = "Full plan (SLT010 turnover + SLT011 swap refinement)"
	} else {
		plan, err = BudgetPlan(d, res.Slots, train, p, *opt.MaxMoves)
		title = fmt.Sprintf("Budget plan (SLT012, --max-moves %d)", *opt.MaxMoves)
	}
	if err != nil {
		return nil, err
	}
	sim := []SimRow{
		SimulateSet("train", train, res.Slots, plan.Slots, d.Layout, p),
		SimulateSet("holdout", hold, res.Slots, plan.Slots, d.Layout, p),
	}

	if err := os.MkdirAll(out, 0o755); err != nil {
		return nil, &IOError{err}
	}
	paths := make([]string, len(OutputFiles))
	for k, name := range OutputFiles {
		paths[k] = JoinPath(out, name)
	}
	var slotRows, moveRows, simRows [][]string
	for _, id := range sortedKeys(plan.Slots) {
		slotRows = append(slotRows, []string{id, plan.Slots[id]})
	}
	for _, m := range plan.Moves {
		moveRows = append(moveRows, []string{m.Item, m.From, m.To, fmt.Sprint(m.TrainLines), m.Reason})
	}
	for _, r := range sim {
		simRows = append(simRows, r.Values())
	}
	top := TopMoves(plan.Moves)

	text := []string{title,
		fmt.Sprintf("Parameters: pitch %d cm, bay %d cm, front %d cm, train share %s",
			p.Pitch, p.Bay, p.Front, FormatShare(opt.TrainShare)),
		"Travel model: " + TravelModel,
		"Checks:"}
	for _, f := range res.Findings {
		text = append(text, "  "+f.String())
	}
	text = append(text, "Simulation (holdout orders were not used by the optimizer):", Table(sim),
		fmt.Sprintf("Moved items: %d", len(plan.Moves)))
	if opt.MaxMoves == nil {
		text = append(text, fmt.Sprintf("Swap refinement passes: %d", plan.Passes))
	}
	if len(plan.Skipped) > 0 {
		text = append(text, "Not placed (budget too small): "+strings.Join(plan.Skipped, ", "))
	}
	text = append(text, "Largest moves by train_lines:")
	for _, m := range top {
		text = append(text, "  "+MoveLine(m))
	}
	report := strings.Join(text, "\n")

	writes := []error{
		writeCSV(paths[0], []string{"item", "location_id"}, slotRows),
		writeCSV(paths[1], []string{"item", "from_location", "to_location", "train_lines", "reason"}, moveRows),
		writeCSV(paths[2], SimColumns, simRows),
		os.WriteFile(paths[3], []byte(report+"\n"), 0o644),
	}
	for _, err := range writes {
		if err != nil {
			return nil, &IOError{err}
		}
	}
	return &Result{Data: d, Checks: res, Plan: plan, Sim: sim, Top: top, Paths: paths, Text: report}, nil
}
