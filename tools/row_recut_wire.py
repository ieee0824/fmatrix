"""Check Go's six signed-transition formats against independently built byte images.

Uses the four frozen public archives. No cached PMM1 or profiling CSV is written.
"""
import csv
import os
from pathlib import Path
import subprocess
import sys
from tempfile import TemporaryDirectory
from unittest.mock import patch

import row_coltree
import row_match
import row_recut

ROOT = Path(__file__).resolve().parents[1]
ORACLE = ROOT/"tools/exploration/rivals/seventeenth/codec/check_cut_pairs.py"
MODES = {"raw": ["--limit", "0"], "once": ["--static"], "many": [],
         "cheap": ["--floor", "3"], "two": ["--width", "2"], "three": ["--width", "3"]}


def check(work):
    inputs = work/"row-groups-inputs"
    inputs.mkdir()
    suites = set()
    for spec in row_coltree.roster():
        name, m, style, seed = spec
        if seed == 0 and m == 512:
            suites.add(style)
            (inputs/(name+".pmm1")).write_bytes(row_coltree.fixture(*spec)[0])
    if len(suites) != 12:
        raise ValueError("unexpected padded control roster")
    env = dict(os.environ)
    env.pop("PYTHONOPTIMIZE", None)
    for mode, options in MODES.items():
        csv_file = work/("recut-"+mode+".csv")
        with csv_file.open("wb") as dst:
            subprocess.run([sys.executable, "-B", ORACLE, "--regenerate", *options],
                           cwd=ROOT, env=env, stdout=dst, check=True)
        with csv_file.open() as src:
            rows = list(csv.DictReader(src))
        if len(rows) != len(suites) or {r["case"] for r in rows} != suites:
            raise ValueError("wrong suite in "+mode)
    env["FMATRIX_RECUT_CHECK"] = str(work)
    subprocess.run(["go", "test", "-count=1", "-run", "^TestRecutPublic$", "./internal/indexpanel"],
                   cwd=ROOT, env=env, check=True)
    print(len(MODES)*len(suites), "Go payloads matched Python on the padded public controls.")
    fixtures = work / "compact"
    with patch.object(row_match, "FIXTURES", fixtures):
        row_recut.archive(True)
    env["FMATRIX_RECUT_INPUTS"] = str(fixtures)
    subprocess.run(["go", "test", "-count=1", "-run", "^TestRecutCompactFixtures$", "./internal/indexpanel"],
                   cwd=ROOT, env=env, check=True)
    print("420 compact and original plans matched on 60 native-width inputs.")


if __name__ == "__main__":
    with TemporaryDirectory() as td:
        check(Path(td).resolve())
