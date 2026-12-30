"""Independent input lists and storage checks for orbitbench."""
import gzip
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[2]
sys.path.insert(0, str(ROOT / "tools"))
from orbitcheck import report as trees
from sumbench import report as pairs

BASE = ROOT / "results" / "orbitbench"
BLAS = {"blas", "blas32"}
COMMON = {"dense", "csr", "ddc4zero", "path", "hamming", "signed", "refit", "packed", "unit", "guess"}
PACKED = {"hamming", "signed", "packed", "unit", "guess", "exact", "known"}
HEADER = ("case set group m k nnz sha256 method advice multiplications additions "
          "retained_B work1_B work4_B residuals offsets transfers nonunit both_rows fallback verified").split()
require = pairs.require


def matrices():
    names = trees.matrices()
    for n in (32, 64, 128, 256):
        names[f"parity-{n}"] = ("parity", "parity", 2*n+7, n, (2*n+7)*n)
    for d in (16, 64, 144, 256):
        for e in (0, 1):
            names[f"basis-{d}-e{e}"] = ("basis", "basis", d, d, None)
    require(len(names) == 81, "incomplete inputs")
    return names


def setup(name, meta):
    cohort, group, m, k, _ = meta
    if cohort == "basis":
        return m in (64, 256)
    if cohort == "parity":
        return k in (64, 256)
    if cohort == "weights":
        return name in {"digits-head", "digits-q11"}
    if cohort == "public":
        return name in {"corpus-uci-tic", "corpus-uci-balance"}
    return (m, k) in {(128, 128), (384, 128)} or (
        k == m and k in (512, 1024) and group in ("walk", "branch") and name.endswith(("-g1-e1", "-g4-e3")))


def methods(name, meta, width=None):
    cohort, group, m, k, _ = meta
    keep = COMMON.copy()
    if k <= 256:
        keep.add("exact")
    if cohort in ("public", "weights", "synthetic"):
        keep |= {"dense8", "csc"}
    if cohort == "public":
        keep |= {"stream", "binary"}
    if group in ("basis", "parity", "control"):
        keep.add("blind")
    if cohort == "basis":
        keep |= {"basis", "groups"}
    if "-g4-" in name:
        keep.add("known")
    if width is not None:
        if width == 0:
            keep.remove("dense")
        if cohort != "basis":
            keep.add("blas")
        if cohort not in ("parity", "basis"):
            keep.add("blas32")
    return keep


def expected(phase):
    roster = {}
    for name, meta in matrices().items():
        if phase == "setup" and not setup(name, meta):
            continue
        for width in ((0,) if phase == "setup" else (1, 4)):
            roster[name, width] = methods(name, meta, width) | {"duplicate"}
    total = sum(map(len, roster.values())) * 48
    require((len(roster), total) == ((28, 20400) if phase == "setup" else (162, 129312)), phase)
    return roster


