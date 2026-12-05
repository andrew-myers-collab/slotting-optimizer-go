# slotting-optimizer-go

[![ci](https://github.com/andrew-myers-collab/slotting-optimizer-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/slotting-optimizer-go/actions/workflows/ci.yml)

A Go port of the Python project `slotting-optimizer`. Same rules, same rule IDs, same rounding, same exit codes, and the same output files on the same synthetic data.

## Problem

In many pick warehouses, fast-moving items sit far from the dock, and items that ship together sit in different aisles. Pickers walk too far. This tool reads order history and a single-level rack layout, proposes new pick locations, and simulates the walking distance before and after. The test uses orders that the optimizer did not see (a holdout set), so the saving is not measured on the same data that produced the plan.

## Quick start

Go 1.22 or later, standard library only. No install step.

```
go run . demo
go test ./...
```

Use your own files:

```
go run . check    --layout L.csv --items I.csv --slots S.csv --orders O.csv
go run . optimize --layout L.csv --items I.csv --slots S.csv --orders O.csv --out plan
go run . optimize ... --out plan30 --max-moves 30
```

Optional `optimize` flags: `--train-share 0.7`, `--pitch-cm 400`, `--bay-cm 120`, `--front-cm 300`.
Exit codes: 0 is OK; 2 is an input or validation error (SLT002, SLT004, SLT005, SLT007, bad file, bad option).

Outputs per run: `proposed_slots.csv`, `moves.csv` (`item,from_location,to_location,train_lines,reason`), `simulation.csv`, `report.txt`.

## Sample output

Real output of `go run . demo` (the seed-3 sample of the original, in `samples/`):

```
Layout: 160 locations in 8 aisles (AMB 150, COLD 10); 120 items; 2000 orders
Travel model: return routing from the dock (0,0) along the front cross aisle: distance = 2*X + 2*sum(deepest y per visited aisle)
SLT warnings: 2
  SLT001 WARNING: COLD item DEMO-3023 is on AMB location A04-B17 (the optimizer fixes it)
  SLT003 WARNING: 4 order line(s) with unknown item skipped: DEMO-9901, DEMO-9902, DEMO-9903, DEMO-9904

Full plan (SLT010 + SLT011)
  set      orders  before m/order  after m/order  reduction %
  train      1400          123.28          86.50         29.8
  holdout     600          122.06          89.12         27.0
  Moves: 116
  5 largest moves by train_lines:
    DEMO-3072   A08-B12 -> A02-B01  lines  224  SWAP
    DEMO-3094   A07-B14 -> A01-B01  lines  185  SWAP
    DEMO-3091   A08-B11 -> A01-B02  lines  155  SWAP
    DEMO-3052   A08-B15 -> A02-B02  lines  112  SWAP
    DEMO-3053   A07-B04 -> A01-B03  lines  110  SWAP

Budget plan (SLT012, --max-moves 30)
  set      orders  before m/order  after m/order  reduction %
  train      1400          123.28          95.84         22.3
  holdout     600          122.06          97.52         20.1
  Moved items: 30
```

The demo then lists the files that it wrote under `demo_out/` and the run time. These numbers are equal to the numbers of the original.

## The travel model

One rack level, parallel aisles, one cross aisle at the front. The dock is at (0, 0). The picker uses return routing: walk along the front cross aisle to the farthest aisle with a pick, and into each visited aisle up to the deepest pick and back.

Coordinates: `x = (aisle - 1) * pitch`, `y = front + (bay - 1) * bay_width`, defaults 400, 300, 120 cm.

`distance = 2 * X + 2 * sum over visited aisles of Ymax`, where `X = (max visited aisle - 1) * pitch`.
All distances are integer centimeters. An item that appears twice in one order counts once.

| Picks (aisle, bay) | Distance (cm) |
|---|---|
| (1, 1) | 600 |
| (3, 5), (3, 2) | 3160 |
| (3, 5), (3, 2), (1, 10) | 5920 |

## Rules

Checks (`check` runs only these): SLT001 zone mismatch (warning, fixed unless locked), SLT002 shared location (error), SLT003 unknown order item (warning, line skipped), SLT004 zone capacity (error), SLT005 locked item with no slot (error), SLT006 unslotted item (warning, the optimizer places it), SLT007 location not in the layout (error).

Orders are sorted by (`order_date`, `order_id`). The first `floor(train_share * count)` are the train set.

- **SLT010 Turnover.** Per zone, free locations sorted by `(x + y, aisle, bay)`; items by (train lines descending, item ID). The n-th item takes the n-th location. Items with no train lines take the farthest locations. Locked items stay.
- **SLT011 Swap refinement.** Up to 5 passes over the top 30 non-locked items and the 60 locations nearest the dock per zone. Apply the best move or swap if it saves at least 1 cm (ties: lowest location ID). Stop after a pass with no change.
- **SLT012 Budget mode** (`--max-moves M`), in place of SLT010 and SLT011. Required fixes first (unslotted items, zone mismatches), then up to M steepest moves or swaps over the top 20 items, with at most M items away from their current location. Ties: lowest item ID, then lowest location ID.

## Design notes

- `internal/slotting` holds the library: `data.go` (CSV load), `checks.go` (SLT001 to SLT007), `geometry.go` (route distance, split), `optimize.go` (SLT010 to SLT012), `simulate.go` (rounding), `report.go` (output files). `main.go` is the command line.
- The `Engine` type keeps one assignment, a location-to-item index, and the distance of each train order. A test move recomputes only the orders that contain the two items, so the full demo runs in about 1 to 2 seconds.
- Go maps have no fixed order. Every place where order matters sorts first, with the same keys as the original. Locations keep the file order as the last tie-break, as the stable sort of the original does.
- Rounding uses integer arithmetic: meters are `cm / n` rounded half up to hundredths; the reduction is `1000 * (before - after) / before` rounded half away from zero to tenths. A small negative reduction prints as `-0.0`, as the `Decimal` type of the original does.
- The split uses `math/big` on the shortest decimal form of the share, so `0.7 * 2000` is exactly 1400.
- The demo embeds the sample files (`go:embed`) and writes them to `demo_out/sample/`, so it runs from any folder.
- Tests are table-driven. `TestGolden` runs the five cases in `golden/` and compares stdout, stderr, the exit code, and the four output files with the output of the original.

## Differences from the original

- `generate-sample` is not ported. The sample generator depends on the exact random number sequence of Python `random.Random(seed)`. The port uses the committed seed-3 files in `samples/` instead; the demo copies them to `demo_out/sample/`. The command exits 2 with a "not ported" message.
- The demo does not generate the sample; it copies the embedded sample. Its output lines are the same.
- Command-line parsing uses the Go `flag` package: `--opt value` and `--opt=value` work, also with one dash. Abbreviated option names (`--lay` for `--layout`) do not work. Usage and error texts differ from Python `argparse`; the exit code (2) is the same.
- The text of operating system errors (missing file) differs. The exit code (2) is the same.
- Dates must be `YYYY-MM-DD`. Python `date.fromisoformat` also accepts some other ISO 8601 forms (for example `20260101`).
- A failure to write an output file prints `error: ...` and exits 1. The original stops with a Python traceback (also exit 1).
- No other rule is left out. The original has no HTML or SVG output.

## Limits

- One level, one front cross aisle, return routing only. No shelf height, weight, cube, replenishment, batching, waves, or labor time.
- One pick per order line; quantity is ignored.
- In budget mode, if M is smaller than the number of required fixes (SLT001, SLT006), the extra fixes are not done and `report.txt` lists them. An unslotted item can then stay unslotted.
- The tool has no real WMS connection. It reads CSV files only.
- The sample saving comes from planted, synthetic data. It is not evidence of a saving in any real warehouse.

## Reference

R. de Koster, T. Le-Duc, and K. J. Roodbergen, "Design and control of warehouse order picking: a literature review", European Journal of Operational Research 182(2), 2007, pp. 481-501. Source for the return routing policy and turnover-based storage.

All data is synthetic.

## License

MIT. See [LICENSE](LICENSE).
