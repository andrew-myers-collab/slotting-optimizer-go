// Command slotting-optimizer-go proposes pick locations from order history and
// simulates the walking distance before and after. All data is synthetic.
package main

import (
	"embed"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"example.com/slotting-optimizer-go/internal/slotting"
)

//go:embed samples/*.csv samples/planted.json
var samples embed.FS

const usage = `usage: slotting-optimizer-go <command> [options]

commands:
  check     --layout L --items I --slots S --orders O
  optimize  --layout L --items I --slots S --orders O --out DIR
            [--max-moves M] [--train-share 0.7] [--pitch-cm 400] [--bay-cm 120] [--front-cm 300]
  demo      [--out demo_out]   run a full plan and a 30-move plan on the sample data

exit codes: 0 OK, 2 input or validation error
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// usageError prints an argument error the way the original does and returns exit code 2.
func usageError(stderr io.Writer, format string, a ...any) int {
	fmt.Fprint(stderr, usage)
	fmt.Fprintf(stderr, "error: "+format+"\n", a...)
	return 2
}

// run executes one command and returns the exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		return usageError(stderr, "a command is required")
	}
	cmd, rest := args[0], args[1:]
	switch cmd {
	case "-h", "--help", "help":
		fmt.Fprint(stdout, usage)
		return 0
	case "check", "optimize", "demo":
	case "generate-sample":
		return usageError(stderr, "generate-sample is not ported; the sample files are in samples/")
	default:
		return usageError(stderr, "unknown command %q", cmd)
	}

	fs := flag.NewFlagSet(cmd, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	inputs := map[string]*string{}
	if cmd != "demo" {
		for _, name := range []string{"layout", "items", "slots", "orders"} {
			inputs[name] = fs.String(name, "", "")
		}
	}
	var out *string
	opt := slotting.Options{Params: slotting.DefaultParams()}
	switch cmd {
	case "optimize":
		out = fs.String("out", "", "")
		fs.Func("max-moves", "", func(s string) error {
			n, err := strconv.Atoi(s)
			opt.MaxMoves = &n
			return err
		})
		fs.Float64Var(&opt.TrainShare, "train-share", 0.7, "")
		fs.IntVar(&opt.Params.Pitch, "pitch-cm", 400, "")
		fs.IntVar(&opt.Params.Bay, "bay-cm", 120, "")
		fs.IntVar(&opt.Params.Front, "front-cm", 300, "")
	case "demo":
		out = fs.String("out", "demo_out", "")
	}
	if err := fs.Parse(rest); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			fmt.Fprint(stdout, usage)
			return 0
		}
		return usageError(stderr, "%v", err)
	}
	if fs.NArg() > 0 {
		return usageError(stderr, "unrecognized arguments: %v", fs.Args())
	}
	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })
	var required []string
	switch cmd {
	case "check":
		required = []string{"layout", "items", "slots", "orders"}
	case "optimize":
		required = []string{"layout", "items", "slots", "orders", "out"}
	}
	for _, name := range required {
		if !set[name] {
			return usageError(stderr, "the following arguments are required: --%s", name)
		}
	}

	var code int
	var err error
	switch cmd {
	case "check":
		code, err = cmdCheck(*inputs["layout"], *inputs["items"], *inputs["slots"], *inputs["orders"], stdout)
	case "optimize":
		code, err = cmdOptimize(*inputs["layout"], *inputs["items"], *inputs["slots"], *inputs["orders"], *out, opt, stdout)
	case "demo":
		code, err = cmdDemo(*out, stdout)
	}
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		if slotting.IsInputError(err) {
			return 2
		}
		return 1
	}
	return code
}

func cmdCheck(layout, items, slots, orders string, stdout io.Writer) (int, error) {
	d, err := slotting.Load(layout, items, slots, orders)
	if err != nil {
		return 0, err
	}
	res := slotting.RunChecks(d)
	for _, f := range res.Findings {
		fmt.Fprintln(stdout, f)
	}
	nErr := len(res.Errors())
	fmt.Fprintf(stdout, "%d error(s), %d warning(s)\n", nErr, len(res.Findings)-nErr)
	if nErr > 0 {
		return 2, nil
	}
	return 0, nil
}

func cmdOptimize(layout, items, slots, orders, out string, opt slotting.Options, stdout io.Writer) (int, error) {
	r, err := slotting.Optimize(layout, items, slots, orders, out, opt)
	if err != nil {
		return 0, err
	}
	fmt.Fprintln(stdout, r.Text)
	fmt.Fprintln(stdout, "Files written:")
	for _, p := range r.Paths {
		fmt.Fprintln(stdout, "  "+p)
	}
	return 0, nil
}

// writeSamples copies the embedded sample files to dir and returns the paths of the four inputs and planted.json.
func writeSamples(dir string) ([]string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	var paths []string
	for _, name := range []string{"layout.csv", "items.csv", "current_slots.csv", "orders.csv", "planted.json"} {
		b, err := samples.ReadFile("samples/" + name)
		if err != nil {
			return nil, err
		}
		p := slotting.JoinPath(dir, name)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			return nil, err
		}
		paths = append(paths, p)
	}
	return paths, nil
}

func cmdDemo(root string, stdout io.Writer) (int, error) {
	t0 := time.Now()
	files, err := writeSamples(slotting.JoinPath(root, "sample"))
	if err != nil {
		return 0, err
	}
	in := files[:4]
	opt := slotting.Options{TrainShare: 0.7, Params: slotting.DefaultParams()}
	full, err := slotting.Optimize(in[0], in[1], in[2], in[3], slotting.JoinPath(root, "full"), opt)
	if err != nil {
		return 0, err
	}
	d := full.Data
	zones, aisles, orders := map[string]int{}, map[int]bool{}, map[string]bool{}
	for _, loc := range d.Layout {
		zones[loc.Zone]++
		aisles[loc.Aisle] = true
	}
	for _, l := range d.OrderLines {
		orders[l.OrderID] = true
	}
	fmt.Fprintf(stdout, "Layout: %d locations in %d aisles (AMB %d, COLD %d); %d items; %d orders\n",
		len(d.Layout), len(aisles), zones["AMB"], zones["COLD"], len(d.Items), len(orders))
	fmt.Fprintf(stdout, "Travel model: %s\n", slotting.TravelModel)
	var warnings []slotting.Finding
	for _, f := range full.Checks.Findings {
		if f.Level == "WARNING" {
			warnings = append(warnings, f)
		}
	}
	fmt.Fprintf(stdout, "SLT warnings: %d\n", len(warnings))
	for _, f := range warnings {
		fmt.Fprintf(stdout, "  %s\n", f)
	}
	fmt.Fprintln(stdout, "\nFull plan (SLT010 + SLT011)")
	fmt.Fprintln(stdout, slotting.Table(full.Sim))
	fmt.Fprintf(stdout, "  Moves: %d\n", len(full.Plan.Moves))
	fmt.Fprintln(stdout, "  5 largest moves by train_lines:")
	for _, m := range full.Top {
		fmt.Fprintf(stdout, "    %s\n", slotting.MoveLine(m))
	}

	budget := 30
	opt.MaxMoves = &budget
	bud, err := slotting.Optimize(in[0], in[1], in[2], in[3], slotting.JoinPath(root, "budget"), opt)
	if err != nil {
		return 0, err
	}
	fmt.Fprintln(stdout, "\nBudget plan (SLT012, --max-moves 30)")
	fmt.Fprintln(stdout, slotting.Table(bud.Sim))
	fmt.Fprintf(stdout, "  Moved items: %d\n", len(bud.Plan.Moves))
	fmt.Fprintln(stdout, "\nFiles written:")
	for _, p := range append(append(files, full.Paths...), bud.Paths...) {
		fmt.Fprintf(stdout, "  %s\n", p)
	}
	fmt.Fprintf(stdout, "Done in %.1f s. All data is synthetic; the saving is not a real result.\n", time.Since(t0).Seconds())
	return 0, nil
}
