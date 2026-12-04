package main

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
)

func TestParseDecimal(t *testing.T) {
	cases := []struct {
		text string
		want string // big.Rat text, or "" for invalid
	}{
		{"4", "4/1"},
		{"-0.25", "-1/4"},
		{".5", "1/2"},
		{"1.", "1/1"},
		{"+2", "2/1"},
		{"1e3", "1000/1"},
		{"1E-2", "1/100"},
		{"0.0800", "2/25"},
		{"", ""},
		{"abc", ""},
		{"1_000", ""},
		{"NaN", ""},
		{"Infinity", ""},
		{"0x10", ""},
		{"1e", ""},
		{"1.2.3", ""},
		{"--1", ""},
		{"1e+-2", ""},
		{"1/2", ""},
		{".", ""},
	}
	for _, c := range cases {
		got := parseDecimal(c.text)
		switch {
		case c.want == "" && got != nil:
			t.Errorf("parseDecimal(%q) = %s, want invalid", c.text, got)
		case c.want != "" && (got == nil || got.String() != c.want):
			t.Errorf("parseDecimal(%q) = %v, want %s", c.text, got, c.want)
		}
	}
}

func rat(text string) *big.Rat {
	r, ok := new(big.Rat).SetString(text)
	if !ok {
		panic(text)
	}
	return r
}

func TestFmtCost(t *testing.T) {
	cases := []struct{ in, want string }{
		{"59.81", "59.8100"},
		{"1.23456", "1.2346"},
		{"0.00005", "0.0001"},
		{"0.00004999", "0.0000"},
		{"-0.00005", "-0.0001"},
		{"-0.00004", "0.0000"},
		{"0", "0.0000"},
		{"1234567.5", "1234567.5000"},
	}
	for _, c := range cases {
		if got := fmtCost(rat(c.in)); got != c.want {
			t.Errorf("fmtCost(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestFmtQty(t *testing.T) {
	cases := []struct{ in, want string }{
		{"4", "4"},
		{"2.50", "2.5"},
		{"0.0000005", "0.000001"},
		{"0.0000004", "0"},
		{"-0.0000004", "0"},
		{"-2", "-2"},
		{"100", "100"},
		{"1/3", "0.333333"},
		{"2/3", "0.666667"},
	}
	for _, c := range cases {
		if got := fmtQty(rat(c.in)); got != c.want {
			t.Errorf("fmtQty(%s) = %s, want %s", c.in, got, c.want)
		}
	}
}

func TestFmtSigned(t *testing.T) {
	cases := []struct{ got, want string }{
		{fmtSignedCost(rat("0")), "+0.0000"},
		{fmtSignedCost(rat("-1.5")), "-1.5000"},
		{fmtSignedCost(rat("7.96")), "+7.9600"},
		{fmtSignedQty(rat("2")), "+2"},
		{fmtSignedQty(rat("-2")), "-2"},
	}
	for _, c := range cases {
		if c.got != c.want {
			t.Errorf("got %s, want %s", c.got, c.want)
		}
	}
}

func TestRuleB020Cycle(t *testing.T) {
	cases := []struct {
		name  string
		lines []string
		want  []string // B020 keys
	}{
		{"tree", []string{"DEMO-A,DEMO-M,1,EA,", "DEMO-M,DEMO-Z,1,EA,"}, nil},
		{"self line", []string{"DEMO-A,DEMO-M,1,EA,", "DEMO-M,DEMO-M,1,EA,"}, []string{"DEMO-M > DEMO-M"}},
		{"rotated to lowest ID", []string{"DEMO-M,DEMO-Z,1,EA,", "DEMO-Z,DEMO-A,1,EA,", "DEMO-A,DEMO-M,1,EA,"},
			[]string{"DEMO-A > DEMO-M > DEMO-Z > DEMO-A"}},
		{"two cycles sorted", []string{"DEMO-Z,DEMO-Z,1,EA,", "DEMO-A,DEMO-M,1,EA,", "DEMO-M,DEMO-A,1,EA,"},
			[]string{"DEMO-A > DEMO-M > DEMO-A", "DEMO-Z > DEMO-Z"}},
	}
	items := []string{itemRow("DEMO-A", "make", "1"), itemRow("DEMO-M", "make", "1"), itemRow("DEMO-Z", "make", "1")}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap := mustLoad(t, writeSnap(t, items, c.lines))
			var keys []string
			for _, f := range findingsWith(snap, "B020") {
				keys = append(keys, f.Key)
				if f.Severity != "error" || f.Message != "cycle" {
					t.Errorf("finding %+v", f)
				}
			}
			if !equalStrings(keys, c.want) {
				t.Errorf("B020 keys %v, want %v", keys, c.want)
			}
		})
	}
}

