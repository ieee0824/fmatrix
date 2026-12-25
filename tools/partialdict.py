"""Audit the selective dictionary study. Never time calls in this script."""
import argparse
import csv
import io
import os
from pathlib import Path
import struct
import subprocess
import tempfile

import factor_inputs
import partialdict_cases
from armprobe import factor_oracle, product_cases
from armprobe.report import require

ROOT = factor_inputs.ROOT
OUT = ROOT/"results"/"partialdict"/"summary.csv"
FIELDS = ("case plan local_visits local_left_B full_visits full_reads full_classes full_left_B "
          "records dense_pairs classes references start pulse stop hole count_words "
          "retained_B work_B groups checksum").split()


def cases(folder=None):
    refs = factor_inputs.archive()
    for p in partialdict_cases.problems():
        data, inputs, answer = product_cases.frame(p)
        raw = bytearray(32)+data
        struct.pack_into("<3I", raw, 0, product_cases.MAGIC, len(raw), 1)
        if folder:
            (folder/(p.case+".pmm1")).write_bytes(raw)
        refs[p.case] = dict(suite="partial", case=p.case, m=p.m, k=p.k,
                            n=4, nnz=len(p.a)-p.a.count(0), inputs=inputs, answer=answer,
                            **factor_oracle.measure(bytes(p.a), p.m, p.k))
    return refs


def replay():
    with tempfile.TemporaryDirectory(dir=ROOT/"build", prefix="partialdict-") as path:
        folder = Path(path)
        refs = cases(folder)
        with (folder/"manifest.csv").open("w", newline="") as f:
            out = csv.DictWriter(f, fieldnames=list(next(iter(refs.values()))), lineterminator="\n")
            out.writeheader()
            out.writerows(refs.values())
        p = subprocess.run(["go", "test", "-tags", "chainbench", "./internal/blockdot",
                            "-run", "^TestPartialArchive$", "-count=1", "-v"],
                           cwd=ROOT, text=True, stdout=subprocess.PIPE,
                           env=dict(os.environ, FMATRIX_PARTIAL_REPORT=str(folder)))
        if p.returncode:
            raise RuntimeError(p.stdout)
        rows = [dict(zip(FIELDS, row[1:], strict=True)) for row in csv.reader(p.stdout.splitlines())
                if row and row[0] == "partial"]
        return summarize(rows, refs)


def summarize(rows, refs):
    with (ROOT/"results"/"chain-factors"/"summary.csv").open() as f:
        baseline = {(x["case"], x["method"]): x for x in csv.DictReader(f)}
    require([x["case"] for x in rows] == list(refs), "case order or coverage")
    result = []
    for row in rows:
        name, plan = row["case"], row["plan"]
        ref = refs[name]
        require(plan in ("local", "mixed", "shared"), "invalid method")
        require(all(row[k].isascii() and row[k].isdecimal() for k in FIELDS[2:]), "invalid count")
        v = {k: int(row[k]) for k in FIELDS[2:]}
        m, k, n = int(ref["m"]), int(ref["k"]), int(ref["original_pairs"])
        require(v["full_visits"] == int(ref["records"]) and
                v["full_reads"] == int(ref["references"]) and v["full_classes"] == int(ref["classes"]),
                "different classes")
        if ref["suite"] != "partial":
            w, a = (baseline[name, t] for t in ("right-paired-8", "factor-paired"))
            require(v["local_visits"] == int(w["pair_visits"]) and
                    v["local_left_B"] == int(w["retained_B"]) and v["full_left_B"] == int(a["retained_B"]),
                    "different controls")
        t = v["references"]
        d = v["classes"]
        visits = v["records"]+v["dense_pairs"]
        require(0 <= d <= min(16384, v["full_classes"]) and d <= t <= v["full_reads"] and
                t == sum(v[x] for x in ("start", "stop", "pulse", "hole")), "event count")
        require(v["count_words"] in (0, m) and v["checksum"] < 2**32, "metadata")
        table = 4*((k+15) & ~15)
        require(v["work_B"] == table+16*d, "M2 workspace")
        required = v["retained_B"]+16*d
        lower = 4*m*((k+8191)//8192)+2*n
        require(required <= v["local_left_B"] and lower <= v["local_left_B"], "cap")
        if plan == "local":
            require(not d and not t and not v["count_words"] and visits == v["local_visits"] and
                    v["retained_B"] == v["local_left_B"], "changed fallback")
        elif plan == "shared":
            require(d == v["full_classes"] and visits == v["full_visits"] and not v["dense_pairs"],
                    "full plan")
        else:
            require(0 < d < v["full_classes"] and v["full_visits"] < visits < n and
                    not v["dense_pairs"], "mixed plan")
        score = visits+2*(d+t)+4*m*(plan == "mixed")
        require(plan == "local" or score < n, "unprofitable plan")
        result.append(dict(suite=ref["suite"], case=name, m=m, k=k, pairs=n, plan=plan, **v,
                           local_total_B=v["local_left_B"]+table,
                           full_total_B=v["full_left_B"]+table+16*v["full_classes"],
                           total_B=required+table, base_skipped=int(plan != "local" and required <= lower),
                           visits=visits, proxy=score, full_proxy=v["full_visits"]+2*(v["full_reads"]+v["full_classes"])))
    out = io.StringIO()
    writer = csv.DictWriter(out, fieldnames=list(result[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(result)
    return out.getvalue()


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    opt = ap.add_mutually_exclusive_group()
    opt.add_argument("--write", action="store_true")
    opt.add_argument("--verify-inputs", action="store_true")
    args = ap.parse_args()
    if args.write:
        text = replay()
        OUT.parent.mkdir(parents=True, exist_ok=True)
        OUT.write_text(text)
    else:
        data = OUT.read_text()
        text = replay() if args.verify_inputs else summarize(list(csv.DictReader(io.StringIO(data))), cases())
        require(data == text, "stale partial dictionary report")
    rows = list(csv.DictReader(io.StringIO(text)))
    print(len(rows), "verified rows,", sum(int(x["m"])*4 for x in rows), "outputs per method")


if __name__ == "__main__":
    main()
