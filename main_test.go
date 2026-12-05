package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// norm makes text comparable across systems: LF line ends and forward slashes.
func norm(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, "\r\n", "\n"), "\\", "/")
}

func readText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return norm(string(b))
}

func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

// TestGolden runs each case in golden/ and compares the exit code, stdout, stderr,
// and every output file with the files that the original wrote.
func TestGolden(t *testing.T) {
	cases := []string{"sample-full", "sample-budget30", "clean-small", "edge-budget", "check-errors"}
	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			dir := filepath.Join("golden", name)
			out := filepath.Join(t.TempDir(), "out")
			var args []string
			for _, a := range strings.Split(readText(t, filepath.Join(dir, "args.txt")), "\n") {
				if a == "" {
					continue
				}
				a = strings.ReplaceAll(a, "{in}", filepath.Join(dir, "input"))
				a = strings.ReplaceAll(a, "{samples}", "samples")
				args = append(args, strings.ReplaceAll(a, "{out}", out))
			}
			code, stdout, stderr := runCLI(args...)
			exp := filepath.Join(dir, "expected")
			if want := strings.TrimSpace(readText(t, filepath.Join(exp, "exit_code.txt"))); strconv.Itoa(code) != want {
				t.Errorf("exit code %d, want %s", code, want)
			}
			replaceOut := func(s string) string { return strings.ReplaceAll(norm(s), norm(out), "{out}") }
			if got, want := replaceOut(stdout), readText(t, filepath.Join(exp, "stdout.txt")); got != want {
				t.Errorf("stdout differs\n--- got\n%s\n--- want\n%s", got, want)
			}
			if got, want := replaceOut(stderr), readText(t, filepath.Join(exp, "stderr.txt")); got != want {
				t.Errorf("stderr differs\n--- got\n%s\n--- want\n%s", got, want)
			}
			// A case that stops before the plan has no output files.
			compared := 0
			for _, name := range []string{"proposed_slots.csv", "moves.csv", "simulation.csv", "report.txt"} {
				if _, err := os.Stat(filepath.Join(exp, name)); err != nil {
					continue
				}
				compared++
				if got, want := readText(t, filepath.Join(out, name)), readText(t, filepath.Join(exp, name)); got != want {
					t.Errorf("%s differs\n--- got\n%s\n--- want\n%s", name, got, want)
				}
			}
		})
	}
}

// writeInputs writes a small valid input set and returns the check arguments.
func writeInputs(t *testing.T, override map[string]string) []string {
	t.Helper()
	files := map[string]string{
		"layout.csv": "location_id,aisle,bay,zone\nA01-B01,1,1,AMB\nA01-B02,1,2,AMB\nA02-B01,2,1,COLD\n",
		"items.csv":  "item,zone,locked\nDEMO-1,AMB,0\nDEMO-2,COLD,0\n",
		"slots.csv":  "item,location_id\nDEMO-1,A01-B02\nDEMO-2,A02-B01\n",
		"orders.csv": "order_id,order_date,item\nO1,2026-01-01,DEMO-1\nO2,2026-01-02,DEMO-2\n",
	}
	for k, v := range override {
		files[k] = v
	}
	dir := t.TempDir()
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return []string{"--layout", filepath.Join(dir, "layout.csv"), "--items", filepath.Join(dir, "items.csv"),
		"--slots", filepath.Join(dir, "slots.csv"), "--orders", filepath.Join(dir, "orders.csv")}
}

