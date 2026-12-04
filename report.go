package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// ---- shared helpers ----

func keyText(c Change) string {
	switch c.Kind {
	case "line":
		return strings.Join(c.Key, " > ")
	case "multi":
		return strings.Join(c.Key, " / ")
	}
	return c.Key[0]
}

// fmtValue prints a change value. A nil value gives ok = false.
func fmtValue(field string, value any) (text string, ok bool) {
	switch v := value.(type) {
	case nil:
		return "", false
	case string:
		return v, true
	case *big.Rat:
		if field == "unit_cost" {
			return fmtCost(v), true
		}
		return fmtQty(v), true
	}
	panic(fmt.Sprintf("unexpected value %T", value))
}

func orNone(text string) string {
	if text == "" {
		return "(none)"
	}
	return text
}

func changeLine(c Change) string {
	old, hasOld := fmtValue(c.Field, c.Old)
	new, hasNew := fmtValue(c.Field, c.New)
	var detail string
	switch {
	case !hasOld:
		detail = fmt.Sprintf("added %s %s", c.Field, new)
	case !hasNew:
		detail = fmt.Sprintf("removed %s %s", c.Field, old)
	default:
		detail = fmt.Sprintf("%s %s -> %s", c.Field, orNone(old), orNone(new))
		if c.Code == "M003" {
			detail += "  delta " + fmtSignedQty(ratSub(c.New.(*big.Rat), c.Old.(*big.Rat)))
		}
	}
	return fmt.Sprintf("%s %s  %s  %s", c.Code, c.Kind, keyText(c), detail)
}

func findingLine(f Finding) string {
	return fmt.Sprintf("%s %s %s  %s", f.Code, padRight(f.Severity, 7), f.Key, f.Message)
}

func padRight(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return s + strings.Repeat(" ", width-n)
	}
	return s
}

func padLeft(s string, width int) string {
	if n := utf8.RuneCountInString(s); n < width {
		return strings.Repeat(" ", width-n) + s
	}
	return s
}

func columnWidths(rows [][]string) []int {
	widths := make([]int, len(rows[0]))
	for _, row := range rows {
		for i, cell := range row {
			if n := utf8.RuneCountInString(cell); n > widths[i] {
				widths[i] = n
			}
		}
	}
	return widths
}

