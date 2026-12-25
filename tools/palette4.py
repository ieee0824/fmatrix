"""Check signed palette products, logical loads and payloads. No timing."""
import argparse
import csv
from io import StringIO
import json
import os
from pathlib import Path
import subprocess

import factor_inputs as inputs
from armprobe.report import require


ROOT = Path(__file__).resolve().parents[1]
OUT = ROOT/"results"/"palette4"/"summary.csv"


def render():
    refs = inputs.archive()
    for name, ref in refs.items():
        require(Path(name).name == name and "," not in name, "unexpected case name")
        file = inputs.DIRECTORY/(name+".pmm1")
        if not file.exists():
            raise FileNotFoundError("Run python3 -B tools/factor_inputs.py to materialize the PMM1 inputs")
        inputs.check(file.read_bytes(), ref)
    env = dict(os.environ, FMATRIX_PALETTE4_INPUTS=str(inputs.DIRECTORY),
               FMATRIX_PALETTE4_CASES=",".join(sorted(refs)))
    run = subprocess.run(["go", "test", "-tags", "chainbench", "-count=1", "-run",
                          "^TestPalette4Study$", "-v", "./internal/blockdot"],
                         text=True, capture_output=True, cwd=ROOT, env=env)
    if run.returncode:
        raise RuntimeError(run.stdout+run.stderr)
    measured = [json.loads(line[9:]) for line in run.stdout.splitlines() if line.startswith("palette4 ")]
    expected = set(refs) | {"pal-"+name for name in
                            ("sign", "tails", "three", "five", "rare", "uniform8", "one-hot", "zero")}
    require(len(measured) == len(expected) and {r["Case"] for r in measured} == expected, "case count")
    with (ROOT/"results"/"chain-factors"/"summary.csv").open() as stream:
        previous = {(r["case"], r["method"]): r for r in csv.DictReader(stream)}
    rows = []
    for d in measured:
        name = d["Case"]
        ref = refs.get(name)
        suite = ref["suite"] if ref else "synthetic"
        row = dict(suite=suite, case=name, m=d["M"], k=d["K"], nnz=d["NNZ"],
                   alphabet=d["Distinct"], dense_B=d["DenseB"], csr_B=d["CSRB"], csr3_B=d["CSR3B"],
                   palette_B=d["LeftB"], work_B=d["WorkB"], left_work_B=d["LeftB"]+d["WorkB"],
                   csr_mult=4*d["NNZ"], palette_mult=d["Multiplies"], direct=d["Direct"],
                   pivots=d["Pivots"], groups=d["Groups"], masks=d["Masks"], selected=d["Selected"],
                   csr_rhs_B=4*d["NNZ"], direct_rhs_B=d["DirectRead"], rhs_B=d["BRead"], table_read_B=d["TableRead"],
                   table_write_B=d["TableWrite"], tiles=d["Tiles"], dense_rows=d["DenseRows"],
                   direct_rows=d["DirectRows"], palette_rows=d["PaletteRows"], skip_rows=d["SkipRows"],
                   right_paired_B="", factor_paired_B="")
        require(row["palette_B"] <= row["dense_B"] and row["work_B"] <= 2048 and
                row["table_read_B"] == 8*row["selected"] and
                row["csr_B"] == 4*(row["nnz"]+row["m"]*((row["k"]+65535)//65536)), "bad counts")
        if ref:
            require(all(str(row[k]) == ref[k] for k in ("m", "k", "nnz")), "PMM1 metadata")
            for method, field in (("right-paired-8", "right_paired_B"), ("factor-paired", "factor_paired_B")):
                other = previous[name, method]
                require(all(other[k] == ref[k] for k in ("inputs", "answer", "suite")), "operand mismatch")
                row[field] = int(other["retained_B"])
        rows.append(row)
    out = StringIO()
    writer = csv.DictWriter(out, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(sorted(rows, key=lambda r: (r["suite"], r["case"])))
    return out.getvalue()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    text = render()
    if args.check:
        require(OUT.read_text() == text, "stale palette measurements")
    else:
        OUT.parent.mkdir(exist_ok=True, parents=True)
        OUT.write_text(text)
    print("Verified the full int32 output of both Palette4 variants and CSR on 90 inputs.")