func TestRuleB021UnknownItem(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1,EA,", "DEMO-1,DEMO-9,1,EA,", "DEMO-8,DEMO-9,1,EA,"}))
	got := findingsWith(snap, "B021")
	if len(got) != 2 {
		t.Fatalf("B021 findings %+v", got)
	}
	if got[0].Key != "DEMO-1 > DEMO-9" || got[0].Message != "not in items.csv: DEMO-9 (row 3)" {
		t.Errorf("first B021 %+v", got[0])
	}
	if got[1].Message != "not in items.csv: DEMO-8, DEMO-9 (row 4)" {
		t.Errorf("second B021 %+v", got[1])
	}
	if len(snap.Lines) != 1 {
		t.Errorf("dropped lines kept: %d lines", len(snap.Lines))
	}
}

func TestRuleB022BadQty(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1")}
	cases := []struct {
		qty   string
		fires bool
	}{
		{"1", false}, {"0.001", false}, {"2e0", false},
		{"0", true}, {"-1", true}, {"abc", true}, {"", true}, {"1_0", true}, {"NaN", true},
	}
	for _, c := range cases {
		snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2," + c.qty + ",EA,"}))
		got := findingsWith(snap, "B022")
		if (len(got) == 1) != c.fires {
			t.Errorf("qty %q: B022 %+v, want fires=%v", c.qty, got, c.fires)
			continue
		}
		if c.fires && got[0].Message != "qty '"+c.qty+"' is not a decimal above 0 (row 2)" {
			t.Errorf("qty %q: message %q", c.qty, got[0].Message)
		}
	}
}

func TestRuleB023DuplicateLines(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,2,EA,10", "DEMO-1,DEMO-2,1.5,BX,", "DEMO-1,DEMO-2,1,EA,30"}))
	got := findingsWith(snap, "B023")
	if len(got) != 1 || got[0].Message != "3 lines with the same parent and child; qty summed" || got[0].Severity != "warning" {
		t.Fatalf("B023 %+v", got)
	}
	line := snap.Lines[LineKey{"DEMO-1", "DEMO-2"}]
	if line.Qty.Cmp(rat("4.5")) != 0 || line.FindNo != "10;30" || line.UOM != "EA" {
		t.Errorf("summed line %+v qty %s", line, line.Qty)
	}
	single := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,2,EA,10"}))
	if len(findingsWith(single, "B023")) != 0 {
		t.Error("B023 fires on a single line")
	}
}

func TestRuleB024LineUOM(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1"), itemRow("DEMO-3", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1,FT,", "DEMO-1,DEMO-3,1,EA,"}))
	got := findingsWith(snap, "B024")
	if len(got) != 1 || got[0].Key != "DEMO-1 > DEMO-2" || got[0].Message != "line uom FT differs from item uom EA" {
		t.Errorf("B024 %+v", got)
	}
}