// csvText writes rows as CSV with LF line ends. A field is quoted only when it holds
// a comma, a quote, or a line break.
func csvText(rows [][]string) string {
	var b strings.Builder
	for _, row := range rows {
		for i, field := range row {
			if i > 0 {
				b.WriteByte(',')
			}
			if strings.ContainsAny(field, ",\"\r\n") {
				field = `"` + strings.ReplaceAll(field, `"`, `""`) + `"`
			}
			b.WriteString(field)
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// jsonText writes v with an indent of 2 and escapes each non-ASCII character as \uXXXX.
func jsonText(v any) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		panic(err)
	}
	var b strings.Builder
	for _, r := range buf.String() {
		switch {
		case r < 0x7f:
			b.WriteRune(r)
		case r < 0x10000:
			fmt.Fprintf(&b, `\u%04x`, r)
		default:
			hi, lo := utf16.EncodeRune(r)
			fmt.Fprintf(&b, `\u%04x\u%04x`, hi, lo)
		}
	}
	return b.String()
}

type findingJSON struct {
	Code     string `json:"code"`
	Severity string `json:"severity"`
	Key      string `json:"key"`
	Message  string `json:"message"`
}

type changeJSON struct {
	Code  string  `json:"code"`
	Kind  string  `json:"kind"`
	Key   string  `json:"key"`
	Field string  `json:"field"`
	Old   *string `json:"old"`
	New   *string `json:"new"`
}

func findingsJSON(findings []Finding) []findingJSON {
	out := make([]findingJSON, 0, len(findings))
	for _, f := range findings {
		out = append(out, findingJSON{f.Code, f.Severity, f.Key, f.Message})
	}
	return out
}

func valuePtr(field string, value any) *string {
	if text, ok := fmtValue(field, value); ok {
		return &text
	}
	return nil
}

func changesJSON(changes []Change) []changeJSON {
	out := make([]changeJSON, 0, len(changes))
	for _, c := range changes {
		out = append(out, changeJSON{c.Code, c.Kind, keyText(c), c.Field,
			valuePtr(c.Field, c.Old), valuePtr(c.Field, c.New)})
	}
	return out
}

// changeRow gives code, kind, key, field, old, new; a missing value is empty.
func changeRow(c Change) []string {
	old, _ := fmtValue(c.Field, c.Old)
	new, _ := fmtValue(c.Field, c.New)
	return []string{c.Code, c.Kind, keyText(c), c.Field, old, new}
}

// ---- check ----

func renderCheck(s *Snapshot, format string) string {
	if format == "json" {
		return jsonText(struct {
			Snapshot string        `json:"snapshot"`
			Findings []findingJSON `json:"findings"`
		}{s.Path, findingsJSON(s.Findings)})
	}
	if len(s.Findings) == 0 {
		return "no findings\n"
	}
	var b strings.Builder
	for _, f := range s.Findings {
		b.WriteString(findingLine(f) + "\n")
	}
	return b.String()
}

// ---- compare ----

func renderCompare(r *CompareResult, format string, multi, roll bool) string {
	switch format {
	case "csv":
		return compareCSV(r, multi, roll)
	case "json":
		return compareJSON(r, multi, roll)
	case "md":
		return compareMD(r, multi, roll)
	}
	return compareText(r, multi, roll)
}

func attrRows(roll Rollup) [][]string {
	rows := [][]string{}
	for _, a := range roll.Rows {
		rows = append(rows, []string{a.Item, fmtSignedCost(a.QtyEffect),
			fmtSignedCost(a.PriceEffect), fmtSignedCost(a.Total())})
	}
	return rows
}

var attrHead = []string{"item", "qty_effect", "price_effect", "total"}

func rollupLine(roll Rollup) string {
	return fmt.Sprintf("%s  old %s  new %s  delta %s", roll.Top, fmtCost(roll.OldCost),
		fmtCost(roll.NewCost), fmtSignedCost(roll.Delta()))
}

func sumEffects(roll Rollup) (qty, price *big.Rat) {
	qty, price = ratZero(), ratZero()
	for _, a := range roll.Rows {
		qty, price = ratAdd(qty, a.QtyEffect), ratAdd(price, a.PriceEffect)
	}
	return qty, price
}

func compareText(r *CompareResult, multi, roll bool) string {
	var out []string
	for _, s := range []*Snapshot{r.Old, r.New} {
		out = append(out, fmt.Sprintf("== structure findings: %s ==", s.Path))
		for _, f := range s.Findings {
			out = append(out, findingLine(f))
		}
		if len(s.Findings) == 0 {
			out = append(out, "(none)")
		}
	}
	section := func(title string, changes []Change) {
		out = append(out, title)
		for _, c := range changes {
			out = append(out, changeLine(c))
		}
		if len(changes) == 0 {
			out = append(out, "(none)")
		}
	}
	section("== single-level changes ==", r.Single)
	if multi {
		for _, top := range r.Tops {
			section(fmt.Sprintf("== multi-level changes: top %s ==", top), r.Multi[top])
		}
	}
	if roll {
		for _, rl := range r.Rollups {
			out = append(out, fmt.Sprintf("== roll-up: top %s ==", rl.Top), rollupLine(rl))
			body := attrRows(rl)
			if len(body) == 0 {
				out = append(out, "(no cost effect)")
				continue
			}
			qty, price := sumEffects(rl)
			body = append(body, []string{"sum", fmtSignedCost(qty), fmtSignedCost(price),
				fmtSignedCost(rl.Delta())})
			out = append(out, fixedTable(attrHead, body)...)
		}
	}
	out = append(out, fmt.Sprintf("changes: %d", r.ChangeCount()))
	return strings.Join(out, "\n") + "\n"
}

// fixedTable aligns the first column left and the other columns right.
func fixedTable(head []string, body [][]string) []string {
	rows := append([][]string{head}, body...)
	widths := columnWidths(rows)
	var out []string
	for _, row := range rows {
		cells := []string{padRight(row[0], widths[0])}
		for i := 1; i < len(row); i++ {
			cells = append(cells, padLeft(row[i], widths[i]))
		}
		out = append(out, strings.TrimRight(strings.Join(cells, "  "), " \t"))
	}
	return out
}

func allChanges(r *CompareResult, multi bool) []Change {
	changes := append([]Change(nil), r.Single...)
	if multi {
		for _, top := range r.Tops {
			changes = append(changes, r.Multi[top]...)
		}
	}
	return changes
}

func compareCSV(r *CompareResult, multi, roll bool) string {
	rows := [][]string{{"code", "kind", "key", "field", "old", "new"}}
	for _, c := range allChanges(r, multi) {
		rows = append(rows, changeRow(c))
	}
	text := csvText(rows)
	if roll {
		totals := [][]string{{"top", "old_cost", "new_cost", "delta"}}
		items := [][]string{{"top", "item", "qty_effect", "price_effect", "total"}}
		for _, rl := range r.Rollups {
			totals = append(totals, []string{rl.Top, fmtCost(rl.OldCost), fmtCost(rl.NewCost),
				fmtSignedCost(rl.Delta())})
			for _, row := range attrRows(rl) {
				items = append(items, append([]string{rl.Top}, row...))
			}
		}
		text += "\n" + csvText(totals) + "\n" + csvText(items)
	}
	return text
}

type attrJSON struct {
	Item        string `json:"item"`
	QtyEffect   string `json:"qty_effect"`
	PriceEffect string `json:"price_effect"`
	Total       string `json:"total"`
}

type rollupJSON struct {
	Top     string     `json:"top"`
	OldCost string     `json:"old_cost"`
	NewCost string     `json:"new_cost"`
	Delta   string     `json:"delta"`
	Items   []attrJSON `json:"items"`
}

type findingsPair struct {
	Old []findingJSON `json:"old"`
	New []findingJSON `json:"new"`
}

// compareDoc keeps the key order of the report. Multi and Rollup are left out when nil.
type compareDoc struct {
	Old         string                   `json:"old"`
	New         string                   `json:"new"`
	Findings    findingsPair             `json:"findings"`
	Changes     []changeJSON             `json:"changes"`
	Multi       *map[string][]changeJSON `json:"multi,omitempty"`
	Rollup      *[]rollupJSON            `json:"rollup,omitempty"`
	ChangeCount int                      `json:"change_count"`
}

func compareJSON(r *CompareResult, multi, roll bool) string {
	doc := compareDoc{
		Old:         r.Old.Path,
		New:         r.New.Path,
		Findings:    findingsPair{findingsJSON(r.Old.Findings), findingsJSON(r.New.Findings)},
		Changes:     changesJSON(r.Single),
		ChangeCount: r.ChangeCount(),
	}
	if multi {
		m := map[string][]changeJSON{}
		for _, top := range r.Tops {
			m[top] = changesJSON(r.Multi[top])
		}
		doc.Multi = &m
	}
	if roll {
		rolls := []rollupJSON{}
		for _, rl := range r.Rollups {
			items := []attrJSON{}
			for _, row := range attrRows(rl) {
				items = append(items, attrJSON{row[0], row[1], row[2], row[3]})
			}
			rolls = append(rolls, rollupJSON{rl.Top, fmtCost(rl.OldCost), fmtCost(rl.NewCost),
				fmtSignedCost(rl.Delta()), items})
		}
		doc.Rollup = &rolls
	}
	return jsonText(doc)
}

func mdTable(head []string, body [][]string) []string {
	sep := make([]string, len(head))
	for i := range sep {
		sep[i] = "---"
	}
	out := []string{"| " + strings.Join(head, " | ") + " |", "|" + strings.Join(sep, "|") + "|"}
	for _, row := range body {
		out = append(out, "| "+strings.Join(row, " | ")+" |")
	}
	return out
}

func compareMD(r *CompareResult, multi, roll bool) string {
	out := []string{"# BOM compare", "", fmt.Sprintf("Old: `%s`  ", r.Old.Path),
		fmt.Sprintf("New: `%s`", r.New.Path), ""}
	for _, side := range []struct {
		label string
		snap  *Snapshot
	}{{"old", r.Old}, {"new", r.New}} {
		out = append(out, fmt.Sprintf("## Structure findings (%s)", side.label), "")
		if len(side.snap.Findings) > 0 {
			var body [][]string
			for _, f := range side.snap.Findings {
				body = append(body, []string{f.Code, f.Severity, f.Key, f.Message})
			}
			out = append(out, mdTable([]string{"code", "severity", "key", "message"}, body)...)
		} else {
			out = append(out, "None.")
		}
		out = append(out, "")
	}
	head := []string{"code", "kind", "key", "field", "old", "new"}
	changeTable := func(changes []Change) []string {
		if len(changes) == 0 {
			return []string{"None."}
		}
		var body [][]string
		for _, c := range changes {
			body = append(body, changeRow(c))
		}
		return mdTable(head, body)
	}
	out = append(out, "## Single-level changes", "")
	out = append(out, changeTable(r.Single)...)
	out = append(out, "")
	if multi {
		for _, top := range r.Tops {
			out = append(out, fmt.Sprintf("## Multi-level changes: top %s", top), "")
			out = append(out, changeTable(r.Multi[top])...)
			out = append(out, "")
		}
	}
	if roll {
		for _, rl := range r.Rollups {
			out = append(out, fmt.Sprintf("## Roll-up: top %s", rl.Top), "",
				"`"+rollupLine(rl)+"`", "")
			if body := attrRows(rl); len(body) > 0 {
				out = append(out, mdTable(attrHead, body)...)
				out = append(out, "")
			}
		}
	}
	out = append(out, fmt.Sprintf("Changes: %d", r.ChangeCount()))
	return strings.Join(out, "\n") + "\n"
}

// ---- where-used and explode ----

func renderWhereUsed(s *Snapshot, used *WhereUsed, format string) string {
	if format == "json" {
		type pathJSON struct {
			Text  string   `json:"text"`
			Items []string `json:"items"`
			Qtys  []string `json:"qtys"`
		}
		paths := []pathJSON{}
		for _, p := range used.Paths {
			qtys := []string{}
			for _, q := range p.Qtys {
				qtys = append(qtys, fmtQty(q))
			}
			paths = append(paths, pathJSON{p.Text, p.Items, qtys})
		}
		ext := map[string]string{}
		for _, root := range used.Roots {
			ext[root] = fmtQty(used.Ext[root])
		}
		return jsonText(struct {
			Item        string            `json:"item"`
			Snapshot    string            `json:"snapshot"`
			Paths       []pathJSON        `json:"paths"`
			ExtendedQty map[string]string `json:"extended_qty"`
		}{used.Item, s.Path, paths, ext})
	}
	out := []string{fmt.Sprintf("where-used %s in %s", used.Item, s.Path)}
	for _, p := range used.Paths {
		out = append(out, p.Text)
	}
	if len(used.Paths) == 0 {
		out = append(out, "(no parent paths)")
	} else {
		out = append(out, "extended qty per root:")
		for _, root := range used.Roots {
			out = append(out, fmt.Sprintf("%s  %s", root, fmtQty(used.Ext[root])))
		}
	}
	return strings.Join(out, "\n") + "\n"
}

func renderExplode(s *Snapshot, rows []ExplodeRow, format string) string {
	head := []string{"level", "item", "rev", "qty", "ext_qty", "uom", "description"}
	table := [][]string{head}
	for _, r := range rows {
		item := s.Items[r.Item]
		name := r.Item
		if format != "csv" {
			name = strings.Repeat("  ", r.Level) + name
		}
		table = append(table, []string{strconv.Itoa(r.Level), name, item.Rev, fmtQty(r.Qty),
			fmtQty(r.Ext), item.UOM, item.Description})
	}
	if format == "csv" {
		return csvText(table)
	}
	widths := columnWidths(table)
	var out []string
	for _, row := range table {
		cells := make([]string, len(row))
		for i, cell := range row {
			cells[i] = padRight(cell, widths[i])
		}
		out = append(out, strings.TrimRight(strings.Join(cells, "  "), " \t"))
	}
	return strings.Join(out, "\n") + "\n"
}
