package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	itemHeader = "item,rev,description,uom,make_buy,unit_cost"
	bomHeader  = "parent,child,qty,uom,find_no"
)

// itemRow gives one items.csv row with rev A and uom EA.
func itemRow(name, makeBuy, cost string) string {
	return name + ",A,Demo " + name + ",EA," + makeBuy + "," + cost
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeSnap writes a snapshot folder with the given item rows and BOM line rows.
func writeSnap(t *testing.T, items, lines []string) string {
	t.Helper()
	dir := t.TempDir()
	writeFile(t, filepath.Join(dir, "items.csv"), itemHeader+"\n"+strings.Join(items, "\n")+"\n")
	writeFile(t, filepath.Join(dir, "bom.csv"), bomHeader+"\n"+strings.Join(lines, "\n")+"\n")
	return dir
}

func mustLoad(t *testing.T, dir string) *Snapshot {
	t.Helper()
	snap, err := loadSnapshot(dir)
	if err != nil {
		t.Fatalf("load %s: %v", dir, err)
	}
	return snap
}

func findingCodes(s *Snapshot) []string {
	out := []string{}
	for _, f := range s.Findings {
		out = append(out, f.Code)
	}
	return out
}

func findingsWith(s *Snapshot, code string) []Finding {
	var out []Finding
	for _, f := range s.Findings {
		if f.Code == code {
			out = append(out, f)
		}
	}
	return out
}

func changeLines(changes []Change) []string {
	out := []string{}
	for _, c := range changes {
		out = append(out, changeLine(c))
	}
	return out
}

// runCLI runs one command and gives the exit code, stdout, and stderr.
func runCLI(args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	code := run(args, &out, &errOut)
	return code, out.String(), errOut.String()
}

func normalize(text string) string {
	return strings.ReplaceAll(text, "\r\n", "\n")
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
