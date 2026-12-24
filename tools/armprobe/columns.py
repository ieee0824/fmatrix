"""Compare signed bit-plane tables on a fresh right matrix in both ARM orders."""
import argparse
import csv
from dataclasses import dataclass
import functools
import gzip
import hashlib
from pathlib import Path
import random
import struct
import sys

if __package__:
    from . import probe, report
else:
    import probe
    import report


METHODS = dict(B="bytes", P="byte-pairs", U="unrolled", Q="unrolled-pairs", L="lowbit", V="vector",
               a="lut4", b="lut4-pairs", c="lut8", d="lut8-pairs",
               e="q32", f="q64", g="q96", i="band32", j="band64", k="band96", l="band-full",
               R="root", A="anchor", S="signed", D="dyadic", G="greedy",
               F="first", M="median", H="budget", K="levels",
               C="csr", Z="direct4", E="median4", I="budget4", J="levels4", X="except4")
LIMITS = dict(e=32, f=64, g=96, i=32, j=64, k=96)
TREES = frozenset("RASDGFMHK")
FOUR = frozenset("ZEIJX")
DUAL = {"t": 1, "u": 4, "v": 8, "w": 4}
MASK_GROUPS = {"1": 1, "4": 4, "5": 4, "8": 8, "9": 8, "r": 4} | DUAL
MASK_METHODS = {code: METHODS[code] for code in "UQLVCbdZ"}
MASK_METHODS.update({"1": "sparse-pairs", "4": "distinct4", "5": "basis4",
                     "8": "distinct8", "9": "basis8", "Y": "lowbit2",
                     "t": "dual-direct", "u": "dual4", "v": "dual8", "w": "dual4-half", "r": "memo4"})


def available(suite):
    return MASK_METHODS if suite.startswith("mask-") else METHODS


