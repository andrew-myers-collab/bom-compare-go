package main

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
)

// maxDepth limits the length of a where-used path.
const maxDepth = 50

const (
	white = iota // not visited
	gray         // on the current search path
	black        // done
)

// childrenMap gives the sorted child IDs of each parent.
func childrenMap(s *Snapshot) map[string][]string {
	kids := map[string][]string{}
	for _, key := range s.LineOrder {
		kids[key.Parent] = append(kids[key.Parent], key.Child)
	}
	for _, names := range kids {
		sort.Strings(names)
	}
	return kids
}

// parentsMap gives the sorted parent IDs of each child.
func parentsMap(s *Snapshot) map[string][]string {
	parents := map[string][]string{}
	for _, key := range s.LineOrder {
		parents[key.Child] = append(parents[key.Child], key.Parent)
	}
	for _, names := range parents {
		sort.Strings(names)
	}
	return parents
}

// roots gives the items that are a parent and never a child, sorted.
func roots(s *Snapshot) []string {
	isChild := map[string]bool{}
	for _, key := range s.LineOrder {
		isChild[key.Child] = true
	}
	seen := map[string]bool{}
	out := []string{}
	for _, key := range s.LineOrder {
		if !isChild[key.Parent] && !seen[key.Parent] {
			seen[key.Parent] = true
			out = append(out, key.Parent)
		}
	}
	sort.Strings(out)
	return out
}

// rotate turns a cycle so that it starts at its lowest item ID.
func rotate(cycle []string) []string {
	start := 0
	for i, name := range cycle {
		if name < cycle[start] {
			start = i
		}
	}
	out := make([]string, 0, len(cycle))
	out = append(out, cycle[start:]...)
	return append(out, cycle[:start]...)
}

// findCycles runs an iterative depth-first search with white, gray, and black marks.
// A gray child closes a cycle. The result is sorted and has no duplicates.
func findCycles(nodes []string, kids map[string][]string) [][]string {
	starts := append([]string(nil), nodes...)
	sort.Strings(starts)
	color := map[string]int{}
	found := map[string][]string{}
	for _, start := range starts {
		if color[start] != white {
			continue
		}
		color[start] = gray
		stack := []string{start}
		next := []int{0} // index of the next child to visit, per stack level
		for len(stack) > 0 {
			top := len(stack) - 1
			children := kids[stack[top]]
			if next[top] == len(children) {
				color[stack[top]] = black
				stack, next = stack[:top], next[:top]
				continue
			}
			child := children[next[top]]
			next[top]++
			switch color[child] {
			case white:
				color[child] = gray
				stack = append(stack, child)
				next = append(next, 0)
			case gray:
				at := indexOf(stack, child)
				cycle := rotate(stack[at:])
				found[strings.Join(cycle, "\x00")] = cycle
			}
		}
	}
	cycles := make([][]string, 0, len(found))
	for _, cycle := range found {
		cycles = append(cycles, cycle)
	}
	sort.Slice(cycles, func(i, j int) bool { return lessStrings(cycles[i], cycles[j]) })
	return cycles
}

// lessStrings compares two string lists element by element, as tuples compare.
func lessStrings(a, b []string) bool {
	for i := 0; i < len(a) && i < len(b); i++ {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}
	return len(a) < len(b)
}

func indexOf(list []string, value string) int {
	for i, v := range list {
		if v == value {
			return i
		}
	}
	return -1
}

func cycleText(cycle []string) string {
	return strings.Join(append(append([]string(nil), cycle...), cycle[0]), " > ")
}

func cyclesText(cycles [][]string) string {
	texts := make([]string, len(cycles))
	for i, c := range cycles {
		texts[i] = cycleText(c)
	}
	return strings.Join(texts, "; ")
}

func snapshotCycles(s *Snapshot) [][]string {
	return findCycles(s.ItemOrder, childrenMap(s))
}

// reachable gives the items under top, top included.
func reachable(kids map[string][]string, top string) []string {
	seen := map[string]bool{top: true}
	order := []string{top}
	for i := 0; i < len(order); i++ {
		for _, child := range kids[order[i]] {
			if !seen[child] {
				seen[child] = true
				order = append(order, child)
			}
		}
	}
	return order
}

// topoOrder gives the Kahn order of nodes, ties broken by item ID.
func topoOrder(nodes []string, kids map[string][]string) ([]string, error) {
	indeg := map[string]int{}
	for _, node := range nodes {
		indeg[node] += 0
		for _, child := range kids[node] {
			indeg[child]++
		}
	}
	var ready []string
	for _, node := range nodes {
		if indeg[node] == 0 {
			ready = append(ready, node)
		}
	}
	sort.Strings(ready)
	order := make([]string, 0, len(nodes))
	for len(ready) > 0 {
		node := ready[0]
		ready = ready[1:]
		order = append(order, node)
		for _, child := range kids[node] {
			indeg[child]--
			if indeg[child] == 0 {
				at := sort.SearchStrings(ready, child)
				ready = append(ready, "")
				copy(ready[at+1:], ready[at:])
				ready[at] = child
			}
		}
	}
	if len(order) != len(indeg) {
		return nil, fmt.Errorf("cycle: %s", cyclesText(findCycles(nodes, kids)))
	}
	return order, nil
}

