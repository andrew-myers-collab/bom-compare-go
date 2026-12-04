# Golden files

Each folder is one case. It holds the command line (`args.txt`), the standard output (`stdout.txt`),
the standard error (`stderr.txt`), and the exit code (`exit.txt`) of the original Python tool
`bom-compare`. The test `TestGolden` runs the same command line in the Go port and compares all four.

How the files were made: the original ran on the build machine with Python 3.14, from the root of this
repository, with the original package on `PYTHONPATH`:

```
python golden/make_golden.py ../bom-compare
```

Inputs:

- `samples/rev_a`, `samples/rev_b`, `samples/cycle`: copies of the synthetic samples of the original.
- `golden/inputs/edge_old`, `golden/inputs/edge_new`: synthetic edge snapshots made for this port.
  They have planted defects (B021 to B027), a byte order mark, an extra column, a quoted comma,
  non-ASCII text, a blank row, a row of spaces, duplicate lines, find numbers that are not numeric,
  a second root, and values that test rounding half up.

Kinds of case:

- Clean: `clean_compare_json`, `clean_compare_text` (same snapshot twice, exit 0).
- Planted defects: `demo_*`, `edge_*`, `cycle_check_*` (exit 1).
- Edge and error: `cycle_rollup_error`, `cycle_explode_error`, `unknown_top_error` (exit 2), `where_used_root`.

No expected value was written by hand. All data is synthetic.
