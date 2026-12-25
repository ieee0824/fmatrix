"""Verify the public graph sources and construct three four-column products."""
from array import array
from collections import Counter
import gzip
from hashlib import sha256
from pathlib import Path
from random import Random
import subprocess

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc

BUILD = Path(__file__).resolve().parents[2]/"build"
COLLEGE = "50ae2d98ed3bad9ddb18dbd495a89e5e10cfb8f7e86932827db29fc41b41f9fa"
OTC = "6424ac981dad3a019f697fc1b9fcd85c19d8d9f039797758e9ffb6fea100c373"
URL = "https://snap.stanford.edu/data/soc-sign-bitcoinotc.csv.gz"
PATH = BUILD/"rightmost-inputs"/"soc-sign-bitcoinotc.csv.gz"


def load(path, digest):
    data = path.read_bytes()
    if sha256(data).hexdigest() != digest:
        raise ValueError("unexpected input digest for "+path.name)
    return gzip.decompress(data).splitlines()


def create(case, edges, m):
    # Do not retain source labels in either the checksums or the tables.
    ids = sorted({i for pair in edges for i in pair})
    if len(ids) != m:
        raise ValueError("different graph order")
    rank = {i: j for j, i in enumerate(ids)}
    k = (m+3) & ~3
    a = array("b", [0])*(m*k)
    for (x, y), value in edges.items():
        if not -128 <= value <= 127 or value == 0:
            raise ValueError("invalid edge")
        a[rank[x]*k+rank[y]] = value
    b = array("b", Random(3900517+m).randbytes(m*4))
    b.extend([0]*(4*(k-m)))
    return pc.Problem(case, m, k, 4, a, b)


def graphs():
    pairs = Counter()
    for line in load(BUILD/"CollegeMsg.txt.gz", COLLEGE):
        i, j, _ = line.split()
        pairs[int(i), int(j)] += 1
    if len(pairs) != 20296 or sum(pairs.values()) != 59835 or max(pairs.values()) != 98:
        raise ValueError("different repeated edges")
    yield create("college-contact", dict.fromkeys(pairs, 1), 1899)
    yield create("college-count", pairs, 1899)
    scores = {}
    for line in load(PATH, OTC):
        i, j, value, _ = line.split(b",")
        edge = int(i), int(j)
        if edge in scores or not -10 <= int(value) <= 10:
            raise ValueError("different ratings")
        scores[edge] = int(value)
    if len(scores) != 35592:
        raise ValueError("different edge count")
    yield create("bitcoin-otc", scores, 5881)


def download():
    if not PATH.exists():
        raw = subprocess.check_output(["curl", "--fail", "--silent", "--location", "--show-error",
                                       "--proto", "=https", "--max-time", "60", "--max-filesize",
                                       "1048576", URL])
        if sha256(raw).hexdigest() != OTC:
            raise ValueError("unexpected source hash")
        PATH.parent.mkdir(parents=True, exist_ok=True)
        with PATH.open("xb") as out:
            out.write(raw)


if __name__ == "__main__":
    import argparse
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--download", action="store_true", help="obtain OTC if missing")
    if parser.parse_args().download:
        download()
    for p in graphs():
        print(p.case, p.m, p.k, len(p.a)-p.a.count(0))