def audit(rows, phase):
    shapes = matrices()
    remaining = expected(phase)
    for r in rows:
        name, n, method = key = r["case"], int(r["n"]), r["method"]
        cohort, group, m, k, _ = shapes[name]
        require((r["group"], int(r["m"]), int(r["k"])) == (group, m, k), key)
        require(method != "duplicate", key)
        remaining[name, n].remove(method)
        require(r["batch"] == str(n > 0 and method in BLAS).lower(), key)
        limit = min(128, max(1, (24 << 20)//(m*k*192))) if n == 0 else 0
        require(int(r["cap"]) == limit, key)
    require(all(rest == {"duplicate"} for rest in remaining.values()), "missing methods")


def arithmetic(r):
    return int(r["multiplications"]) + int(r["additions"])


def one(r, meta):
    c, t, m, k, known = meta
    name, method = r["case"], r["method"]
    require(list(r) == HEADER and None not in r.values(), r)
    require((r["set"], r["group"], int(r["m"]), int(r["k"])) == (c, t, m, k), name)
    nz = int(r["nnz"])
    require(0 <= nz <= m*k and known in (None, nz), r)
    require(re.fullmatch("[0-9a-f]{64}", r["sha256"]), name)
    require(int(r["verified"]) == 20*m, r)
    advice = {"basis": "basis", "groups": "labels", "known": "labels"}
    require(r["advice"] == advice.get(method, "none"), r)
    require(0 <= int(r["work1_B"]) <= int(r["work4_B"]) and int(r["retained_B"]) > 0, r)
    if method in ("csc", "ddc4zero", "stream"):
        require(r["multiplications"] == r["additions"] == "", r)
    else:
        require(min(int(r["multiplications"]), int(r["additions"])) >= 0, r)
    if method in PACKED:
        w, b, l, q = (int(r[j]) for j in ("residuals", "offsets", "transfers", "nonunit"))
        require(0 <= w <= m*k and 0 <= b <= m*k and 0 <= l < k and 0 <= q <= w+b, r)
        require((int(r["multiplications"]), int(r["additions"])) == (q, w+b+l), r)
        require(arithmetic(r) <= 2*nz, r)
        require(re.fullmatch("(true|false)/(true|false)", r["both_rows"]), r)
        require(int(r["work4_B"]) == 4*int(r["work1_B"]), r)
        if method in {"hamming", "signed"}:
            require(b == 0, r)
    else:
        require(not any(r[x] for x in HEADER[14:19]), r)
    if method == "blind":
        require(r["fallback"] in ("true", "false") and arithmetic(r) <= 2*m*k, r)
    else:
        require(r["fallback"] == "", r)
    if method in ("dense", "dense8"):
        byte = 1 if method == "dense8" else 8
        require(int(r["retained_B"]) == 40+byte*m*k and arithmetic(r) == 2*m*k, r)
    if method == "csr":
        require(int(r["additions"]) == nz and int(r["multiplications"]) in (0, nz), r)
    if method in {"refit", "path"}:
        require(arithmetic(r) <= 2*nz, r)


def cases(path=BASE):
    with gzip.open(trees.DATA, "rb") as f:
        earlier = trees.check(f.read())
    shapes = matrices()
    data = {c: {} for c in shapes}
    for r in pairs.table(path / "counts.csv"):
        name, method = r["case"], r["method"]
        one(r, shapes[name])
        require(method not in data[name], "repeated method")
        data[name][method] = r
    require(sum(map(len, data.values())) == 1124, "count roster")
    for name, tab in data.items():
        meta = shapes[name]
        cohort, family, m, k, _ = meta
        require(tab.keys() == methods(name, meta), (name, sorted(tab)))
        for col in ("sha256", "nnz"):
            require(len({r[col] for r in tab.values()}) == 1, name)
        r, p, u = tab["refit"], tab["packed"], tab["unit"]
        require(all(p[x] == r[x] for x in ("additions", "work1_B", "work4_B")), name)
        require(arithmetic(u) <= arithmetic(p) <= arithmetic(r), name)
        if "exact" in tab:
            require(arithmetic(tab["exact"]) <= min(arithmetic(tab[q]) for q in ("unit", "hamming", "signed")), name)
        if cohort == "parity":
            require(arithmetic(tab["exact"]) == 2*m+(k-1)*(k+4), name)
        if name in earlier:
            old = earlier[name]
            other = old["both", "arithmetic", "refit", 2, 52101]
            for a, b in (("multiplications", "multiplications"), ("additions", "additions"),
                         ("work1_B", "work1_B"), ("work4_B", "work4_B"),
                         ("retained_B", "plan_B"), ("nnz", "nnz")):
                require(int(r[a]) == other[b], (name, a))
            for a in ("residuals", "offsets"):
                require(int(p[a]) == other[a], (name, a))
            if k <= 256:
                all_cost = old["both", "arithmetic", "all", 1, 0]["price"]
                require(arithmetic(tab["exact"]) <= all_cost <= 2*arithmetic(tab["exact"]), name)
        if cohort == "public":
            require(int(tab["csr"]["multiplications"]) == int(tab["binary"]["multiplications"]) == 0, name)
    return data