func TestRuleB025B026MakeBuy(t *testing.T) {
	cases := []struct {
		name  string
		items []string
		want  []string
	}{
		{"make with kids, buy without", []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1")}, []string{}},
		{"make without kids", []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "MAKE", "1")}, []string{"B025"}},
		{"buy with kids", []string{itemRow("DEMO-1", "Buy", "1"), itemRow("DEMO-2", "buy", "1")}, []string{"B026"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			snap := mustLoad(t, writeSnap(t, c.items, []string{"DEMO-1,DEMO-2,1,EA,"}))
			if got := findingCodes(snap); !equalStrings(got, c.want) {
				t.Errorf("codes %v, want %v", got, c.want)
			}
		})
	}
}

func TestRuleB027ItemNotOnLine(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1"), itemRow("DEMO-3", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1,EA,"}))
	got := findingsWith(snap, "B027")
	if len(got) != 1 || got[0].Key != "DEMO-3" || got[0].Severity != "info" {
		t.Errorf("B027 %+v", got)
	}
}

func TestFindingsSortedByCodeAndKey(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1"), itemRow("DEMO-0", "make", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-2,DEMO-1,1,EA,", "DEMO-1,DEMO-2,0,EA,", "DEMO-1,DEMO-X,1,EA,"}))
	var got []string
	for _, f := range snap.Findings {
		got = append(got, f.Code+" "+f.Key)
	}
	want := []string{"B021 DEMO-1 > DEMO-X", "B022 DEMO-1 > DEMO-2", "B025 DEMO-0", "B025 DEMO-1", "B026 DEMO-2", "B027 DEMO-0"}
	if !equalStrings(got, want) {
		t.Errorf("order\n got %v\nwant %v", got, want)
	}
}

func TestLineChanges(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "buy", "1"), itemRow("DEMO-3", "buy", "1"), itemRow("DEMO-4", "buy", "1")}
	before := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1,EA,10", "DEMO-1,DEMO-3,2,EA,", "DEMO-1,DEMO-4,1,EA,"}))
	after := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1.000,BX,20", "DEMO-1,DEMO-3,2.5,EA,5", "DEMO-4,DEMO-2,1,EA,"}))
	want := []string{
		"C001 line  DEMO-4 > DEMO-2  added qty 1",
		"C002 line  DEMO-1 > DEMO-4  removed qty 1",
		"C003 line  DEMO-1 > DEMO-3  qty 2 -> 2.5",
		"C004 line  DEMO-1 > DEMO-2  uom EA -> BX",
		"C005 line  DEMO-1 > DEMO-2  find_no 10 -> 20",
		"C005 line  DEMO-1 > DEMO-3  find_no (none) -> 5",
	}
	if got := changeLines(singleLevel(before, after)); !equalStrings(got, want) {
		t.Errorf("changes\n got %q\nwant %q", got, want)
	}
}

func TestItemChanges(t *testing.T) {
	head := []string{"DEMO-1,A,Demo top,EA,make,1"}
	before := mustLoad(t, writeSnap(t, append(head, "DEMO-2,A,Demo part,EA,buy,0.5", "DEMO-9,A,Demo spare,EA,buy,1"),
		[]string{"DEMO-1,DEMO-2,1,EA,"}))
	after := mustLoad(t, writeSnap(t, append(head, "DEMO-2,B,Demo part v2,FT,make,0.50005", "DEMO-9,Z,Demo spare,EA,buy,1"),
		[]string{"DEMO-1,DEMO-2,1,FT,"}))
	want := []string{
		"C004 line  DEMO-1 > DEMO-2  uom EA -> FT",
		"C010 item  DEMO-2  rev A -> B",
		"C011 item  DEMO-2  description Demo part -> Demo part v2",
		"C012 item  DEMO-2  unit_cost 0.5000 -> 0.5001",
		"C013 item  DEMO-2  make_buy buy -> make",
		"C014 item  DEMO-2  uom EA -> FT",
	}
	if got := changeLines(singleLevel(before, after)); !equalStrings(got, want) {
		t.Errorf("changes\n got %q\nwant %q", got, want)
	}
	// A unit_cost written another way is the same value.
	same := mustLoad(t, writeSnap(t, append(head, "DEMO-2,A,Demo part,EA,buy,0.5000", "DEMO-9,A,Demo spare,EA,buy,1"),
		[]string{"DEMO-1,DEMO-2,1,EA,"}))
	if got := singleLevel(before, same); len(got) != 0 {
		t.Errorf("no change expected, got %q", changeLines(got))
	}
}

