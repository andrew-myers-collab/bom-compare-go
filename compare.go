package main

import (
	"fmt"
	"math/big"
	"sort"
)

// checkStructure gives the findings B020 and B024 to B027 of a snapshot.
func checkStructure(s *Snapshot) []Finding {
	var findings []Finding
	kids := childrenMap(s)
	for _, cycle := range findCycles(s.ItemOrder, kids) {
		findings = append(findings, Finding{"B020", "error", cycleText(cycle), "cycle"})
	}
	onLine := map[string]bool{}
	for _, key := range s.LineOrder {
		onLine[key.Parent], onLine[key.Child] = true, true
		line, item := s.Lines[key], s.Items[key.Child]
		if line.UOM != item.UOM {
			findings = append(findings, Finding{"B024", "warning", key.String(),
				fmt.Sprintf("line uom %s differs from item uom %s", line.UOM, item.UOM)})
		}
	}
	for _, name := range s.ItemOrder {
		_, hasKids := kids[name]
		switch item := s.Items[name]; {
		case item.MakeBuy == "make" && !hasKids:
			findings = append(findings, Finding{"B025", "warning", name, "make item has no child lines"})
		case item.MakeBuy == "buy" && hasKids:
			findings = append(findings, Finding{"B026", "warning", name, "buy item has child lines"})
		}
		if !onLine[name] {
			findings = append(findings, Finding{"B027", "info", name, "item is on no BOM line"})
		}
	}
	return findings
}