// extendedQty gives the extended quantity of each item under top.
// A shared part sums over all paths.
func extendedQty(s *Snapshot, top string) (map[string]*big.Rat, error) {
	if _, ok := s.Items[top]; !ok {
		return nil, fmt.Errorf("unknown item %s in %s", top, s.Path)
	}
	kids := childrenMap(s)
	order, err := topoOrder(reachable(kids, top), kids)
	if err != nil {
		return nil, err
	}
	ext := map[string]*big.Rat{}
	for _, node := range order {
		ext[node] = ratZero()
	}
	ext[top] = ratOne()
	for _, node := range order {
		for _, child := range kids[node] {
			ext[child] = ratAdd(ext[child], ratMul(ext[node], s.Lines[LineKey{node, child}].Qty))
		}
	}
	return ext, nil
}

// ExplodeRow is one row of the indented BOM.
type ExplodeRow struct {
	Level int
	Item  string
	Qty   *big.Rat // qty per parent
	Ext   *big.Rat // extended qty on this path
}

// compareFind orders lines by find_no: numeric find numbers first in number order,
// then the other texts, then by child ID.
func compareFind(a, b *Line) bool {
	aNum, bNum := allDigits(a.FindNo), allDigits(b.FindNo)
	if aNum != bNum {
		return aNum
	}
	if aNum {
		x, _ := new(big.Int).SetString(a.FindNo, 10)
		y, _ := new(big.Int).SetString(b.FindNo, 10)
		if c := x.Cmp(y); c != 0 {
			return c < 0
		}
	}
	if a.FindNo != b.FindNo {
		return a.FindNo < b.FindNo
	}
	return a.Child < b.Child
}

// explode gives the indented BOM of top in depth-first order.
func explode(s *Snapshot, top string) ([]ExplodeRow, error) {
	if _, err := extendedQty(s, top); err != nil {
		return nil, err // unknown item or cycle
	}
	kids := map[string][]*Line{}
	for _, key := range s.LineOrder {
		kids[key.Parent] = append(kids[key.Parent], s.Lines[key])
	}
	for _, lines := range kids {
		sort.Slice(lines, func(i, j int) bool { return compareFind(lines[i], lines[j]) })
	}
	var rows []ExplodeRow
	var walk func(item string, level int, qty, ext *big.Rat)
	walk = func(item string, level int, qty, ext *big.Rat) {
		rows = append(rows, ExplodeRow{level, item, qty, ext})
		for _, line := range kids[item] {
			walk(line.Child, level+1, line.Qty, ratMul(ext, line.Qty))
		}
	}
	walk(top, 0, ratOne(), ratOne())
	return rows, nil
}

// UsePath is one path from an item up to a root.
type UsePath struct {
	Items []string   // from the item up to the root
	Qtys  []*big.Rat // line qty on each step
	Text  string
}

// WhereUsed is the where-used result of one item.
type WhereUsed struct {
	Item  string
	Paths []UsePath
	Roots []string            // sorted
	Ext   map[string]*big.Rat // root -> extended qty of the item
}

func pathText(items []string, qtys []*big.Rat) string {
	var b strings.Builder
	b.WriteString(items[0])
	for i, qty := range qtys {
		fmt.Fprintf(&b, " <(%s) %s", fmtQty(qty), items[i+1])
	}
	return b.String()
}

// whereUsed lists each path from item up to a root. A cycle edge is skipped.
func whereUsed(s *Snapshot, item string) (*WhereUsed, error) {
	if _, ok := s.Items[item]; !ok {
		return nil, fmt.Errorf("unknown item %s in %s", item, s.Path)
	}
	parents := parentsMap(s)
	var paths []UsePath
	var up func(items []string, qtys []*big.Rat) error
	up = func(items []string, qtys []*big.Rat) error {
		if len(items) > maxDepth {
			return fmt.Errorf("where-used path deeper than %d levels", maxDepth)
		}
		node := items[len(items)-1]
		if len(parents[node]) == 0 {
			if len(items) > 1 {
				paths = append(paths, UsePath{items, qtys, pathText(items, qtys)})
			}
			return nil
		}
		for _, parent := range parents[node] {
			if contains(items, parent) {
				continue
			}
			nextItems := append(append([]string(nil), items...), parent)
			nextQtys := append(append([]*big.Rat(nil), qtys...), s.Lines[LineKey{parent, node}].Qty)
			if err := up(nextItems, nextQtys); err != nil {
				return err
			}
		}
		return nil
	}
	if err := up([]string{item}, nil); err != nil {
		return nil, err
	}
	sort.SliceStable(paths, func(i, j int) bool { return paths[i].Text < paths[j].Text })
	used := &WhereUsed{Item: item, Paths: paths, Roots: []string{}, Ext: map[string]*big.Rat{}}
	for _, path := range paths {
		product := ratOne()
		for _, qty := range path.Qtys {
			product = ratMul(product, qty)
		}
		root := path.Items[len(path.Items)-1]
		if _, ok := used.Ext[root]; !ok {
			used.Roots = append(used.Roots, root)
			used.Ext[root] = ratZero()
		}
		used.Ext[root] = ratAdd(used.Ext[root], product)
	}
	sort.Strings(used.Roots)
	return used, nil
}
