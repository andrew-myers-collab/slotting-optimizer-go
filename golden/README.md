# Golden cases

Each folder is one run of the original Python project `slotting-optimizer` on synthetic data.
The original ran on the build machine (Python 3.14). Its outputs were saved without change, except
that the temporary output folder in stdout is replaced by `{out}` and backslashes by `/`.

| Case | Kind | Command |
|---|---|---|
| `sample-full` | planted defects (SLT001, SLT003), full plan | `optimize` on `samples/` |
| `sample-budget30` | planted defects, budget plan | `optimize ... --max-moves 30` on `samples/` |
| `clean-small` | clean input, no findings | `optimize` on `clean-small/input` |
| `edge-budget` | edge: locked item in the wrong zone, unslotted item, blank CSV line, budget of 1 too small for all fixes, negative reduction, `--train-share 0.5 --pitch-cm 300` | `optimize` on `edge-budget/input` |
| `check-errors` | errors SLT002, SLT004, SLT005, SLT007 and warnings; exit code 2 | `check` on `check-errors/input` |

Files per case:
- `args.txt`: one argument per line. `{in}` is the case `input/` folder, `{samples}` is `samples/`, `{out}` is a temporary folder.
- `expected/`: `exit_code.txt`, `stdout.txt`, `stderr.txt`, and the four output files when the run wrote them.

The test `TestGolden` in `main_test.go` runs the port with the same arguments and compares each file as text (LF line ends).
