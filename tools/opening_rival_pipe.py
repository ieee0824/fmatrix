"""Verify a one-pass transposed binary lookup. No timing or board access."""
from argparse import ArgumentParser
from csv import DictReader
from hashlib import sha256
from itertools import combinations_with_replacement
from pathlib import Path
from random import Random
from struct import iter_unpack, unpack_from

ROOT = Path(__file__).resolve().parents[1]
PLANS = ((4,)*8, (5,)*4+(4,)*3, (6,)*2+(4,)*5, (6,)*2+(5,)*4,
         (6,)*4+(4,)*2, (6,)*3+(7,)*2, (7,)*4+(4,))


def entries(w):
    return 4 << w


def price(widths):
    # Group equal widths contiguously. A common mask is set once outside
    # the row loop. Otherwise, set one mask at the start of each run.
    masks = len(set(widths)) if len(set(widths)) > 1 else 0
    return (sum(2*w+18+(w > 4) for w in widths)+masks, 8*sum(map(entries, widths)))


def frontier():
    costs = {}
    for n in range(5, 9):
        for p in combinations_with_replacement(range(4, 8), n):
            if sum(p) == 32:
                costs[p] = price(p)
    keep = {p for p, (n, size) in costs.items() if not any(
        i <= n and b <= size and (i, b) != (n, size) for i, b in costs.values())}
    assert keep == {tuple(sorted(p)) for p in PLANS}


def table(b, widths):
    """Build two pairs of tables per group directly in physical order."""
    data = []
    source = 0
    for w in widths:
        for u in range(4):
            values = [(0, 0, 0, 0)]
            for j in range(w):
                row = b[source+4*j+u]
                values += [tuple(a+d for a, d in zip(v, row)) for v in values]
            data.extend(reversed(values) if u & 1 else values)
        source += 4*w
    assert source == len(b)
    return data


def addresses(v, w):
    # Byte offsets. A rejected input must be safe even before the OR check.
    mask = 8*((2 << w)-1)
    return mask & (v << 3), mask & ~(v >> 5), mask & (v >> 13), mask & ~(v >> 21)


