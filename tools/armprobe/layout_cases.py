"""Fixed-width block experiments with equal-product alignment and sparsity controls."""
from dataclasses import dataclass
import hashlib
import random
import struct

if __package__:
    from .columns import public_pair, public_rows
else:
    from columns import public_pair, public_rows


SUITES = ("edges", "density", "permutation", "align", "conflicts", "shapes", "images")
LAYOUTS = ("separate", "inline", "padded", "bytes", "unrolled", "index", "signed", "natural")
INDEX_SUITES = ("edges", "density", "permutation", "compact", "shapes", "images", "constants")
MASK_SUITES = ("edges", "density", "permutation", "shapes", "images", "constants", "boundaries",
               "partials")
MASK_START = 1 << 14
MASK_LAYOUTS = ("view8", "blocks8", "blocks4", "csr", "armcsr")
DENSE = (4, 3, 0, 1, 2, 8, 9, 10)
OFFSETS = (4, 3) + tuple((offset << 4) | index for offset in range(8)
                         for index in (0, 1, 2, 8, 9, 10))
SHIFTS = (0, 1, 7, 16, 32, 64, 96, 127)
CONFLICTS = tuple((shift << 7) | index for shift in SHIFTS for index in (3, 0, 8, 16, 24))
MAGIC = 0x3154424c
INDEX_MAGIC = 0x3254424c


def indexed_codes(suite, signed):
    codes = (4, 3, 7, 0, 8, 5) + ((6,) if signed else ())
    if suite == "compact":
        codes += tuple(base+16*q for q in range(1, 8) for base in (8, 5))
    return codes


def mask_codes(signed):
    return (7, 5, MASK_START, MASK_START+1, MASK_START+3) + ((6, MASK_START+2) if signed else ())


