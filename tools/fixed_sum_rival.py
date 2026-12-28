"""Verify fixed positive dictionaries without training or timing a processor."""
import argparse
from collections import Counter
from csv import DictReader
from fractions import Fraction as F
from hashlib import sha256
from itertools import combinations
from math import comb
from pathlib import Path
from random import Random
from struct import iter_unpack

ROOT = Path(__file__).resolve().parents[1]
BASE = ROOT / "results/row-order/arbor"
FIXTURES = ROOT / "build/row-groups-inputs"
K = 128
FULL = (1 << K)-1
EVEN = FULL//3
BANDS = dict(public=14, columns=7, pieces=12, held=9)
BYTE = {bytes((i >> j) & 1 for j in range(8)): i for i in range(256)}


def require(ok, msg):
    if not ok:
        raise ValueError(msg)


def read(path):
    with path.open() as f:
        return list(DictReader(f))


def bits(x):
    while x:
        yield (x & -x).bit_length()-1
        x &= x-1


class Plan:
    def __init__(self, name):
        self.name = name
        self.pairs = []
        self.masks = [1 << i for i in range(K)]

    def join(self, x, y):
        require(not (self.masks[x] & self.masks[y]), "overlap in a sum")
        self.pairs.append((min(x, y), max(x, y)))
        self.masks.append(self.masks[x] | self.masks[y])
        require(len(self.masks) <= 255, "dictionary budget")
        return len(self.masks)-1

    def check(self, mask):
        codes = list(self.encode(mask))
        used = 0
        for i in codes:
            require(not (used & self.masks[i]), "overlap between tokens")
            used |= self.masks[i]
        require(used == mask and len(codes) <= K, "wrong support")
        # Independent, simple bottom-up contraction in the specified order.
        active = set(bits(mask))
        for i, (x, y) in enumerate(self.pairs, K):
            if x in active and y in active:
                active.remove(x)
                active.remove(y)
                active.add(i)
        if self.name == "cycle6":
            require(len(codes) <= len(active), ("matching", mask))
        else:
            require(set(codes) == active, ("contraction", self.name, mask))
        return len(codes)


