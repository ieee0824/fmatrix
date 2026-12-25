"""Rebuild deterministic reference programs and compare all signed 4-column products."""
import argparse
import csv
from io import StringIO
import os
from pathlib import Path
import subprocess
from tempfile import TemporaryDirectory

import factor_inputs as fi
from armprobe.report import require

OUT = fi.ROOT / "results" / "refpack" / "summary.csv"
ROWS = ["literal_rows", "gap_rows", "edit_rows", "repeat_rows", "rise_rows", "fall_rows", "strip_rows"]
FIELDS = ["case", "format", "classes", "references", "source_P_B", "packed_P_B", "source_left_B",
          "packed_left_B", "work_B", "partial_reads", "source_vector_adds", "vector_adds"]+ROWS


def run():
    refs = fi.archive()
    with (fi.ROOT/"results"/"chain-factors"/"summary.csv").open() as fh:
        old = {r["case"]: r for r in csv.DictReader(fh) if r["method"] == "factor-paired"}
    require(old.keys() == refs.keys(), "missing reference plans")
    # Subsequent studies add PMM1 cases to the shared cache. Expose
    # exactly the checked manifest to the Go glob, including on reruns.
    with TemporaryDirectory(dir=fi.ROOT/"build", prefix="refpack-") as tmp:
        for name, meta in refs.items():
            path = fi.DIRECTORY/(name+".pmm1")
            fi.check(path.read_bytes(), meta)
            (Path(tmp)/path.name).symlink_to(path)
        proc = subprocess.run(["go", "test", "-count=1", "-tags=chainbench", "-v", "-run",
                               "^TestRefPackCorpus$", "./internal/blockdot"],
                              cwd=fi.ROOT, capture_output=True, text=True,
                              env=dict(os.environ, FMATRIX_REFPACK_DIR=tmp))
    if proc.returncode:
        raise SystemExit(proc.stdout+proc.stderr)
    rows = []
    for line in proc.stdout.splitlines():
        if not line.startswith("refpack,"):
            continue
        r = dict(zip(FIELDS, line.split(",")[1:], strict=True))
        name = r["case"]
        meta, baseline = refs.pop(name), old[name]
        require(r["format"] in ("program", "raw", "byte"), "format")
        for k in FIELDS[2:]:
            require(r[k].isdecimal(), k)
            r[k] = int(r[k])
        m, k = int(meta["m"]), int(meta["k"])
        require(r["classes"] == int(meta["classes"]) and r["references"] == int(meta["references"]),
                "dictionary changed")
        require(r["source_P_B"] == 2*r["references"]+4*int(meta["end_words"]) and
                r["source_left_B"] == int(baseline["retained_B"]) and
                r["source_left_B"]-r["packed_left_B"] == r["source_P_B"]-r["packed_P_B"],
                "payload")
        require(r["work_B"] == 4*((k+15) & ~15)+16*r["classes"], "M2 workspace")
        require(sum(r[k] for k in ROWS) == m and r["packed_P_B"] <= r["source_P_B"] and
                r["vector_adds"] <= r["source_vector_adds"] and r["partial_reads"] <= r["references"],
                "row count or cost")
        rows.append(dict(suite=meta["suite"], m=m, k=k, **r))
    require(not refs, "incomplete corpus")
    out = StringIO()
    writer = csv.DictWriter(out, fieldnames=list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(sorted(rows, key=lambda r: (r["suite"], r["case"])))
    return out.getvalue()


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    contents = run()
    if args.check:
        require(OUT.read_text() == contents, "stale reference-program statistics")
    else:
        OUT.parent.mkdir(parents=True, exist_ok=True)
        OUT.write_text(contents)
