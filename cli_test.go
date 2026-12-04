package main

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

type goldenCase struct {
	name   string
	args   []string
	stdout string
	stderr string
	exit   int
}

// loadGolden reads each golden case folder: args.txt, stdout.txt, stderr.txt, exit.txt.
func loadGolden(t *testing.T) []goldenCase {
	t.Helper()
	dirs, err := filepath.Glob(filepath.Join("golden", "*", "args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return normalize(string(data))
	}
	var cases []goldenCase
	for _, argsFile := range dirs {
		dir := filepath.Dir(argsFile)
		exit, err := strconv.Atoi(strings.TrimSpace(read(filepath.Join(dir, "exit.txt"))))
		if err != nil {
			t.Fatal(err)
		}
		cases = append(cases, goldenCase{
			name:   filepath.Base(dir),
			args:   strings.Fields(read(argsFile)),
			stdout: read(filepath.Join(dir, "stdout.txt")),
			stderr: read(filepath.Join(dir, "stderr.txt")),
			exit:   exit,
		})
	}
	return cases
}

func TestGolden(t *testing.T) {
	cases := loadGolden(t)
	if len(cases) < 3 {
		t.Fatalf("only %d golden cases", len(cases))
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, out, errOut := runCLI(c.args...)
			if code != c.exit {
				t.Errorf("exit %d, want %d (stderr %q)", code, c.exit, errOut)
			}
			if normalize(out) != c.stdout {
				t.Errorf("stdout differs\n--- got ---\n%s\n--- want ---\n%s", out, c.stdout)
			}
			if normalize(errOut) != c.stderr {
				t.Errorf("stderr %q, want %q", errOut, c.stderr)
			}
		})
	}
}

func TestGoldenCoversEachKind(t *testing.T) {
	want := map[string]bool{"clean_compare_json": false, "demo_compare_json": false, "edge_compare_json": false, "cycle_check_json": false}
	for _, c := range loadGolden(t) {
		if _, ok := want[c.name]; ok {
			want[c.name] = true
		}
	}
	for name, found := range want {
		if !found {
			t.Errorf("golden case %s is missing", name)
		}
	}
}

func TestInputErrors(t *testing.T) {
	good := itemHeader + "\nDEMO-1,A,Demo,EA,make,1\nDEMO-2,A,Demo,EA,buy,1\n"
	cases := []struct {
		name    string
		items   string // "" means no items.csv file
		bom     string
		message string
	}{
		{"missing file", "", bomHeader + "\n", "items.csv: cannot read file (No such file or directory)"},
		{"empty file", " ", bomHeader + "\n", "items.csv: missing column item, rev, description, uom, make_buy, unit_cost"},
		{"missing column", "item,rev,description,uom,make_buy\nDEMO-1,A,Demo,EA,make\n", bomHeader + "\n", "missing column unit_cost"},
		{"bom missing column", good, "parent,child,uom\n", "bom.csv: missing column qty"},
		{"bad unit_cost", itemHeader + "\nDEMO-1,A,Demo,EA,make,-1\n", bomHeader + "\n", "items.csv row 2: unit_cost for DEMO-1 is not a decimal >= 0"},
		{"bad make_buy", itemHeader + "\nDEMO-1,A,Demo,EA,both,1\n", bomHeader + "\n", "items.csv row 2: make_buy for DEMO-1 must be make or buy"},
		{"duplicate item", itemHeader + "\nDEMO-1,A,Demo,EA,make,1\nDEMO-1,A,Demo,EA,make,1\n", bomHeader + "\n", "items.csv row 3: duplicate item DEMO-1"},
		{"empty item", itemHeader + "\n,A,Demo,EA,make,1\n", bomHeader + "\n", "items.csv row 2: empty item"},
		{"not UTF-8", itemHeader + "\nDEMO-1,A,Demo \xff,EA,make,1\n", bomHeader + "\n", "items.csv: cannot parse file"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if c.items != "" {
				writeFile(t, filepath.Join(dir, "items.csv"), c.items)
			}
			writeFile(t, filepath.Join(dir, "bom.csv"), c.bom)
			for _, args := range [][]string{{"check", dir}, {"compare", dir, dir}} {
				code, out, errOut := runCLI(args...)
				if code != 2 || out != "" || !strings.HasPrefix(errOut, "error: ") || !strings.Contains(errOut, c.message) {
					t.Errorf("%v: exit %d, stdout %q, stderr %q", args[0], code, out, errOut)
				}
			}
		})
	}
}