func TestMultiChanges(t *testing.T) {
	items := []string{itemRow("DEMO-T", "make", "1"), itemRow("DEMO-A", "make", "1"), itemRow("DEMO-S", "buy", "1"), itemRow("DEMO-X", "buy", "1")}
	before := mustLoad(t, writeSnap(t, items, []string{"DEMO-T,DEMO-A,2,EA,", "DEMO-A,DEMO-S,4,EA,", "DEMO-T,DEMO-X,1,EA,"}))
	after := mustLoad(t, writeSnap(t, items, []string{"DEMO-T,DEMO-A,3,EA,", "DEMO-A,DEMO-S,4,EA,", "DEMO-T,DEMO-S,1,EA,"}))
	changes, err := multiChanges(before, after, "DEMO-T")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"M002 multi  DEMO-T / DEMO-X  removed ext_qty 1",
		"M003 multi  DEMO-T / DEMO-A  ext_qty 2 -> 3  delta +1",
		"M003 multi  DEMO-T / DEMO-S  ext_qty 8 -> 13  delta +5",
	}
	if got := changeLines(changes); !equalStrings(got, want) {
		t.Errorf("multi\n got %q\nwant %q", got, want)
	}
	added, err := multiChanges(before, after, "DEMO-NEW")
	if err != nil || len(added) != 0 {
		t.Errorf("unknown top in both: %v %v", added, err)
	}
}

// workedExample is the 3-level example of the original README.
func workedExample(t *testing.T) *Snapshot {
	items := []string{itemRow("T", "make", "5"), itemRow("A", "make", "2"), itemRow("B", "make", "1"), itemRow("S", "buy", "0.5")}
	return mustLoad(t, writeSnap(t, items, []string{"T,A,2,EA,", "T,B,3,EA,", "A,S,4,EA,", "B,S,5,EA,"}))
}

func TestExtendedQtyWorkedExample(t *testing.T) {
	snap := workedExample(t)
	ext, err := extendedQty(snap, "T")
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"T": "1", "A": "2", "B": "3", "S": "23"} {
		if ext[name].Cmp(rat(want)) != 0 {
			t.Errorf("ext[%s] = %s, want %s", name, ext[name], want)
		}
	}
	if cost := structureCost(snap, ext); cost.Cmp(rat("23.5")) != 0 {
		t.Errorf("cost = %s, want 23.5", cost.FloatString(4))
	}
}

func TestRollupAttribution(t *testing.T) {
	before, after := mustLoad(t, "samples/rev_a"), mustLoad(t, "samples/rev_b")
	roll, err := rollup(before, after, "DEMO-1000")
	if err != nil {
		t.Fatal(err)
	}
	if fmtCost(roll.OldCost) != "59.8100" || fmtCost(roll.NewCost) != "67.7700" || roll.Delta().Cmp(rat("7.96")) != 0 {
		t.Errorf("costs %s %s", roll.OldCost.FloatString(4), roll.NewCost.FloatString(4))
	}
	sum := ratZero()
	var order []string
	for _, row := range roll.Rows {
		sum = ratAdd(sum, row.Total())
		order = append(order, row.Item+" "+fmtSignedCost(row.Total()))
	}
	if sum.Cmp(roll.Delta()) != 0 {
		t.Errorf("sum of effects %s differs from delta %s", sum, roll.Delta())
	}
	want := []string{"DEMO-3007 +7.2000", "DEMO-3004 -1.5000", "DEMO-3006 +1.5000", "DEMO-3009 +0.6000", "DEMO-3001 +0.1600"}
	if !equalStrings(order, want) {
		t.Errorf("rows %v, want %v", order, want)
	}
}

