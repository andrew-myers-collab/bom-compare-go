# bom-compare-go

[![ci](https://github.com/andrew-myers-collab/bom-compare-go/actions/workflows/ci.yml/badge.svg)](https://github.com/andrew-myers-collab/bom-compare-go/actions/workflows/ci.yml)

When a bill of material (BOM) changes between two revisions, people compare spreadsheets by eye. They miss quantity changes deep in the structure, shared parts that change in two places, and cost effects at the top level. `bom-compare-go` reads two snapshots of a multi-level BOM and its item master. It lists added, removed, and changed lines and items, shows where-used paths, compares extended quantities and cost roll-ups, and finds cycles that make a structure impossible to explode. It lists differences only. It is not a change record and it does not approve a change.

This is a Go port of the Python tool `bom-compare`. It has the same rules, rule IDs, rounding, report fields, and exit codes. Its tests compare its output with golden files that the original made from the same synthetic data.

## Quick start

Go 1.22 or later. Standard library only.

```
go run . demo
go run . compare samples/rev_a samples/rev_b --multi --rollup
go test ./...
```

Other commands:

```
go run . check samples/cycle
go run . where-used DEMO-3001 samples/rev_b
go run . explode samples/rev_b --top DEMO-1000
```

| Command | Exit 0 | Exit 1 | Exit 2 |
|---|---|---|---|
| `check SNAP [--format text\|json]` | no error finding | at least one error finding (warnings and info do not count) | file or column error |
| `compare OLD NEW [--top ITEM] [--multi] [--rollup] [--format text\|csv\|json\|md] [--out FILE]` | no change | at least one change | input error, or `--multi` or `--rollup` with a cycle in either snapshot |
| `where-used ITEM SNAP [--format text\|json]` | success, also when the item has no parent | - | unknown item |
| `explode SNAP --top ITEM [--format text\|csv]` | success | - | cycle or unknown item |
| `demo` | the demo ran | - | a sample file is missing |

A usage error (unknown command or option, missing argument, bad `--format` value) also gives exit 2.

`--top` defaults to every root of NEW. A root is an item that is a parent and never a child. With `--format csv`, the roll-up adds two more tables after a blank line.

## Input files

Each snapshot is a folder with two CSV files. Encoding is UTF-8 (a byte order mark is removed). The delimiter is a comma. The header row is required. Extra columns are ignored. A missing required column gives exit 2 and names the file and the column.

`items.csv` columns: `item` (unique, case-sensitive after trim), `rev`, `description`, `uom`, `make_buy` (`make` or `buy`), `unit_cost` (decimal, 0 or more; for a make item it is the cost added at that level).

`bom.csv` columns: `parent`, `child`, `qty` (decimal above 0), `uom`, `find_no` (optional).

## Codes

| Code | Level | Meaning |
|---|---|---|
| B020 | error | Cycle. Written `A > B > C > A`, rotated to start at the lowest item ID. |
| B021 | error | Line parent or child is not in `items.csv`. The line is dropped. |
| B022 | error | `qty` is not a decimal above 0. The line is dropped. |
| B023 | warning | More than one line with the same parent and child. Quantities are summed. `find_no` values are joined with `;`. |
| B024 | warning | Line `uom` differs from the child item `uom`. |
| B025 | warning | `make` item with no child lines. |
| B026 | warning | `buy` item with child lines. |
| B027 | info | Item in `items.csv` that is on no BOM line. |
| C001 | change | Line added. |
| C002 | change | Line removed. |
| C003 | change | Line `qty` changed. |
| C004 | change | Line `uom` changed. |
| C005 | change | Line `find_no` changed. |
| C010 to C014 | change | Item `rev`, `description`, `unit_cost`, `make_buy`, `uom` changed (items on a line in either snapshot). |
| M001 | change | Item is in the new structure only. |
| M002 | change | Item is in the old structure only. |
| M003 | change | Extended quantity changed (old, new, delta). |

## Extended quantity, roll-up, and cost attribution

For a top item T, take the part of the BOM reachable from T. Order it topologically (Kahn, ties broken by item ID). Set `ext[T] = 1`. For each item in order, add `ext[parent] * qty` to `ext[child]`. A shared part sums over all paths. `cost(T)` is the sum over the items of `ext[i] * unit_cost[i]`; the top item's own `unit_cost` counts once.

For each item, with `ext` and `cost` from the old and the new snapshot (0 when the item is not in that structure):

```
qty_effect   = (ext_new - ext_old) * cost_old
price_effect = ext_new * (cost_new - cost_old)
```

The sum of both effects over all items equals `cost_new - cost_old` exactly. Rows are sorted by absolute total effect, largest first. Rows with no effect are not shown.

## Sample output

The output of `go run . compare samples/rev_a samples/rev_b --multi --rollup` (exit code 1). This text is the golden file `golden/demo_compare_text/stdout.txt`, made by the original; the test `TestGolden/demo_compare_text` requires the port to print the same text.

```
== structure findings: samples/rev_a ==
(none)
== structure findings: samples/rev_b ==
B024 warning DEMO-2003 > DEMO-3009  line uom FT differs from item uom EA
B027 info    DEMO-3099  item is on no BOM line
== single-level changes ==
C001 line  DEMO-2002 > DEMO-3007  added qty 4
C001 line  DEMO-2003 > DEMO-3009  added qty 3
C002 line  DEMO-2001 > DEMO-3004  removed qty 2
C003 line  DEMO-2001 > DEMO-3001  qty 4 -> 6
C005 line  DEMO-2003 > DEMO-3002  find_no 20 -> 30
C010 item  DEMO-3003  rev B -> C
C011 item  DEMO-2002  description Demo bracket -> Demo bracket Mk2
C012 item  DEMO-3006  unit_cost 1.2500 -> 1.4000
== multi-level changes: top DEMO-1000 ==
M001 multi  DEMO-1000 / DEMO-3007  added ext_qty 8
M001 multi  DEMO-1000 / DEMO-3009  added ext_qty 3
M003 multi  DEMO-1000 / DEMO-3001  ext_qty 8 -> 10  delta +2
M003 multi  DEMO-1000 / DEMO-3004  ext_qty 8 -> 6  delta -2
== roll-up: top DEMO-1000 ==
DEMO-1000  old 59.8100  new 67.7700  delta +7.9600
item       qty_effect  price_effect    total
DEMO-3007     +0.0000       +7.2000  +7.2000
DEMO-3004     -1.5000       +0.0000  -1.5000
DEMO-3006     +0.0000       +1.5000  +1.5000
DEMO-3009     +0.0000       +0.6000  +0.6000
DEMO-3001     +0.1600       +0.0000  +0.1600
sum           -1.3400       +9.3000  +7.9600
changes: 12
```

`go run . demo` prints this report, then the where-used paths of `DEMO-3001` in `samples/rev_b`, and exits 0.

## Design notes

- Exact numbers. Quantities and costs are read from text into `math/big.Rat`. Sums and products stay exact. Rounding (4 places for cost, 6 for quantity, half away from zero) happens only when text is printed. The code has no floating point.
- One file per concern: `load.go` (CSV and the loader rules B021 to B023), `graph.go` (cycles, topological order, explosion, where-used), `compare.go` (structure rules B020 and B024 to B027, C and M codes, roll-up), `report.go` (text, CSV, JSON, Markdown), `main.go` (commands and exit codes).
- Cycle report. An iterative depth-first search with white, gray, and black marks finds each cycle. A gray child closes a cycle. Each cycle is rotated to start at its lowest item ID, so the report is stable. A self-line is a cycle.
- JSON output keeps the key order of the original and escapes non-ASCII text as `\uXXXX`, as the original does. CSV fields are quoted only when they hold a comma, a quote, or a line break.
- Tests are table-driven. `TestGolden` runs each case in `golden/` in-process and compares standard output, standard error, and the exit code.

## Differences from the original

- The sample generator `tools/gen_samples.py` is not ported. The samples are copied files.
- The original has no HTML or SVG output, so nothing of that kind is left out.
- New command `demo`, as the port round requires. The original has no `demo` command.
- The command line parser is written by hand. Usage and parser error texts differ from Python `argparse`. Option abbreviations (for example `--form` for `--format`) are not accepted. The exit code for a usage error is 2, as in the original.
- The README of the original says that `where-used` and `explode` exit 1 when the item is not used. The code of the original exits 0 in that case. The port follows the code (golden case `where_used_root`).
- The text in parentheses of a file read or parse error can differ (operating system and CSV parser messages). The exit code is the same (2).
- If `--out` cannot be written, the original stops with a Python traceback (exit 1). The port prints `error: cannot write ...` and exits 2.
- A decimal exponent above 10000 or below -10000 (for example `1e20000`) is not a valid number in the port. The original accepts it.
- Only ASCII digits make a numeric `find_no` for the explode order. Python `str.isdigit` also accepts other Unicode digits.
- A CSV file that uses a bare carriage return as the line end is not supported.

## Limits

Not supported: unit-of-measure conversion; scrap and yield factors; effectivity dates and serial effectivity; alternates and substitutes; phantom handling; routing and labor; currency conversion; ERP connections or file formats other than CSV; reference designator diff; graphical output; change approval. The tool does not convert units and does not guess a missing cost.

Context only: the tool lists BOM differences. It does not control or approve design changes (see ISO 13485:2016 clause 7.3.9).

All data is synthetic.

## License

MIT. See `LICENSE`.