func TestMissingFolder(t *testing.T) {
	code, _, errOut := runCLI("check", filepath.Join(t.TempDir(), "nope"))
	if code != 2 || !strings.Contains(errOut, "cannot read file") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}

func TestUsageErrors(t *testing.T) {
	cases := [][]string{
		{},
		{"merge"},
		{"check"},
		{"check", "samples/rev_a", "extra"},
		{"check", "samples/rev_a", "--format", "csv"},
		{"check", "samples/rev_a", "--wrong"},
		{"compare", "samples/rev_a"},
		{"compare", "samples/rev_a", "samples/rev_b", "--format"},
		{"compare", "samples/rev_a", "samples/rev_b", "--multi=yes"},
		{"explode", "samples/rev_a"},
		{"where-used", "DEMO-3001"},
		{"demo", "extra"},
	}
	for _, args := range cases {
		code, out, errOut := runCLI(args...)
		if code != 2 || out != "" || !strings.Contains(errOut, "error: ") {
			t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
}

func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"compare", "-h"}} {
		code, out, _ := runCLI(args...)
		if code != 0 || !strings.HasPrefix(out, "usage:") {
			t.Errorf("%q: exit %d, stdout %q", args, code, out)
		}
	}
}

func TestCheckExitCodes(t *testing.T) {
	cases := []struct {
		snap string
		want int
	}{
		{"samples/rev_a", 0},
		{"samples/rev_b", 0}, // warnings and info do not count
		{"samples/cycle", 1},
		{"golden/inputs/edge_old", 1},
	}
	for _, c := range cases {
		if code, _, _ := runCLI("check", c.snap); code != c.want {
			t.Errorf("check %s: exit %d, want %d", c.snap, code, c.want)
		}
	}
}

func TestCompareExitCodes(t *testing.T) {
	cases := []struct {
		args []string
		want int
	}{
		{[]string{"compare", "samples/rev_a", "samples/rev_a", "--multi", "--rollup"}, 0},
		{[]string{"compare", "samples/rev_a", "samples/rev_b"}, 1},
		{[]string{"compare", "samples/rev_a", "samples/cycle"}, 1}, // no cycle check without --multi or --rollup
		{[]string{"compare", "samples/rev_a", "samples/cycle", "--multi"}, 2},
		{[]string{"compare", "samples/cycle", "samples/rev_a", "--rollup"}, 2},
		{[]string{"compare", "samples/rev_a", "samples/rev_b", "--top=DEMO-2002", "--format=json"}, 1},
	}
	for _, c := range cases {
		if code, _, errOut := runCLI(c.args...); code != c.want {
			t.Errorf("%q: exit %d, want %d (%s)", c.args, code, c.want, errOut)
		}
	}
}

func TestCompareOutFile(t *testing.T) {
	target := filepath.Join(t.TempDir(), "diff.txt")
	code, out, _ := runCLI("compare", "samples/rev_a", "samples/rev_b", "--top", "DEMO-2002", "--multi", "--out", target)
	if code != 1 || out != "" {
		t.Fatalf("exit %d, stdout %q", code, out)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := os.ReadFile(filepath.Join("golden", "demo_compare_top", "stdout.txt"))
	if normalize(string(data)) != normalize(string(want)) {
		t.Errorf("file text differs from stdout golden:\n%s", data)
	}
}

func TestByteOrderMarkRemoved(t *testing.T) {
	dir := writeSnap(t, nil, nil)
	writeFile(t, filepath.Join(dir, "items.csv"), "\xef\xbb\xbf"+itemHeader+"\n"+itemRow("DEMO-1", "make", "1")+"\n"+itemRow("DEMO-2", "buy", "1")+"\n")
	writeFile(t, filepath.Join(dir, "bom.csv"), "\xef\xbb\xbf"+bomHeader+"\nDEMO-1,DEMO-2,1,EA,10\n")
	snap := mustLoad(t, dir)
	if len(snap.Items) != 2 || len(snap.Lines) != 1 || len(snap.Findings) != 0 {
		t.Errorf("items %d, lines %d, findings %v", len(snap.Items), len(snap.Lines), snap.Findings)
	}
}

func TestDemo(t *testing.T) {
	code, out, errOut := runCLI("demo")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	for _, want := range []string{
		"== roll-up: top DEMO-1000 ==",
		"DEMO-1000  old 59.8100  new 67.7700  delta +7.9600",
		"changes: 12",
		"DEMO-3001 <(6) DEMO-2001 <(1) DEMO-1000",
		"DEMO-1000  10",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("demo output has no %q", want)
		}
	}
}
