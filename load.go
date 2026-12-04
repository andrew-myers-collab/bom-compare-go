package main

import (
	"bytes"
	"encoding/csv"
	"errors"
	"fmt"
	"io/fs"
	"math/big"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"
)

// Item is one row of items.csv.
type Item struct {
	ID          string
	Rev         string
	Description string
	UOM         string
	MakeBuy     string
	UnitCost    *big.Rat
}

// LineKey identifies a BOM line by parent and child.
type LineKey struct {
	Parent string
	Child  string
}

func (k LineKey) String() string { return k.Parent + " > " + k.Child }

// Line is one BOM line after duplicate lines are summed.
type Line struct {
	Parent string
	Child  string
	Qty    *big.Rat
	UOM    string
	FindNo string
}

// Finding is a structure finding (B codes).
type Finding struct {
	Code     string
	Severity string // error, warning, or info
	Key      string
	Message  string
}

// Snapshot is one snapshot folder. The order slices keep the file order.
type Snapshot struct {
	Path      string
	Items     map[string]*Item
	ItemOrder []string
	Lines     map[LineKey]*Line
	LineOrder []LineKey
	Findings  []Finding
}

var (
	itemColumns = []string{"item", "rev", "description", "uom", "make_buy", "unit_cost"}
	bomColumns  = []string{"parent", "child", "qty", "uom"}
)

// showPath writes a path with forward slashes and without "." parts, as the reports show it.
func showPath(path string) string {
	path = filepath.ToSlash(path)
	var parts []string
	for _, part := range strings.Split(path, "/") {
		if part != "" && part != "." {
			parts = append(parts, part)
		}
	}
	text := strings.Join(parts, "/")
	if strings.HasPrefix(path, "/") {
		text = "/" + text
	}
	if text == "" {
		text = "."
	}
	return text
}

type csvRow struct {
	number int // record number, header = 1
	values map[string]string
}

// readCSV reads a CSV file into trimmed rows keyed by column name.
// Rows with only empty values are skipped.
func readCSV(path string, required []string) ([]csvRow, error) {
	shown := showPath(path)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("%s: cannot read file (%s)", shown, osReason(err))
	}
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%s: cannot parse file (not valid UTF-8)", shown)
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return nil, fmt.Errorf("%s: cannot parse file (%v)", shown, err)
	}
	var header []string
	if len(records) > 0 {
		for _, name := range records[0] {
			header = append(header, strings.TrimSpace(name))
		}
	}
	var missing []string
	for _, column := range required {
		if !contains(header, column) {
			missing = append(missing, column)
		}
	}
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: missing column %s", shown, strings.Join(missing, ", "))
	}
	var rows []csvRow
	for i := 1; i < len(records); i++ {
		values := make(map[string]string, len(header))
		used := false
		for j, name := range header {
			value := ""
			if j < len(records[i]) {
				value = strings.TrimSpace(records[i][j])
			}
			values[name] = value
		}
		for _, value := range values {
			used = used || value != ""
		}
		if used {
			rows = append(rows, csvRow{number: i + 1, values: values})
		}
	}
	return rows, nil
}

func osReason(err error) string {
	if errors.Is(err, fs.ErrNotExist) {
		return "No such file or directory"
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return pathErr.Err.Error()
	}
	return err.Error()
}

func contains(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func loadItems(path string) (map[string]*Item, []string, error) {
	shown := showPath(path)
	rows, err := readCSV(path, itemColumns)
	if err != nil {
		return nil, nil, err
	}
	items := map[string]*Item{}
	var order []string
	for _, row := range rows {
		v := row.values
		name := v["item"]
		if name == "" {
			return nil, nil, fmt.Errorf("%s row %d: empty item", shown, row.number)
		}
		if _, dup := items[name]; dup {
			return nil, nil, fmt.Errorf("%s row %d: duplicate item %s", shown, row.number, name)
		}
		cost := parseDecimal(v["unit_cost"])
		if cost == nil || cost.Sign() < 0 {
			return nil, nil, fmt.Errorf("%s row %d: unit_cost for %s is not a decimal >= 0", shown, row.number, name)
		}
		makeBuy := strings.ToLower(v["make_buy"])
		if makeBuy != "make" && makeBuy != "buy" {
			return nil, nil, fmt.Errorf("%s row %d: make_buy for %s must be make or buy", shown, row.number, name)
		}
		items[name] = &Item{name, v["rev"], v["description"], v["uom"], makeBuy, cost}
		order = append(order, name)
	}
	return items, order, nil
}

// loadSnapshot reads items.csv and bom.csv of a snapshot folder and runs the structure checks.
// The loader reports B021 to B023; checkStructure reports the other B codes.
func loadSnapshot(dir string) (*Snapshot, error) {
	items, order, err := loadItems(filepath.Join(dir, "items.csv"))
	if err != nil {
		return nil, err
	}
	snap := &Snapshot{Path: showPath(dir), Items: items, ItemOrder: order, Lines: map[LineKey]*Line{}}
	bomPath := filepath.Join(dir, "bom.csv")
	rows, err := readCSV(bomPath, bomColumns)
	if err != nil {
		return nil, err
	}
	type entry struct {
		qty    *big.Rat
		uom    string
		findNo string
	}
	groups := map[LineKey][]entry{}
	for _, row := range rows {
		v := row.values
		key := LineKey{v["parent"], v["child"]}
		usable := true
		var absent []string
		for _, name := range []string{key.Parent, key.Child} {
			if _, ok := items[name]; !ok {
				absent = append(absent, name)
			}
		}
		if len(absent) > 0 {
			snap.Findings = append(snap.Findings, Finding{"B021", "error", key.String(),
				fmt.Sprintf("not in items.csv: %s (row %d)", strings.Join(absent, ", "), row.number)})
			usable = false
		}
		qty := parseDecimal(v["qty"])
		if qty == nil || qty.Sign() <= 0 {
			snap.Findings = append(snap.Findings, Finding{"B022", "error", key.String(),
				fmt.Sprintf("qty '%s' is not a decimal above 0 (row %d)", v["qty"], row.number)})
			usable = false
		}
		if usable {
			if _, seen := groups[key]; !seen {
				snap.LineOrder = append(snap.LineOrder, key)
			}
			groups[key] = append(groups[key], entry{qty, v["uom"], v["find_no"]})
		}
	}
	for _, key := range snap.LineOrder {
		entries := groups[key]
		if len(entries) > 1 {
			snap.Findings = append(snap.Findings, Finding{"B023", "warning", key.String(),
				fmt.Sprintf("%d lines with the same parent and child; qty summed", len(entries))})
		}
		total := ratZero()
		var finds []string
		for _, e := range entries {
			total = ratAdd(total, e.qty)
			if e.findNo != "" {
				finds = append(finds, e.findNo)
			}
		}
		snap.Lines[key] = &Line{key.Parent, key.Child, total, entries[0].uom, strings.Join(finds, ";")}
	}
	runChecks(snap)
	return snap, nil
}
