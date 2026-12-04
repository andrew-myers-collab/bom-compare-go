"""Make the golden files from the original Python tool.

Run from the root of this repository:
    python golden/make_golden.py ../bom-compare
The argument is the folder of the original bom-compare repository.
Each case gets a folder with args.txt, stdout.txt, stderr.txt, and exit.txt.
"""
import os
import subprocess
import sys
from pathlib import Path

CASES = [
    ("clean_compare_json", "compare samples/rev_a samples/rev_a --multi --rollup --format json"),
    ("clean_compare_text", "compare samples/rev_a samples/rev_a --multi --rollup"),
    ("demo_compare_json", "compare samples/rev_a samples/rev_b --multi --rollup --format json"),
    ("demo_compare_text", "compare samples/rev_a samples/rev_b --multi --rollup"),
    ("demo_compare_csv", "compare samples/rev_a samples/rev_b --multi --rollup --format csv"),
    ("demo_compare_md", "compare samples/rev_a samples/rev_b --multi --rollup --format md"),
    ("demo_compare_single_csv", "compare samples/rev_a samples/rev_b --format csv"),
    ("demo_compare_top", "compare samples/rev_a samples/rev_b --top DEMO-2002 --multi"),
    ("demo_check_json", "check samples/rev_b --format json"),
    ("cycle_check_json", "check samples/cycle --format json"),
    ("cycle_check_text", "check samples/cycle"),
    ("cycle_rollup_error", "compare samples/rev_a samples/cycle --rollup"),
    ("cycle_explode_error", "explode samples/cycle --top DEMO-1000"),
    ("unknown_top_error", "compare samples/rev_a samples/rev_b --top NOPE"),
    ("where_used_json", "where-used DEMO-3001 samples/rev_b --format json"),
    ("where_used_text", "where-used DEMO-3001 samples/rev_b"),
    ("where_used_root", "where-used DEMO-1000 samples/rev_b"),
    ("explode_text", "explode samples/rev_b --top DEMO-1000"),
    ("explode_csv", "explode samples/rev_b --top DEMO-1000 --format csv"),
    ("edge_check_old_json", "check golden/inputs/edge_old --format json"),
    ("edge_check_new_text", "check golden/inputs/edge_new"),
    ("edge_compare_json", "compare golden/inputs/edge_old golden/inputs/edge_new --multi --rollup --format json"),
    ("edge_compare_text", "compare golden/inputs/edge_old golden/inputs/edge_new --multi --rollup"),
    ("edge_compare_csv", "compare golden/inputs/edge_old golden/inputs/edge_new --multi --rollup --format csv"),
    ("edge_compare_md", "compare golden/inputs/edge_old golden/inputs/edge_new --multi --rollup --format md"),
    ("edge_where_used_json", "where-used DEMO-3101 golden/inputs/edge_new --format json"),
    ("edge_explode_text", "explode golden/inputs/edge_old --top DEMO-1100"),
    ("edge_explode_csv", "explode golden/inputs/edge_old --top DEMO-1100 --format csv"),
]


def main():
    original = Path(sys.argv[1]).resolve()
    env = dict(os.environ, PYTHONPATH=str(original), PYTHONIOENCODING="utf-8")
    for name, args in CASES:
        proc = subprocess.run([sys.executable, "-m", "bom_compare"] + args.split(),
                              capture_output=True, env=env)
        folder = Path("golden") / name
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "args.txt").write_text(args + "\n", encoding="utf-8", newline="\n")
        (folder / "stdout.txt").write_bytes(proc.stdout.replace(b"\r\n", b"\n"))
        (folder / "stderr.txt").write_bytes(proc.stderr.replace(b"\r\n", b"\n"))
        (folder / "exit.txt").write_text(f"{proc.returncode}\n", encoding="utf-8", newline="\n")
        print(f"{name}: exit {proc.returncode}")


if __name__ == "__main__":
    main()