def scan(words, data, widths):
    p = start = check = 0
    a = b = c = d = 0
    for w in widths:
        value = 0
        for j in range(w):
            x = words[p+j]
            check |= x
            value |= x << j
        value &= 0xffffffff
        lo, hi, lo2, hi2 = addresses(value, w)
        pair = start+(2 << w)
        for k in (start+lo//8, start+hi//8, pair+lo2//8, pair+hi2//8):
            x, y, z, t = data[k]
            a += x
            b += y
            c += z
            d += t
        p += w
        start += entries(w)
    assert p == len(words) and start == len(data)
    return (a, b, c, d), bool(check & 0xfefefefe)


def validate():
    # A complete byte, and the companion halfword multiply for natural order.
    for i in range(256):
        a, b = unpack_from("<II", bytes(i >> j & 1 for j in range(8)))
        v = a | b << 4
        pair = (v & 65535)*0x81 + (v >> 16)*0x204
        assert (pair >> 7) & 255 == i
        assert (pair >> 4) & 120 == 8*(i & 15)
        assert (pair >> 8) & 120 == 8*(i >> 4)
    # The address for a lane reads exactly its own byte. Sweep all byte
    # values at every position, with all other bits both clear and set.
    for w in range(4, 8):
        for lane in range(4):
            for x in range(256):
                for background in (0, 0xffffffff):
                    v = (background & ~(255 << (8*lane))) | x << (8*lane)
                    off = addresses(v, w)[lane]
                    assert off % 8 == 0 and 0 <= off < (16 << w)
                    if x < 1 << w:
                        index = (2 << w)-1-x if lane & 1 else x
                        assert off == 8*index
    rng = Random(2026122809)
    for widths in PLANS:
        assert sum(widths) == 32
        b = [(-128, 127, rng.randrange(-128, 128), rng.randrange(-128, 128))
             for _ in range(128)]
        data = table(b, widths)
        for x in [0, (1 << 128)-1]+[1 << j for j in range(128)]+[rng.getrandbits(128) for _ in range(256)]:
            left = bytes(x >> i & 1 for i in range(128))
            want = tuple(sum(v*y for v, y in zip(left, lane)) for lane in zip(*b))
            assert scan(unpack_from("<32I", left), data, widths) == (want, False)
        for i in range(128):
            for invalid in (2, 4, 8, 16, 32, 64, 128, 255):
                raw = bytearray([1]*128)
                raw[i] = invalid
                assert scan(unpack_from("<32I", raw), data, widths)[1]
    # Minimum capacity over all five-group splits under the bit-7 guard.
    choices = [p for p in combinations_with_replacement(range(1, 8), 5) if sum(p) == 32]
    assert min((sum(map(entries, p)), p) for p in choices) == (1792, (6, 6, 6, 7, 7))
    frontier()


class Issue:
    """In-order integer issue, ideal L1 hits. Only TRM chapter 16 data hazards."""
    def __init__(self):
        self.tick = self.n = self.bus = 0
        self.ready = [-1]*15  # inputs already available to an early reader

    def op(self, reads=(), early=(), writes=(), issue=1, memory=0):
        t = max([self.tick, self.bus if memory else 0] +
                [self.ready[r] for r in reads] + [self.ready[r]+1 for r in early])
        if memory:
            self.bus = t+memory
        for r, latency in writes:
            self.ready[r] = t+latency
        self.tick = t+issue
        self.n += 1

    def alu(self, dst, *src, shift=None):
        self.op(src, () if shift is None else (shift,), ((dst, 1),))

    def ldm(self, regs, unaligned=False):
        delays = tuple((r, 3+(j+int(unaligned))//2) for j, r in enumerate(regs))
        self.op(early=(1,), writes=delays+((1, 1),), memory=delays[-1][1]-2)

    def ldrd(self, pair, offset):
        self.op(early=(2, offset), writes=((pair, 3), (pair+1, 3)), memory=1)

    def acc(self, pair):
        for j in (0, 1):
            self.alu(8+j, 8+j, pair+j)

    def natural(self, half=False):
        self.ldm((4, 5))
        self.alu(3, 3, 4)
        self.alu(3, 3, 5)
        self.alu(4, 4, shift=5)
        self.op(early=(4, 12), writes=((4, 3 if half else 4),), issue=1 if half else 2)
        for _ in range(2):
            self.alu(5, 11, shift=4)
            self.ldrd(6, 5)
            self.alu(2, 2)
            self.acc(6)

    def transposed(self, width, unaligned):
        # First three ALU instructions finish the preceding group. Its
        # last LDRD appears at the end of the same repeating schedule.
        self.ldm((4, 5, 12, 14), unaligned)
        self.alu(2, 2)
        self.acc(6)
        self.alu(3, 3, 4)
        self.alu(3, 3, 5)
        self.alu(4, 4, shift=5)
        extra = tuple(range(5, width+1))
        if extra:
            self.ldm(extra, unaligned)
        self.alu(3, 3, 12)
        self.alu(12, 4, shift=12)
        for r in (14,)+extra:
            self.alu(12, 12, shift=r)
            self.alu(3, 3, r)
        self.alu(4, 11, shift=12)
        self.alu(14, 11, shift=12)
        self.ldrd(6, 4)
        self.ldrd(4, 14)
        self.alu(2, 2)
        self.alu(14, 11, shift=12)
        self.alu(12, 11, shift=12)
        self.acc(6)
        self.ldrd(6, 14)
        self.acc(4)
        self.acc(6)
        self.ldrd(6, 12)


def check_issue():
    for half in (False, True):
        model = Issue()
        model.natural(half)
        assert (model.n, model.tick) == (15, 25 if half else 26)
    for widths in PLANS:
        for start in (0, 1):
            model = Issue()
            word = start
            # Repeat twice to include every transition at least once.
            for w in widths*2:
                model.transposed(w, word & 1)
                word += w
            assert model.tick == model.n == 2*sum(2*w+18+(w > 4) for w in widths)
        n, size = price(widths)
        print("widths", widths, "table bytes", size, "with mask changes", n,
              "periodic instructions", model.n//2, "ideal issue", model.tick//2)


def fixtures():
    total = 0
    with (ROOT / "results/row-order/opening/cases.csv").open() as src:
        cases = list(DictReader(src))
    assert len(cases) == 27
    for case in cases:
        frame = (ROOT / "build/row-groups-inputs" / (case["case"]+".pmm1")).read_bytes()
        m = int(case["m"])
        end = 64+128*m
        answers = frame[end+512:end+512+16*m]
        assert sha256(frame[64:end+512]).hexdigest() == case["inputs"]
        assert sha256(answers).hexdigest() == case["answer"]
        b = list(iter_unpack("<4b", frame[end:end+512]))
        for widths in PLANS:
            data = table(b, widths)
            rows = iter_unpack("<32I", frame[64:end])
            for row, want in zip(rows, iter_unpack("<4i", answers), strict=True):
                assert scan(row, data, widths) == (want, False)
                total += 1
    print(len(cases), "inputs,", total, "four-lane rows checked")


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("assertions must be enabled")
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    validate()
    check_issue()
    if args.fixtures:
        fixtures()
