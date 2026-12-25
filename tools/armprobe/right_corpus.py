"""Recreate four held-out sparse inputs. Download only by explicit request."""
import argparse
from array import array
import gzip
from hashlib import sha256
import io
from pathlib import Path
from random import Random
import subprocess
import tarfile

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc


ROOT = Path(__file__).resolve().parents[2] / "build" / "rightmost-inputs"
HB = "https://suitesparse-collection-website.herokuapp.com/MM/HB/"
SNAP = "https://snap.stanford.edu/data/"
FILES = {
    "lock-700": (700, 22175, HB+"lock_700.tar.gz",
                 "3b9647579139e981208b60e48ed9911bff0f3db9d88f068fc206c13221322414"),
    "can-1072": (1072, 12444, HB+"can_1072.tar.gz",
                 "5c8d345e48606a09652463c08903aa45403bad246a0176741778cf427c211e1c"),
    "email-eu-core": (1005, 25571, SNAP+"email-Eu-core.txt.gz",
                      "4b47acdb80197b085fe63c819c357ae488131ee904ed93d1b219a68b0f9e245f"),
    "bitcoin-alpha": (3783, 24186, SNAP+"soc-sign-bitcoinalpha.csv.gz",
                      "3a178611b9c2f39c9a0dc75936f28557317f1733319b49da4838232b3757cd76"),
}


def source(name, download=False, root=ROOT):
    _, _, url, digest = FILES[name]
    path = root / url.rsplit("/", 1)[-1]
    if path.exists():
        data = path.read_bytes()
    elif download:
        data = subprocess.check_output(["curl", "--fail", "--silent", "--location", "--show-error",
                                        "--proto", "=https", "--max-time", "60", "--max-filesize",
                                        "1048576", url])
    else:
        raise FileNotFoundError(f"missing {name}, run python3 tools/armprobe/right_corpus.py --download")
    if sha256(data).hexdigest() != digest:
        raise ValueError(f"unexpected source hash for {name}")
    if download and not path.exists():
        root.mkdir(parents=True, exist_ok=True)
        with path.open("xb") as out:
            out.write(data)
    return data


def triangle(name, data, m):
    # The two Matrix Market files store just one triangle of a
    # symmetric binary matrix, including the stored diagonal entries.
    stem = name.replace("-", "_")
    with tarfile.open(fileobj=io.BytesIO(data), mode="r:gz") as archive:
        with archive.extractfile(f"{stem}/{stem}.mtx") as rows:
            if rows.readline().split() != b"%%MatrixMarket matrix coordinate pattern symmetric".split():
                raise ValueError("unexpected Matrix Market format")
            records = (row for row in rows if not row.startswith(b"%"))
            h, w, count = map(int, next(records).split())
            if (h, w) != (m, m):
                raise ValueError("matrix shape")
            for row in records:
                i, j = map(int, row.split())
                yield i-1, j-1, 1
                if i != j:
                    yield j-1, i-1, 1
                count -= 1
            if count:
                raise ValueError("matrix length")


def edges(name, data, m):
    if FILES[name][2].startswith(HB):
        yield from triangle(name, data, m)
        return
    rows = gzip.decompress(data).splitlines()
    if name == "email-eu-core":
        for row in rows:
            i, j = map(int, row.split())
            yield i, j, 1
        return
    ratings = [tuple(map(int, row.split(b","))) for row in rows]
    ids = sorted({node for row in ratings for node in row[:2]})
    if len(ids) != m:
        raise ValueError("incorrect number of vertices")
    rank = {v: i for i, v in enumerate(ids)}
    for i, j, value, _ in ratings:
        if not -10 <= value <= 10:
            raise ValueError("rating outside published range")
        yield rank[i], rank[j], value


def problem(name, download=False):
    m, nnz = FILES[name][:2]
    k = (m+3) & ~3
    a = array("b", [0]) * (m*k)
    source_nodes, dest_nodes = set(), set()
    for i, j, v in edges(name, source(name, download), m):
        if not (0 <= i < m and 0 <= j < m and v) or a[i*k+j] != 0:
            raise ValueError("invalid, empty or repeated entry")
        a[i*k+j] = v
        source_nodes.add(i)
        dest_nodes.add(j)
        nnz -= 1
    # lock_700 has nine empty rows and columns. Preserve them.
    if nnz or len(source_nodes | dest_nodes) != (691 if name == "lock-700" else m):
        raise ValueError("unexpected input counts")
    b = array("b", Random(2704+k).randbytes(m*4))
    b.extend([0]*((k-m)*4))
    return pc.Problem(name, m, k, 4, a, b)


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--download", action="store_true")
    args = parser.parse_args()
    for name in FILES:
        p = problem(name, args.download)
        print(name, p.m, p.k, FILES[name][1], sha256(p.a).hexdigest())