func TestExitCodes(t *testing.T) {
	cases := []struct {
		name     string
		override map[string]string
		args     func(in []string, out string) []string
		want     int
		stderr   string
	}{
		{"check clean", nil, func(in []string, _ string) []string { return append([]string{"check"}, in...) }, 0, ""},
		{"optimize clean", nil, func(in []string, out string) []string {
			return append(append([]string{"optimize"}, in...), "--out", out)
		}, 0, ""},
		{"missing file", nil, func(_ []string, _ string) []string {
			return []string{"check", "--layout", "missing.csv", "--items", "x", "--slots", "y", "--orders", "z"}
		}, 2, "error: missing.csv: "},
		{"empty file", map[string]string{"orders.csv": ""}, func(in []string, _ string) []string {
			return append([]string{"check"}, in...)
		}, 2, "missing column(s): order_id, order_date, item"},
		{"bad value", map[string]string{"items.csv": "item,zone,locked\nDEMO-1,AMB,yes\n"}, func(in []string, _ string) []string {
			return append([]string{"check"}, in...)
		}, 2, "locked must be 0 or 1"},
		{"wrong option", nil, func(in []string, _ string) []string {
			return append(append([]string{"check"}, in...), "--colour", "red")
		}, 2, "error: "},
		{"missing required option", nil, func(in []string, _ string) []string {
			return append([]string{"optimize"}, in...)
		}, 2, "required: --out"},
		{"unknown command", nil, func(_ []string, _ string) []string { return []string{"frobnicate"} }, 2, "unknown command"},
		{"no command", nil, func(_ []string, _ string) []string { return nil }, 2, "a command is required"},
		{"not an integer", nil, func(in []string, out string) []string {
			return append(append([]string{"optimize"}, in...), "--out", out, "--max-moves", "many")
		}, 2, "error: "},
		{"negative budget", nil, func(in []string, out string) []string {
			return append(append([]string{"optimize"}, in...), "--out", out, "--max-moves", "-1")
		}, 2, "--max-moves must be 0 or more"},
		{"train share out of range", nil, func(in []string, out string) []string {
			return append(append([]string{"optimize"}, in...), "--out", out, "--train-share", "1.5")
		}, 2, "--train-share must be between 0 and 1"},
		{"failed checks stop optimize", map[string]string{"slots.csv": "item,location_id\nDEMO-1,A01-B01\nDEMO-2,A01-B01\n"},
			func(in []string, out string) []string {
				return append(append([]string{"optimize"}, in...), "--out", out)
			},
			2, "error: checks failed:\nSLT002 ERROR: location A01-B01 holds 2 items: DEMO-1, DEMO-2"},
		{"generate-sample is not ported", nil, func(_ []string, _ string) []string {
			return []string{"generate-sample", "--out", "x"}
		}, 2, "not ported"},
		{"help", nil, func(_ []string, _ string) []string { return []string{"--help"} }, 0, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			in := writeInputs(t, c.override)
			code, _, stderr := runCLI(c.args(in, filepath.Join(t.TempDir(), "out"))...)
			if code != c.want || !strings.Contains(stderr, c.stderr) {
				t.Errorf("exit %d, want %d; stderr %q, want it to contain %q", code, c.want, stderr, c.stderr)
			}
		})
	}
}

func TestOptimizeWritesFourFiles(t *testing.T) {
	out := filepath.Join(t.TempDir(), "plan")
	code, stdout, _ := runCLI(append(append([]string{"optimize"}, writeInputs(t, nil)...), "--out", out)...)
	if code != 0 || !strings.Contains(stdout, "Files written:") {
		t.Fatalf("exit %d\n%s", code, stdout)
	}
	for _, name := range []string{"proposed_slots.csv", "moves.csv", "simulation.csv", "report.txt"} {
		if _, err := os.Stat(filepath.Join(out, name)); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestDemo(t *testing.T) {
	out := t.TempDir()
	code, stdout, stderr := runCLI("demo", "--out", out)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	for _, want := range []string{
		"Layout: 160 locations in 8 aisles (AMB 150, COLD 10); 120 items; 2000 orders",
		"SLT warnings: 2",
		"  train      1400          123.28          86.50         29.8",
		"  holdout     600          122.06          97.52         20.1",
		"  Moves: 116",
		"  Moved items: 30",
		"All data is synthetic; the saving is not a real result.",
	} {
		if !strings.Contains(stdout, want) {
			t.Errorf("demo output lacks %q", want)
		}
	}
}