@dataclass
class Problem:
    name: str
    m: int
    k: int
    left: list
    right: list
    codes: tuple = DENSE

    def encode(self, aligned=False, bitmap=False):
        if len(self.left) != self.m*self.k or len(self.right) != self.k:
            raise ValueError("wrong operand size")
        if len(set(self.codes)) != len(self.codes):
            raise ValueError("duplicate method")
        a = struct.pack(f"<{len(self.left)}b", *self.left)
        x = struct.pack(f"<{self.k}b", *self.right)
        want, nonflat, constant, occupied = [], 0, 0, 0
        for i in range(self.m):
            row = self.left[i*self.k:(i+1)*self.k]
            want.append(sum(v*w for v, w in zip(row, self.right, strict=True)))
            if bitmap:
                occupied += sum(bool(any(row[j:j+2048])) for j in range(0, len(row), 2048))
            for h in range(0, self.k, 64):
                b = row[h:h+64]
                span = max(b)-min(b)
                if span > 15:
                    raise ValueError("invalid four-bit span")
                nonflat += int(span != 0)
                constant += int(span == 0 and b[0] != 0)
        dst = struct.pack(f"<{self.m}i", *want)
        size = 16 + len(self.codes)*4 + len(a)+len(x)+len(dst)
        begin = (-(16+4*len(self.codes))) % 32 if aligned else 0
        end = (-(size+begin+(-size % 4))) % 32 if aligned else 0
        payload = struct.pack("<4I", ((size+3) & ~3)+begin+end, self.m, self.k, len(self.codes))
        payload += struct.pack(f"<{len(self.codes)}I", *self.codes) + bytes(begin)
        payload += a + x + bytes(-size % 4) + dst + bytes(end)
        meta = dict(case=self.name, m=self.m, k=self.k, blocks=self.m*((self.k+63)//64),
                    nonflat=nonflat, nnz=len(a)-a.count(0), inputs=hashlib.sha256(a+x).hexdigest(),
                    answer=hashlib.sha256(dst).hexdigest())
        if aligned:
            meta.update(constant=constant, signed=int(min(self.left) >= -8 and max(self.left) <= 7))
        if bitmap:
            meta.update(occupied=occupied)
        return payload, meta


def full(m, k, codes=DENSE):
    rng = random.Random(12417*k + m)
    return Problem(f"dense-{m}x{k}", m, k, [rng.getrandbits(4)-8 for _ in range(m*k)],
                   [rng.getrandbits(8)-128 for _ in range(k)], codes)


def density(live):
    """Exactly live active (not constant) blocks out of 32 per row."""
    rng = random.Random(4056)
    left = []
    for _ in range(128):
        flags = [i < live for i in range(32)]
        rng.shuffle(flags)
        for flag in flags:
            block = [rng.getrandbits(4)-8 for _ in range(62)]
            left.extend([-8, 7] + block if flag else [0]*64)
    return Problem(f"live-{live:02}", 128, 2048, left, [rng.getrandbits(8)-128 for _ in range(2048)])


def permute(name, k=2048, m=96, codes=DENSE):
    """Move both factors together. All four positions produce the same dot products."""
    rng = random.Random(m*401 + k)
    count = k//64
    if k % 128:
        raise ValueError("permutation requires a whole number of pairs of blocks")
    x = [rng.getrandbits(8)-128 for _ in range(k)]
    at = list(range(count))
    if name == "alternating":
        at = [v for i in range(count//2) for v in (i, i+count//2)]
    elif name == "shuffled":
        random.Random(k+7151).shuffle(at)
    elif name not in ("grouped", "scattered"):
        raise ValueError(name)
    perm = [64*i+t for i in at for t in range(64)]
    if name == "scattered":
        perm = [v for i in range(k//2) for v in (i, i+k//2)]
    a = []
    for _ in range(m):
        # No accidental zero within active blocks.
        row = [rng.randrange(-7, 8) or -8 for _ in range(k//2)] + [0]*(k//2)
        a.extend(row[j] for j in perm)
    return Problem(f"{name}-{m}x{k}", m, k, a, [x[j] for j in perm], codes)


def problems(suite):
    if suite == "edges":
        for k in (1, 2, 7, 8, 15, 31, 63, 64, 65, 129, 191):
            yield full(7, k)
        yield Problem("extremes", 5, 131071, [-128]*131071 + [127]*131071 +
                      [0]*131071 + ([-128, -113]*65536)[:-1] + ([112, 127]*65536)[:-1],
                      [-128]*131071)
        yield Problem("steps", 23, 413, [((i*7+j//64*32)%256)-128 for i in range(23)
                                      for j in range(413)], [(5*i)%256-128 for i in range(413)])
    elif suite == "density":
        for live in (0, 1, 2, 4, 8, 12, 16, 20, 24, 28, 29, 30, 31, 32):
            yield density(live)
    elif suite == "permutation":
        for name in ("grouped", "alternating", "shuffled", "scattered"):
            yield permute(name)
    elif suite == "align":
        yield full(96, 2048, OFFSETS)
        for name in ("grouped", "alternating", "shuffled"):
            yield permute(name, codes=OFFSETS)
    elif suite == "conflicts":
        for k in (4096, 6144, 8192, 16384):
            yield permute("alternating", k, 32, CONFLICTS)
    elif suite == "shapes":
        for m, k in ((2048, 64), (1024, 96), (256, 256), (257, 255), (512, 512),
                     (1024, 1024), (256, 4096), (64, 16384), (17, 65539)):
            yield full(m, k)
    elif suite == "images":
        for kind, w, k in (("mnist", 4, 784), ("mnist", 1, 784), ("chess", 2, 36)):
            m = 1024
            a, x = public_pair(public_rows(kind), kind, w, m, k, 1)
            yield Problem(f"{kind}-{w}", m, k, a, x)
    elif suite == "compact":
        for k in (2048, 6144):
            for name in ("grouped", "alternating", "shuffled"):
                yield permute(name, k, m=32)
    elif suite == "constants":
        for n in (0, 1, 8, 16, 31, 32):
            p = density(n)
            p.name = f"flat-{32-n:02}"
            for start in range(0, len(p.left), 64):
                if p.left[start] == 0:
                    p.left[start:start+64] = [(-7 if start % 128 else 5)]*64
            yield p
    elif suite == "boundaries":
        for k in (2047, 2048, 2049, 2111, 2112, 2113, 4095, 4096, 4097, 8193, 131071):
            p = full(7, k)
            p.name = f"boundary-{k:06}"
            for i in range(p.m):
                for j in range(0, k, 64):
                    if (i == 0 or i == 1 and j or i == 2 and j+64 < k or
                            i == 3 and j//2048 != 1 or i == 4 and (j//64) % 32 not in (0, 31)
                            or i == 5 and j % 128):
                        p.left[i*k+j:i*k+min(k, j+64)] = [0]*min(64, k-j)
            yield p
    elif suite == "partials":
        for n in (1, 2, 4, 8, 16, 32, 48, 64):
            p = permute("grouped", m=128)
            p.name = f"inside-{n:02}"
            rng = random.Random(7100 + n)
            for j in range(0, len(p.left), 64):
                for h in rng.sample(range(64), 64-n):
                    p.left[j+h] = 0
            yield p
    else:
        raise ValueError(f"unknown suite {suite}")


def series(suite, indexed=False, bitmap=False):
    indexed = indexed or bitmap
    packet, tests = bytearray(32 if indexed else 16), []
    for problem in problems(suite):
        if indexed:
            signed = min(problem.left) >= -8 and max(problem.left) <= 7
            problem.codes = mask_codes(signed) if bitmap else indexed_codes(suite, signed)
        payload, meta = problem.encode(indexed, bitmap)
        packet += payload
        tests.append((dict(suite=suite, **meta), problem.codes))
    if suite == "permutation" and len({(row["answer"], row["nnz"]) for row, _ in tests}) != 1:
        raise ValueError("permutations changed the output or density")
    if len(packet) > 96 << 20:
        raise ValueError("oversize guest packet")
    struct.pack_into("<4I", packet, 0, INDEX_MAGIC if indexed else MAGIC, len(packet), len(tests), 0)
    return packet, tests