@functools.lru_cache(maxsize=2)
def public_rows(kind):
    root = Path(__file__).resolve().parents[2] / "build"
    if kind == "mnist":
        data = (root / "t10k-images-idx3-ubyte.gz").read_bytes()
        if hashlib.sha256(data).hexdigest() != "8d422c7b0a1c1c79245a5bcf07fe86e33eeafee792b84584aec276f5a2dbc4e6":
            raise ValueError("unexpected MNIST test image checksum")
        raw = gzip.decompress(data)
        if len(raw) != 16+10000*784 or struct.unpack_from(">4I", raw) != (2051, 10000, 28, 28):
            raise ValueError("invalid MNIST test images")
        return tuple(raw[i:i+784] for i in range(16, len(raw), 784))
    if kind != "chess":
        raise ValueError(kind)
    data = (root / "kr-vs-kp.data").read_bytes()
    if hashlib.sha256(data).hexdigest() != "70a5540902b4063d3977d3e820ac5b9fe5624eb5d93709eee5d50d7a94fca205":
        raise ValueError("unexpected chess checksum")
    domains = ["ft"] * 36
    domains[12], domains[14], domains[35] = "gl", "bnw", "nt"
    rows = []
    for row in csv.reader(data.decode("ascii").rstrip().splitlines()):
        if len(row) != 37 or any(len(x) != 1 for x in row[:36]):
            raise ValueError("invalid chess row")
        rows.append(tuple(2*d.index(v)//(len(d)-1)-1 for d, v in zip(domains, row)))
    if len(rows) != 3196:
        raise ValueError("incomplete chess data")
    return tuple(rows)


def public_pair(rows, kind, w, m, k, n):
    if min(m, k, n) < 1 or m+n > len(rows) or k != len(rows[0]):
        raise ValueError("public rows must be disjoint and use all features")
    a = [v for row in rows[:m] for v in row]
    x = [v for group in zip(*rows[-n:]) for v in group]
    if kind == "chess" and w == 2:
        return a, x
    if kind != "mnist" or w not in (1, 2, 4):
        raise ValueError("unsupported source or width")
    return [-((v*(1 << (w-1))+127)//255) for v in a], [v-128 for v in x]


def boundary(kind, m, k, rng):
    # The eight-position cases all have row sum -4. Larger panels
    # scramble the same positions jointly, add small weights and shift
    # all right components away from zero.
    q = min(k, 32)
    if k % q or q not in (8, 32):
        raise ValueError("boundary panel")
    base = [0, -1, -4, 4, -4, 1, 3, 2]
    pattern = {"at": [7, 7, 4, 0, 0, -6, -8, -8],
               "over": [7, 7, 5, 0, 0, -7, -8, -8],
               "levels": [7, 6, 5, 1, -1, -6, -8, -8],
               "outlier": [7, 6, 5, 1, -1, -6, -8, -8],
               "tied": [7, 6, 5, 1, -1, -6, -8, -8]}[kind]
    if q > 8:
        pattern += [1, -1]*12
    a, x = [], []
    for i in range(m):
        for _ in range(k//q):
            values = pattern.copy()
            if kind == "outlier" and i == 0 or kind == "tied" and i < 2:
                values = [7, -8]*(q//2)
            rng.shuffle(values)
            a.extend(values)
    for _ in range(k//q):
        order = list(range(q))
        if q > 8:
            rng.shuffle(order)
        for t in order:
            for j in range(4):
                v = base[(t+j) % 8] if t < 8 else 0
                x.append(v + (9+7*j if q > 8 else 0))
    return a, x


@dataclass(frozen=True)
class Case:
    w: int
    m: int
    k: int
    n: int
    kind: str = "full"

    @property
    def name(self):
        return f"{self.kind}-w{self.w}-{self.m}x{self.k}x{self.n}"

    def operands(self):
        # Same left matrix for a width, m, k, independent of the right kind.
        m, k, n, w = self.m, self.k, self.n, self.w
        limit = 1 << (w-1)
        rng = random.Random(91731 + (m << 22) + k*8 + w)
        if self.kind in ("chess", "mnist"):
            return public_pair(public_rows(self.kind), self.kind, w, m, k, n)
        if self.kind.startswith(("scatter", "cluster")):
            take = k // int(self.kind[7:])
            if take % 8 or k % 8:
                raise ValueError("incomplete sparse block")
            digits = list(range(-limit, 0)) + list(range(1, limit))
            pos = random.Random(3815+w*15+take)
            a = [0]*(m*k)
            for i in range(m):
                if self.kind.startswith("cluster"):
                    sites = [g*8+h for g in pos.sample(range(k//8), take//8) for h in range(8)]
                else:
                    sites = pos.sample(range(k), take)
                for t in sites:
                    a[i*k+t] = rng.choice(digits)
            right = random.Random(43671+k*31+n)
            return a, [right.randrange(-128, 128) for _ in range(k*n)]
        if self.kind in ("at", "over", "levels", "outlier", "tied"):
            return boundary(self.kind, m, k, rng)
        if self.kind in ("light", "wider"):
            q = 512 >> w
            pos, neg = {1: (0, 18), 2: (14, 14), 4: (7, 7)}[w]
            if k % q:
                raise ValueError("light panel")
            a = []
            for _ in range(m*(k//q)):
                row = [1]*pos + [-1]*neg + [0]*(q-pos-neg)
                if pos:
                    row[0], row[pos] = limit-1, -limit
                rng.shuffle(row)
                a.extend(row)
            r = 3 if self.kind == "light" else 13
            x = [rng.randrange(-r, r+1)+11*(j % 7)-50 for _ in range(k) for j in range(n)]
            return a, x
        a = [rng.randrange(-limit, limit) for _ in range(m*k)]
        rng = random.Random(5476 + k*29 + n)
        if self.kind == "edges":
            a[:k] = [-limit]*k
            x = [[-128, 127, -1, 0][j % 4] for _ in range(k) for j in range(n)]
        elif self.kind == "full":
            x = [rng.randrange(-128, 128) for _ in range(k*n)]
        elif self.kind == "small":
            x = [rng.randrange(-2, 3) for _ in range(k*n)]
        elif self.kind in ("offset", "jitter", "impulse"):
            x = []
            for t in range(k):
                base = rng.randrange(-64, 65)
                for j in range(n):
                    val = base + 13*j - 21
                    if j and self.kind == "jitter" and rng.randrange(16) == 0:
                        val += rng.choice((-1, 1))
                    if j and self.kind == "impulse" and t % 32 == 0:
                        val += (-1)**j
                    x.append(val)
        elif self.kind in ("near", "opposed", "scaled"):
            x = []
            for _ in range(k):
                base = rng.randrange(-126, 126)
                row = [base] + [base+rng.randrange(-1, 2) for _ in range(n-1)]
                if self.kind == "opposed":
                    row = [(-v if i % 2 else v) for i, v in enumerate(row)]
                if self.kind == "scaled":
                    base = rng.randrange(-111, 111)
                    row = [base] + [base+16*rng.randrange(-1, 2) for _ in range(n-1)]
                x.extend(row)
        else:
            raise ValueError(self.kind)
        return a, x

    def methods(self, selected, suite=""):
        ids = [key for key, name in available(suite).items() if (not selected or name in selected)
               and (key != "Y" or self.kind == "chess")
               and (key not in DUAL or self.n >= 4)
               and (key != "r" or self.w == 4)
               and (key != "V" or self.n == 1) and LIMITS.get(key, 0) < (512 >> self.w)
               and (key not in TREES or self.n >= 3) and (key not in FOUR or self.n >= 4)]
        if not ids:
            raise ValueError(f"no applicable methods in {self.name}")
        return ids

    def encode(self, ids):
        m, k, n = self.m, self.k, self.n
        a, x = self.operands()
        if k > 0x7fffffff >> (self.w+6) or min(m, k, n) < 1:
            raise ValueError(self.name)
        # Python integer arithmetic, without bit packing or panel boundaries.
        columns = [x[j::n] for j in range(n)]
        result = []
        for i in range(m):
            row = a[i*k:i*k+k]
            result.extend(sum(u*v for u, v in zip(row, col)) for col in columns)
        buf = bytearray(struct.pack("<6I", 0, m, k, n, self.w, len(ids)))
        buf.extend(struct.pack(f"<{len(ids)}I", *map(ord, ids)))
        buf.extend(v & 255 for v in a)
        buf.extend(v & 255 for v in x)
        buf.extend(bytes(-len(buf) % 4))
        buf.extend(struct.pack(f"<{len(result)}i", *result))
        struct.pack_into("<I", buf, 0, len(buf))
        return buf


def suites(name):
    if name == "mask-public":
        return suites("public")
    if name == "mask-fill":
        return [Case(w, m, 1024, n, f"{kind}{div}") for w in (1, 2, 4)
                for m in (64, 1024) for n in (1, 4) for div in (32, 8, 2, 1)
                for kind in ("scatter", "cluster") if div != 1 or kind == "scatter"]
    if name == "mask-edges":
        return [Case(w, 7, k, n, "edges") for w in (1, 2, 4)
                for k, n in ((1, 4), (129, 1), (257, 2), (258, 3), (1025, 5), (4097, 7))]
    if name == "public":
        return ([Case(2, m, 36, n, "chess") for m in (64, 2048) for n in (1, 4, 8)] +
                [Case(w, m, 784, n, "mnist") for w in (1, 2, 4)
                 for m in (128, 1024) for n in (1, 4)])
    if name == "edges":
        return [Case(w, 7, (512 >> w)+d, n, "edges")
                for w in (1, 2, 4) for d, n in ((-1, 1), (0, 2), (1, 3))]
    if name == "rows":
        return [Case(w, m, 256, n) for w in (1, 2, 4)
                for m in (8, 32, 128, 512, 2048) for n in (1, 2)]
    if name == "widths":
        return [Case(w, 257, 521, n) for w in (1, 2, 4) for n in (3, 8, 17)]
    if name == "long":
        return [Case(w, 1024, 4096, n) for w in (1, 2, 4) for n in (1, 2)]
    if name == "layout":
        return [Case(w, m, k, n) for w in (1, 2, 4)
                for m, k, n in ((257, 521, 7), (128, 4096, 2), (1024, 4096, 2))]
    if name == "related":
        return [Case(w, m, 256, n, kind) for w in (1, 2, 4)
                for m in (32, 512) for n in (3, 4)
                for kind in ("full", "small", "near", "opposed", "scaled")]
    if name == "tree-tails":
        return [Case(w, 73, 277, n, "near") for w in (1, 2, 4) for n in (5, 6, 7, 8, 11)]
    if name == "offsets":
        return [Case(w, m, 256, n, kind) for w in (1, 2, 4)
                for m in (32, 512, 2048) for n in (3, 4)
                for kind in ("full", "offset", "jitter", "impulse")]
    if name == "bounds":
        return [Case(4, m, k, 4, kind) for m in (32, 512, 2048) for k in (8, 256)
                for kind in ("at", "over", "levels", "outlier", "tied")]
    if name == "mass":
        return [Case(w, m, 256, n, kind) for w in (1, 2, 4)
                for m in (32, 512, 2048) for n in (4, 9) for kind in ("light", "wider")]
    raise ValueError(name)


def once(directory, pcs, suite, jobs, reverse, timeout):
    name = f"{suite}-{'reverse' if reverse else 'forward'}"
    payload = directory / (suite + ".bin")
    with payload.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", int(reverse)))
    rows = []

    def receive(words):
        for index, (case, ids) in enumerate(jobs, 1):
            if words(1) != (index,):
                raise AssertionError(f"guest load failed at {case.name}")
            for key in (ids[::-1] if reverse else ids):
                if words(1) != (ord(key),):
                    raise AssertionError(f"guest failed in {case.name} {key}")
                retained, work, prepare, fresh, bad, together, split, tables, exceptions = words(9)
                terms, cuts = words(2) if key in MASK_GROUPS else (0, 0)
                if bad or (key not in ("L", "Y") and fresh):
                    raise AssertionError(f"{case.name} {key}, mismatch {bad}, arena {fresh}")
                if (key in TREES | FOUR) != bool(tables and together+split):
                    raise AssertionError(f"{case.name} {key}, missing tree stats")
                if exceptions > together or (key != "X" and exceptions):
                    raise AssertionError(f"{case.name} {key}, bad exception count")
                for phase, arena in (("left", prepare), ("fresh", fresh)):
                    rows.append(dict(suite=suite, case=case.name, kind=case.kind,
                                     m=case.m, k=case.k, n=case.n, w=case.w,
                                     method=available(suite)[key], phase=phase,
                                     retained_B=retained, work_B=work, arena_B=arena,
                                     together=together, split=split, tables=tables, exceptions=exceptions))
                    if suite.startswith("mask-"):
                        rows[-1].update(terms=terms, cuts=cuts)

    counters = probe.boot(directory, pcs, name, payload, receive, timeout, shift=7 if reverse else 3)[3:]
    if len(counters) != len(rows):
        raise AssertionError(f"{name}: missing markers")
    for row, raw in zip(rows, counters):
        row.update(raw)
        report.counts(row)
        if row["phase"] == "fresh" and row["dst_write_B"] < 4*row["m"]*row["n"]:
            raise AssertionError("incomplete result")
    return sorted(rows, key=lambda row: (row["case"], row["method"], row["phase"]))


def measure(directory, pcs, suite, selected, timeout):
    jobs = [(case, case.methods(selected, suite)) for case in suites(suite)]
    if len({case.name for case, _ in jobs}) != len(jobs):
        raise ValueError("duplicate case")
    data = bytearray(struct.pack("<4I", 0x314c4f43, 0, len(jobs), 0))
    for case, ids in jobs:
        data.extend(case.encode(ids))
    if len(data) > 96 << 20:
        raise ValueError("payload too large")
    struct.pack_into("<I", data, 4, len(data))
    (directory / (suite + ".bin")).write_bytes(data)
    a, b = (once(directory, pcs, suite, jobs, order, timeout) for order in (False, True))
    if a != b:
        diff = next((f"{x} vs {y}" for x, y in zip(a, b) if x != y), "length")
        raise AssertionError(f"{suite}: order effect {diff}")
    elements = sum(c.m*c.n*len(ids) for c, ids in jobs)
    print(f"{suite}: {len(jobs)} cases, {len(a)//2} products, {elements} outputs "
          "per boot, both orders identical", file=sys.stderr)
    return a


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=["edges"])
    parser.add_argument("--methods", default="")
    parser.add_argument("--timeout", type=float, default=900)
    args = parser.parse_args()
    selected = set(args.methods.split(",")) if args.methods else set()
    if len({s.startswith("mask-") for s in args.suites}) != 1:
        parser.error("run mask suites separately (extra counters)")
    methods = available(args.suites[0])
    if not selected <= set(methods.values()):
        parser.error(f"choose from {list(methods.values())}")
    directory, pcs = probe.build(columns=True)
    writer = None
    for name in args.suites:
        data = measure(directory, pcs, name, selected, args.timeout)
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(data[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(data)
        sys.stdout.flush()


if __name__ == "__main__":
    main()