func TestRoots(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "make", "1"), itemRow("DEMO-3", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-2,DEMO-3,1,EA,", "DEMO-1,DEMO-3,1,EA,"}))
	if got := roots(snap); !equalStrings(got, []string{"DEMO-1", "DEMO-2"}) {
		t.Errorf("roots %v", got)
	}
}

func TestExplodeFindOrder(t *testing.T) {
	items := []string{itemRow("T", "make", "1"), itemRow("V", "buy", "1"), itemRow("W", "buy", "1"),
		itemRow("X", "buy", "1"), itemRow("Y", "buy", "1"), itemRow("Z", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"T,X,1,EA,10", "T,Y,2,EA,9", "T,Z,1,EA,A1", "T,W,1,EA,", "T,V,1,EA,9"}))
	rows, err := explode(snap, "T")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.Item)
	}
	if want := []string{"T", "V", "Y", "X", "W", "Z"}; !equalStrings(got, want) {
		t.Errorf("order %v, want %v", got, want)
	}
}

func chainSnap(t *testing.T, n int) *Snapshot {
	var items, lines []string
	name := func(i int) string { return fmt.Sprintf("DEMO-%03d", i) }
	for i := 0; i < n; i++ {
		items = append(items, itemRow(name(i), "make", "1"))
		if i > 0 {
			lines = append(lines, name(i-1)+","+name(i)+",1,EA,")
		}
	}
	return mustLoad(t, writeSnap(t, items, lines))
}

func TestWhereUsedDepthLimit(t *testing.T) {
	if _, err := whereUsed(chainSnap(t, 50), "DEMO-049"); err != nil {
		t.Errorf("50 levels: %v", err)
	}
	_, err := whereUsed(chainSnap(t, 51), "DEMO-050")
	if err == nil || err.Error() != "where-used path deeper than 50 levels" {
		t.Errorf("51 levels: %v", err)
	}
}

func TestWhereUsedSkipsCycleEdge(t *testing.T) {
	items := []string{itemRow("DEMO-1", "make", "1"), itemRow("DEMO-2", "make", "1"), itemRow("DEMO-3", "buy", "1")}
	snap := mustLoad(t, writeSnap(t, items, []string{"DEMO-1,DEMO-2,1,EA,", "DEMO-2,DEMO-1,1,EA,", "DEMO-2,DEMO-3,2,EA,"}))
	used, err := whereUsed(snap, "DEMO-3")
	if err != nil {
		t.Fatal(err)
	}
	if len(used.Paths) != 0 {
		t.Errorf("paths %+v", used.Paths)
	}
	if _, err := whereUsed(snap, "DEMO-404"); err == nil || !strings.Contains(err.Error(), "unknown item DEMO-404") {
		t.Errorf("unknown item: %v", err)
	}
}

func TestShowPath(t *testing.T) {
	cases := []struct{ in, want string }{
		{"samples/rev_a", "samples/rev_a"},
		{"samples/rev_a/", "samples/rev_a"},
		{"./samples//rev_a", "samples/rev_a"},
		{".", "."},
		{"/data/x", "/data/x"},
	}
	for _, c := range cases {
		if got := showPath(c.in); got != c.want {
			t.Errorf("showPath(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestJSONEscapesNonASCII(t *testing.T) {
	got := jsonText(map[string]string{"a": "café – <&> \U0001F600"})
	want := "{\n  \"a\": \"caf\\u00e9 \\u2013 <&> \\ud83d\\ude00\"\n}\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestCSVQuoting(t *testing.T) {
	got := csvText([][]string{{"a", "b,c", `say "hi"`, "", " lead"}})
	want := "a,\"b,c\",\"say \"\"hi\"\"\",, lead\n"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