class Tri(Plan):
    def __init__(self, stride):
        super().__init__("tri"+str(stride))
        groups = []
        for start in range(0, 126, 3*stride):
            step = min(stride, (126-start)//3)
            groups.extend((x, x+step, x+2*step) for x in range(start, start+step))
        require(len(groups) == 42, "triangle count")
        self.groups = groups
        require(sorted(v for t in groups for v in t) == list(range(126)), "permutation")
        for i, j in ((0, 1), (0, 2), (1, 2)):
            for t in groups:
                self.join(t[i], t[j])
        self.join(126, 127)
        masks = Counter()
        self.rank = bytearray(128)
        for i, (a, b, c) in enumerate(groups):
            require(b-a == c-b, "stride")
            masks[b-a] |= 1 << a
            self.rank[a] = i
        self.parts = tuple(masks.items())

    def encode(self, x):
        used = 0
        for step, mask in self.parts:
            a, b, c = x & mask, (x >> step) & mask, (x >> (2*step)) & mask
            ab = a & b
            ac = a & c & ~ab
            bc = b & c & ~ab
            used |= (ab | ac) | ((ab | bc) << step) | ((ac | bc) << (2*step))
            for base, pair in ((128, ab), (170, ac), (212, bc)):
                for i in bits(pair):
                    yield base+self.rank[i]
        if x >> 126 == 3:
            used |= 3 << 126
            yield 254
        yield from bits(x ^ used)


class Adjacent(Plan):
    def __init__(self):
        super().__init__("adjacent")
        for i in range(127):
            self.join(i, i+1)

    def encode(self, x):
        # Greedy pairing from the low end of every run of ones. A carry
        # flips all candidate edges in the even-start runs in one addition.
        d = x & (x >> 1)
        pairs = d & ((d + (d & ~(d << 1) & EVEN)) ^ EVEN)
        yield from bits((x ^ pairs ^ (pairs << 1)) | (pairs << 128))


class Dyadic(Plan):
    def __init__(self):
        super().__init__("dyadic")
        ids = list(range(128))
        self.start = [0]
        while len(ids) > 1:
            self.start.append(len(self.masks))
            ids = [self.join(u, v) for u, v in zip(ids[::2], ids[1::2])]
        self.level = [7]+[(i & -i).bit_length()-1 for i in range(1, 128)]

    def encode(self, x):
        while x:
            i = (x & -x).bit_length()-1
            suffix = x >> i
            length = (suffix ^ (suffix+1)).bit_length()-1
            level = min(self.level[i], length.bit_length()-1)
            j = self.start[level]+(i >> level)
            yield j
            x ^= self.masks[j]


class Complete(Plan):
    def __init__(self):
        super().__init__("full32")
        self.group = []
        for w in [3]*24+[2]*28:
            i = len(self.group)
            ids = [None, i, i+1, self.join(i, i+1)]
            if w == 3:
                ids.extend([i+2, self.join(i, i+2), self.join(i+1, i+2),
                            self.join(ids[3], i+2)])
            self.group.extend([(i, len(ids)-1, ids)]*w)
        require(len(self.group) == 128 and len(self.pairs) == 124, "full blocks")

    def encode(self, x):
        while x:
            i, mask, ids = self.group[(x & -x).bit_length()-1]
            yield ids[(x >> i) & mask]
            x &= ~(mask << i)


class Cycle(Plan):
    """Post-hoc control for two adjacent three-way categorical choices."""
    def __init__(self):
        super().__init__("cycle6")
        for i in range(0, 126, 6):
            for delta in range(2):
                for j in range(3):
                    self.join(i+j, i+3+(j+delta) % 3)
        self.join(126, 127)
        valid = []
        for edges in range(64):
            covered = 0
            for i in bits(edges):
                covered |= self.masks[128+i]
            if covered.bit_count() == 2*edges.bit_count():
                valid.append((edges.bit_count(), edges, covered))
        self.codes = []
        for x in range(64):
            _, edges, covered = max(t for t in valid if t[2] & x == t[2])
            self.codes.append((x ^ covered) | (edges << 6))
        # Cross-check the 128-byte map with the longest run at each gap.
        for x, token in enumerate(self.codes):
            path = [0, 3, 2, 5, 1, 4]
            mask = "".join(str(x >> i & 1) for i in path)
            start = mask.find("0")
            runs = (mask[start:]+mask[:start]).split("0")
            require(token.bit_count() == sum((len(s)+1)//2 for s in runs), "cycle optimum")
        require(max(c.bit_count() for c in self.codes) == 3, "cycle worst case")

    def encode(self, x):
        for j in range(0, 126, 6):
            v = self.codes[x & 63]
            for i in bits(v & 63):
                yield j+i
            for i in bits(v >> 6):
                yield 128+j+i
            x >>= 6
        if x:
            yield (0, 126, 127, 254)[x]


def check_local(rho, p5, absence):
    # rho=P4/P3 and p5=P5/P3. For degree >=5, use the increment from
    # degree four. Check every possible pair of two-hop degree classes.
    credit = [0, 0, 0, (F(1, 3)-rho)/3, F(1, 4), F(1, 3)]
    require(2-4*rho+p5 >= 4*credit[4], "degree four")
    require(3-3*rho-F(4, 3) >= F(2, 3), "degree increments")
    for i in range(1, 6):
        for j in range(i, 6):
            if j < 5:
                require(absence(i+j-2)+credit[i]+credit[j] > F(1, 3), ("path", i, j))
            else:
                require(credit[j] >= F(1, 3), "large neighbour")
    for d in (2, 3, 4, 5):
        share = 3 if d == 2 else 2
        require(absence(d-2)+share*credit[d] >= F(share, 3), ("triangle", d))


def check_laws():
    # Worst-case endpoint for the continuous family. The discrete law
    # uses exact hypergeometric probabilities for every admissible degree.
    p = F(4, 15)
    check_local(p, p*p, lambda r: (1-p)**r)
    for d in range(3, 37):
        pj = [F(comb(d, j), comb(128, j)) for j in range(129)]
        check_local(pj[4]/pj[3], pj[5]/pj[3],
                    lambda r: F(comb(128-d, r), comb(125, r)))
        beta = pj[2]-4*pj[3]/3
        require(all((s-1)*pj[s] < beta for s in range(3, 129)), "large supports")
        require(128*2*pj[3]/3+127*beta == 127*pj[2]-84*pj[3], "equality")
    print("exact local inequalities, Bernoulli endpoint and 34 fixed weights")


def check_five():
    # Four masks selected from every nontrivial subset, with no restriction
    # on their construction. Dynamic programming allows every disjoint cover.
    sets = [i for i in range(32) if i.bit_count() >= 2]
    count = equals = 0
    for pairs in combinations(sets, 4):
        gain = [0]*32
        histogram = [0]*6
        for x in range(1, 32):
            gain[x] = max((s.bit_count()-1+gain[x ^ s] for s in pairs if s & x == s), default=0)
            histogram[x.bit_count()] += gain[x]
        # p=4*t/(1+15*t) covers the relevant interval. Subtract the
        # candidate from 4p^2-2p^3 and clear the denominator (1+15t)^5.
        diff = []
        for d in range(2, 6):
            target = 64*comb(3, d-2)*15**(d-2)
            if d >= 3:
                target -= 128*comb(2, d-3)*15**(d-3)
            got = sum(histogram[j]*4**j*comb(5-j, d-j)*11**(d-j) for j in range(2, d+1))
            diff.append(target-got)
        require(min(diff) >= 0, ("five columns", pairs, diff))
        if not any(diff):
            equals += 1
            require(all(x.bit_count() == 2 for x in pairs) and
                    any(all(x == y or not x & y for y in pairs) for x in pairs), "extremizer")
        count += 1
    require(count == 14950 and equals == 10, "five-column coverage")
    print("five-column dictionaries", count, "equal polynomials", equals)


def check_encoders(plans):
    rng = Random(202612281201)
    samples = [0, FULL]+[1 << j for j in range(128)]+[rng.getrandbits(128) for _ in range(256)]
    for plan in plans:
        require(len(set(plan.masks)) == len(plan.masks), "duplicate sum")
        for x in samples:
            plan.check(x)
        require(all(plan.check(x) == 1 for x in plan.masks), "unattainable sum")
    tri = plans[0]
    for i, j, k in tri.groups:
        for t in range(8):
            x = sum(1 << v for z, v in enumerate((i, j, k)) if (t >> z) & 1)
            require(tri.check(x) == (t.bit_count()+1)//2, "triangle optimum")
    for name, mask in (("full", FULL), ("every42", 1 | (1 << 42)),
                       ("one_pair", 3), ("one_block", 7), ("every3", 9),
                       ("cycle_shift", 17), ("cycle_miss", 33)):
        print(name, *(p.check(mask) for p in plans))
    cycle = plans[-1]
    require(sum(2-cycle.check((1 << i) | (1 << j))
                for i in range(3) for j in range(3, 6)) == 6, "one-hot saving")
    require(sum(3-plans[2].check((1 << i) | (1 << j) | (1 << k))
                for i in range(3) for j in range(3, 6) for k in range(6, 9)) == 21, "one-hot triple")


def encode4(v):
    # Compare the exact 4-lane answer as a single integer. Use base 2^20
    # so differences of true signed lane values cannot carry into a neighbour.
    return sum(x << (20*i) for i, x in enumerate(v))


def inputs(r):
    frame = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
    n = int(r["m"])
    end = 64+128*n
    left, right, want = frame[64:end], frame[end:end+512], frame[end+512:end+512+16*n]
    require(sha256(left+right).hexdigest() == r["inputs"] and
            sha256(want).hexdigest() == r["answer"], "fixture digest")
    counts, answers = Counter(), {}
    for i, target in zip(range(0, len(left), 128), iter_unpack("<4i", want), strict=True):
        x = int.from_bytes(bytes(BYTE[left[j:j+8]] for j in range(i, i+128, 8)), "little")
        counts[x] += 1
        require(all(-16384 <= v <= 16256 for v in target), "lane range")
        expected = encode4(target)
        require(answers.setdefault(x, expected) == expected, "inconsistent output")
    base = sum(1 << j for j in range(128) if 2*left[j::128].count(1) > n)
    require(sum(counts.values()) == n, "row count")
    return counts, answers, [encode4(b) for b in iter_unpack("<4b", right)], base


def measure(inputs, plan, base):
    counts, want, right, _ = inputs
    bias = sum(right[i] for i in bits(base))
    values = [-v if (base >> i) & 1 else v for i, v in enumerate(right)]
    for i, j in plan.pairs:
        values.append(values[i]+values[j])
    total = odds = largest = 0
    for x, repeat in counts.items():
        mask = x ^ base
        y, seen, n = bias, 0, 0
        for i in plan.encode(mask):
            term = plan.masks[i]
            if seen & term:
                raise ValueError("overlap")
            seen |= term
            y += values[i]
            n += 1
        require(seen == mask and y == want[x], ("decode", plan.name))
        total += repeat*n
        odds += repeat*(n & 1)
        largest = max(largest, n)
    return total, odds, largest


def report(plans, detail):
    rows = read(BASE/"cases.csv")
    learned = {(r["case"], r["method"]): int(r["terms"]) for r in read(BASE/"plans.csv")}
    data = []
    for r in rows:
        band = r["band"]
        band = "pieces" if band.startswith("piece") else band if band in BANDS else "held"
        inp = inputs(r)
        for origin, base in (("zero", 0), ("majority", inp[-1])):
            ref = learned[r["case"], "center" if origin == "majority" else "positive"]
            item = {p.name: measure(inp, p, base) for p in plans}
            data.append((band, r["source"], int(r["m"]), origin, ref, item))
            if detail:
                print(r["source"], origin, ref, *(t[0] for t in item.values()))
    require(Counter(x[0] for x in data[::2]) == BANDS, "cohorts")
    for band, count in {**BANDS, "uci": 7, "mnist": 7, "few": 3}.items():
        for origin in ("zero", "majority"):
            sel = [x for x in data if x[3] == origin and (x[0] == band or
                   x[1].startswith(("corpus-"+band+"-", "held-"+band+"-")))]
            require(len(sel) == count, "roster")
            m = sum(x[2] for x in sel)
            print(band, origin, m, "trained", sum(x[4] for x in sel))
            for p in plans:
                vals = [x[-1][p.name] for x in sel]
                totals = [sum(c) for c in zip(*vals)]
                saved = [x[-1]["adjacent"][0]-x[-1][p.name][0] for x in sel]
                print(p.name, totals[0], totals[1], max(v[2] for v in vals),
                      "wins/losses vs adjacent", sum(v > 0 for v in saved), sum(v < 0 for v in saved),
                      "bias scan only", 13*m+6*totals[0]-totals[1])
    print("outputs per plan and orientation", sum(x[2] for x in data[::2])*4)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="verify all 42 local matrices and outputs")
    cli.add_argument("--detail", action="store_true", help="show each input in the fixture run")
    args = cli.parse_args()
    check_laws()
    check_five()
    plans = [Tri(42), Tri(1), Tri(3), Tri(4), Adjacent(), Dyadic(), Complete(), Cycle()]
    print("methods", *(p.name for p in plans))
    check_encoders(plans)
    if args.fixtures:
        report(plans, args.detail)