// runChecks adds the structure findings to the snapshot and sorts all findings by code and key.
func runChecks(s *Snapshot) {
	s.Findings = append(s.Findings, checkStructure(s)...)
	sort.SliceStable(s.Findings, func(i, j int) bool {
		a, b := s.Findings[i], s.Findings[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return a.Key < b.Key
	})
}

func hasError(s *Snapshot) bool {
	for _, f := range s.Findings {
		if f.Severity == "error" {
			return true
		}
	}
	return false
}

// Change is one difference. Old and New are nil, a string, or a *big.Rat.
type Change struct {
	Code  string
	Kind  string // line, item, or multi
	Key   []string
	Field string
	Old   any
	New   any
}

func sortChanges(changes []Change) {
	sort.SliceStable(changes, func(i, j int) bool {
		a, b := changes[i], changes[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		return lessStrings(a.Key, b.Key)
	})
}

// itemFields lists the item codes C010 to C014 and how to read each field.
var itemFields = []struct {
	code  string
	field string
	get   func(*Item) any
}{
	{"C010", "rev", func(i *Item) any { return i.Rev }},
	{"C011", "description", func(i *Item) any { return i.Description }},
	{"C012", "unit_cost", func(i *Item) any { return i.UnitCost }},
	{"C013", "make_buy", func(i *Item) any { return i.MakeBuy }},
	{"C014", "uom", func(i *Item) any { return i.UOM }},
}

func sameValue(a, b any) bool {
	if x, ok := a.(*big.Rat); ok {
		return x.Cmp(b.(*big.Rat)) == 0
	}
	return a == b
}

// singleLevel gives the line changes C001 to C005 and the item changes C010 to C014.
func singleLevel(before, after *Snapshot) []Change {
	var changes []Change
	keys := map[LineKey]bool{}
	names := map[string]bool{}
	for _, s := range []*Snapshot{before, after} {
		for _, key := range s.LineOrder {
			keys[key] = true
			names[key.Parent], names[key.Child] = true, true
		}
	}
	sortedKeys := make([]LineKey, 0, len(keys))
	for key := range keys {
		sortedKeys = append(sortedKeys, key)
	}
	sort.Slice(sortedKeys, func(i, j int) bool {
		a, b := sortedKeys[i], sortedKeys[j]
		if a.Parent != b.Parent {
			return a.Parent < b.Parent
		}
		return a.Child < b.Child
	})
	for _, key := range sortedKeys {
		a, b := before.Lines[key], after.Lines[key]
		k := []string{key.Parent, key.Child}
		switch {
		case a == nil:
			changes = append(changes, Change{"C001", "line", k, "qty", nil, b.Qty})
		case b == nil:
			changes = append(changes, Change{"C002", "line", k, "qty", a.Qty, nil})
		default:
			if a.Qty.Cmp(b.Qty) != 0 {
				changes = append(changes, Change{"C003", "line", k, "qty", a.Qty, b.Qty})
			}
			if a.UOM != b.UOM {
				changes = append(changes, Change{"C004", "line", k, "uom", a.UOM, b.UOM})
			}
			if a.FindNo != b.FindNo {
				changes = append(changes, Change{"C005", "line", k, "find_no", a.FindNo, b.FindNo})
			}
		}
	}
	for _, name := range sortedNames(names) {
		a, b := before.Items[name], after.Items[name]
		if a == nil || b == nil {
			continue
		}
		for _, f := range itemFields {
			if x, y := f.get(a), f.get(b); !sameValue(x, y) {
				changes = append(changes, Change{f.code, "item", []string{name}, f.field, x, y})
			}
		}
	}
	sortChanges(changes)
	return changes
}

func sortedNames(set map[string]bool) []string {
	out := make([]string, 0, len(set))
	for name := range set {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// structureExt gives the extended quantities under top, or an empty map when top
// is not in the snapshot.
func structureExt(s *Snapshot, top string) (map[string]*big.Rat, error) {
	if _, ok := s.Items[top]; !ok {
		return map[string]*big.Rat{}, nil
	}
	return extendedQty(s, top)
}

func bothExt(before, after *Snapshot, top string) (map[string]*big.Rat, map[string]*big.Rat, []string, error) {
	a, err := structureExt(before, top)
	if err != nil {
		return nil, nil, nil, err
	}
	b, err := structureExt(after, top)
	if err != nil {
		return nil, nil, nil, err
	}
	names := map[string]bool{}
	for name := range a {
		names[name] = true
	}
	for name := range b {
		names[name] = true
	}
	return a, b, sortedNames(names), nil
}

// multiChanges gives the multi-level changes M001 to M003 under top.
func multiChanges(before, after *Snapshot, top string) ([]Change, error) {
	a, b, names, err := bothExt(before, after, top)
	if err != nil {
		return nil, err
	}
	changes := []Change{}
	for _, name := range names {
		key := []string{top, name}
		x, inOld := a[name]
		y, inNew := b[name]
		switch {
		case !inOld:
			changes = append(changes, Change{"M001", "multi", key, "ext_qty", nil, y})
		case !inNew:
			changes = append(changes, Change{"M002", "multi", key, "ext_qty", x, nil})
		case x.Cmp(y) != 0:
			changes = append(changes, Change{"M003", "multi", key, "ext_qty", x, y})
		}
	}
	sortChanges(changes)
	return changes, nil
}

// Attribution splits the cost change of one item into a quantity and a price effect.
type Attribution struct {
	Item        string
	QtyEffect   *big.Rat
	PriceEffect *big.Rat
}

func (a Attribution) Total() *big.Rat { return ratAdd(a.QtyEffect, a.PriceEffect) }

// Rollup is the cost roll-up of one top item in both snapshots.
type Rollup struct {
	Top     string
	OldCost *big.Rat
	NewCost *big.Rat
	Rows    []Attribution
}

func (r Rollup) Delta() *big.Rat { return ratSub(r.NewCost, r.OldCost) }

func structureCost(s *Snapshot, ext map[string]*big.Rat) *big.Rat {
	total := ratZero()
	for name, qty := range ext {
		total = ratAdd(total, ratMul(qty, s.Items[name].UnitCost))
	}
	return total
}

// rollup compares the cost of top in both snapshots. Each row has
// qty_effect = (ext_new - ext_old) * cost_old and price_effect = ext_new * (cost_new - cost_old).
func rollup(before, after *Snapshot, top string) (Rollup, error) {
	a, b, names, err := bothExt(before, after, top)
	if err != nil {
		return Rollup{}, err
	}
	rows := []Attribution{}
	for _, name := range names {
		extOld, extNew, costOld, costNew := ratZero(), ratZero(), ratZero(), ratZero()
		if q, ok := a[name]; ok {
			extOld, costOld = q, before.Items[name].UnitCost
		}
		if q, ok := b[name]; ok {
			extNew, costNew = q, after.Items[name].UnitCost
		}
		qtyEffect := ratMul(ratSub(extNew, extOld), costOld)
		priceEffect := ratMul(extNew, ratSub(costNew, costOld))
		if qtyEffect.Sign() != 0 || priceEffect.Sign() != 0 {
			rows = append(rows, Attribution{name, qtyEffect, priceEffect})
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		x := new(big.Rat).Abs(rows[i].Total())
		y := new(big.Rat).Abs(rows[j].Total())
		if c := x.Cmp(y); c != 0 {
			return c > 0
		}
		return rows[i].Item < rows[j].Item
	})
	return Rollup{top, structureCost(before, a), structureCost(after, b), rows}, nil
}

// CompareResult holds everything that a compare report shows.
type CompareResult struct {
	Old, New *Snapshot
	Tops     []string
	Single   []Change
	Multi    map[string][]Change
	Rollups  []Rollup
}

func (r *CompareResult) ChangeCount() int {
	n := len(r.Single)
	for _, changes := range r.Multi {
		n += len(changes)
	}
	return n
}
