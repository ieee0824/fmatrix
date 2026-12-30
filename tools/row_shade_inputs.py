"""Screen all image tiles before running any layout comparisons."""
from argparse import ArgumentParser
from array import array
from gzip import decompress
from hashlib import sha256
from pathlib import Path
from random import Random
from struct import unpack
from urllib.request import urlopen

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
import row_peel_arm as peel
import row_jump_arm as jump

ROOT = peel.ROOT.parent/"shade"
DEST = ROOT/"eligibility.csv"
BUILD = Path(__file__).resolve().parents[1]/"build"
# Only the test images. Byte counts and hashes from TFDS, see experiment notes.
SOURCES = {
    "fashion": ("https://raw.githubusercontent.com/zalandoresearch/fashion-mnist/master/data/fashion/t10k-images-idx3-ubyte.gz",
                 4422102, "346e55b948d973a97e58d2351dde16a484bd415d4595297633bb08f03db6a073"),
    "kmnist": ("https://codh.rois.ac.jp/kmnist/dataset/kmnist/t10k-images-idx3-ubyte.gz",
                3041136, "edd7a857845ad6bb1d0ba43fe7e794d164fe2dce499a1694695a792adfac43c5"),
}
HEIGHTS = (10000, 4096, 2048, 1024)


def source(name, fetch):
    url, size, digest = SOURCES[name]
    path = BUILD/(name+"-t10k-images-idx3-ubyte.gz")
    if fetch and not path.exists():
        with urlopen(url, timeout=60) as response:
            require(response.geturl().startswith("https://"), "test image redirect")
            raw = response.read(size+1)
        require(len(raw) == size and sha256(raw).hexdigest() == digest, "download hash")
        BUILD.mkdir(exist_ok=True)
        with path.open("xb") as f:
            f.write(raw)
    raw = path.read_bytes()
    require(len(raw) == size and sha256(raw).hexdigest() == digest, "test images "+name)
    data = decompress(raw)
    require(unpack(">4I", data[:16]) == (2051, 10000, 28, 28) and len(data) == 16+7840000, "IDX3")
    return data[16:]


def tiles(fetch=False):
    table = bytes([0]*128+[1]*128)
    for name in SOURCES:
        data = source(name, fetch).translate(table)
        for j in range(7):
            width = min(128, 784-128*j)
            left = b"".join(data[i:i+width].ljust(128, b"\0") for i in range(j*128, len(data), 784))
            require(len(left) == 1280000, "tile dimensions")
            yield name, j, left


def inspect(name, tile, left):
    lookup = peel.sf.trio.REVERSE
    words = [int.from_bytes(bytes(lookup[left[j:j+8]] for j in range(i, i+128, 8)), "little")
             for i in range(0, len(left), 128)]
    for m in HEIGHTS:
        cores, _, sizes = peel.partition(words[:m], "prefix16")
        zeros = [sum(not (x & mask) for x in words[:m]) for mask in cores]
        d = zeros.index(max(zeros)) if len(cores) > 1 and max(zeros) else -1
        hosts = len(cores)-int(d >= 0)
        yield dict(case=f"shade-{name}-{tile}-{m}", source=name, tile=tile, m=m,
                   nnz=sum(x.bit_count() for x in words[:m]), groups=len(cores),
                   sizes=" ".join(map(str, sizes)), zeros=" ".join(map(str, zeros)),
                   drop=d, hosts=hosts, eligible=int(hosts == 9),
                   left_sha256=sha256(left[:128*m]).hexdigest())


def select(rows):
    rows = iter(rows)
    chosen = {}
    for name in SOURCES:
        for tile in range(7):
            used = False
            for m in HEIGHTS:
                r = next(rows)
                key = f"shade-{name}-{tile}-{m}"
                require((r["case"], r["source"], int(r["tile"]), int(r["m"])) == (key, name, tile, m), "tile order")
                zeros, sizes = (list(map(int, r[k].split())) for k in ("zeros", "sizes"))
                n = int(r["groups"])
                require(len(zeros) == len(sizes) == n and 1 <= n <= 16 and all(
                    0 <= z <= m and 1 <= q <= 256 and z+q <= m+1 for z, q in zip(zeros, sizes)), "groups")
                d = max(range(n), key=zeros.__getitem__) if n > 1 and any(zeros) else -1
                eligible = n-int(d >= 0) == 9
                require(int(r["drop"]) == d and int(r["hosts"]) == n-int(d >= 0) and
                        int(r["eligible"]) == eligible, "shape predicate")
                accept = int(eligible and not used)
                require(int(r.get("selected", accept)) == accept, "selection drift")
                r["selected"] = accept
                if accept:
                    chosen[key] = r
                    used = True
    require(next(rows, None) is None, "extra tile")
    return chosen


def fixtures():
    chosen = select(read(DEST))
    rng = Random(2026122821)
    rhs = array("b", [-128, 127]+[rng.randrange(-128, 128) for _ in range(510)])
    FIXTURES.mkdir(parents=True, exist_ok=True)
    for name, tile, full in tiles():
        for c, r in chosen.items():
            if (name, tile) != (r["source"], int(r["tile"])):
                continue
            m = int(r["m"])
            left = full[:128*m]
            require(sha256(left).hexdigest() == r["left_sha256"], "changed tile "+c)
            raw = bytes(peel.sf.corpus.ref.binary_frame(m, left, rhs))
            path = FIXTURES/(c+".pmm1")
            if not path.exists():
                path.write_bytes(raw)
            require(path.read_bytes() == raw, "changed fixture "+c)
            count = peel.sf.trio.measure_case(c, name, raw, m, 128)
            require(int(count["nnz"]) == int(r["nnz"]), "tile count "+c)
            case = dict({k: count[k] for k in jump.KEYS}, band=name)
            yield case, peel.sf.raw_words(case, raw)


def main():
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("--fetch", action="store_true", help="download missing test images with hash verification")
    ap.add_argument("--check", action="store_true")
    ap.add_argument("--offline", action="store_true")
    args = ap.parse_args()
    require(not args.offline or args.check and not args.fetch, "use --offline --check alone")
    rows = read(DEST) if args.offline else [r for item in tiles(args.fetch) for r in inspect(*item)]
    picked = select(rows)
    output(DEST, rows, args.check)
    print(len(rows), "tile sizes,", sum(int(x["eligible"]) for x in rows), "eligible,", len(picked), "retained")
    print(*picked, sep="\n")


if __name__ == "__main__":
    main()
