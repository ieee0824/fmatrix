#!/usr/bin/env python3
"""Check partial coefficient runs in Bag4. Model counts only, no guest or wall time."""

from argparse import ArgumentParser
from array import array
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import combinations_with_replacement, product
from pathlib import Path
from struct import pack, unpack_from
from typing import NamedTuple
import csv
import re


ROOT = Path(__file__).resolve().parents[1]
CONTROLS = ROOT / "results/chain-bag/controls.csv"
FIXTURES = ROOT / "build/factor-inputs"
NONZERO = re.compile(rb"[^\x00]")


class Plan(NamedTuple):
    steps: int      # per nonempty row, excluding class setup
    size: int       # one header and payload, excluding positions and output indices
    x: tuple        # count sent to runs, per coefficient

    @property
    def mixed(self):
        return any(self.x) and self.size > 4 + 2 * sum((u + 255) // 256 for u in self.x)


def q(n):
    return 2 * (n // 4 + n % 4)


def score(h, x):
    runs = sum((u + 255) // 256 for u in x)
    used = sum(x)
    left = sum(h) - used
    mixed = bool(runs and left)
    fixed = 17 if mixed else (12 if runs else 16)
    body = 16 * runs + 4 * used + sum(map(q, x)) + 9 * left + q(left)
    return Plan(fixed + body, 4 + 2 * mixed + 2 * runs + left, x)


def choices(h):
    """Return the endpoints, whole-value threshold, split threshold and tail correction."""
    words = score(h, (0,) * len(h))
    runs = score(h, h)
    whole = score(h, tuple(v if v >= 4 else 0 for v in h))
    x = tuple(v if v % 256 >= 4 else v - v % 256 for v in h)
    core = score(h, x)
    tail = core
    if (sum(h) - sum(x)) % 4 == 3:
        for i, u in enumerate(x):
            if u % 4:
                tail = score(h, x[:i] + (u - 1,) + x[i+1:])
                assert (tail.steps, tail.size) == (core.steps - 1, core.size + 1)
                break
    if tail.mixed:
        assert 1 <= sum((u + 255) // 256 for u in tail.x) <= 506
        assert 1 <= sum(h) - sum(tail.x) <= 765
    return words, runs, whole, core, tail


def skyline(costs):
    """Keep all distinct non-dominated (bytes, steps) pairs."""
    best = float("inf")
    for size, steps in sorted(set(costs)):
        if steps < best:
            yield size, steps
            best = steps


def frontier(h):
    """The only extra candidates for bytes are runs of three identical terms."""
    words, runs, _, core, tail = choices(h)
    costs = [(p.size, p.steps) for p in (words, runs, core, tail)]
    x = list(core.x)
    for i, v in enumerate(h):
        if v % 256 == 3:
            x[i] += 3
            p = score(h, tuple(x))
            costs.append((p.size, p.steps))
    return list(skyline(costs))


def limited(h, pure, core, tail):
    """Instruction minimum with this class capped at its faster pure plan's size."""
    if tail.size <= pure.size:
        return min(pure, tail)
    if core.size <= pure.size:
        return min(pure, core)
    # Restoring each length-three run saves one byte, in order of rising cost.
    # A switch to a pure mode is already considered via pure.
    if not core.mixed:
        return pure
    x = list(core.x)
    needed = core.size - pure.size
    for i, v in enumerate(h):
        if v % 256 == 3:
            x[i] += 3
            needed -= 1
            if not needed:
                return min(pure, score(h, tuple(x)))
    return pure


def brute(h):
    """Enumerate every split. Count chunks with separate four-term and scalar loops."""
    table = []
    for v in h:
        options = []
        for u in range(v + 1):
            if u > 256:
                _, count, run_cost = options[u-256]
                run_cost += 16 + 18 * 64
                count += 1
            else:
                groups, rest = divmod(u, 4)
                count = int(u > 0)
                run_cost = 16 * count + 18 * groups + 6 * rest
            options.append((v - u, count, run_cost))
        table.append(options)
    costs = set()
    best_whole = (float("inf"), 0)
    count = 0
    for selected in product(*table):
        left = r = cost = 0
        whole = True
        for v, (a, b, c) in zip(h, selected):
            left += a
            r += b
            cost += c
            whole &= a == 0 or a == v
        if left and r:
            size, steps = 6, 17
        elif left:
            size, steps = 4, 16
        else:
            size, steps = 4, 12
        size += 2 * r + left
        steps += cost + 38 * (left // 4) + 11 * (left % 4)
        costs.add((size, steps))
        if whole:
            best_whole = min(best_whole, (steps, size))
        count += 1
    best = min((s, b) for b, s in costs)
    words, runs, whole, core, tail = choices(h)
    assert min(words, runs, whole)[:2] == best_whole, h
    assert min(words, runs, core, tail)[:2] == best, h
    assert frontier(h) == list(skyline(costs)), h
    pure = min(words, runs)
    capped = min((s, b) for b, s in costs if b <= pure.size)
    assert limited(h, pure, core, tail)[:2] == capped, h
    return count


def oracle():
    cases = splits = 0
    for length in range(1, 5):
        for h in combinations_with_replacement(range(1, 9), length):
            splits += brute(h)
            cases += 1
    for n in (255, 256, 257, 258, 259, 260, 261, 511, 512, 513, 514, 515, 516, 517):
        for tail in ((), (1,), (2,), (3,), (5,), (1, 2), (1, 3), (3, 3)):
            splits += brute((n,) + tail)
            cases += 1
    for h in [(255, 257), (257, 259), (260, 261), (65536,), (65535, 1)]:
        splits += brute(h)
        cases += 1
    h = (5, 1, 1, 1)
    assert min(choices(h)) == Plan(89, 12, (4, 0, 0, 0))
    # Maximal run and literal counts for the third mode.
    for h, counts in [((256 * 252 + 4,) + (4,) * 253 + (1,), (506, 1)),
                      ((259,) + (3,) * 254, (1, 765))]:
        hist = tuple(enumerate(h, 1))
        assert sum(h) <= 65536
        assert payload(hist, choices(h)[-1].x)[1:] == counts
    print(f"oracle classes={cases} splits={splits}")


def payload(hist, x):
    """Run records and literal bytes share one cursor; counts are per class."""
    run = bytearray()
    literal = bytearray()
    for (v, count), used in zip(hist, x):
        for j in range(0, used, 256):
            run.extend((v, min(256, used - j) - 1))
        literal.extend([v] * (count - used))
    return bytes(run + literal), len(run) // 2, len(literal)


def verify(a, b, answer, k, hist, ids, plan):
    """Reorder the actual positions, decode every row and compare four signed sums."""
    data, r, left = payload(hist, plan.x)
    if r and left:
        head = pack("<3H", len(ids) - 1, r, left)
        _, r, left = unpack_from("<3H", head)
    else:
        head = pack("<2H", len(ids) - 1, (r or left) - 1)
        _, n = unpack_from("<2H", head)
        r, left = (n + 1, 0) if r else (0, n + 1)
    assert len(head) + len(data) == plan.size
    code = memoryview(data).cast("b")
    for i in ids:
        row = a[i*k:(i+1)*k]
        index = defaultdict(list)
        for m in NONZERO.finditer(row):
            index[row[m.start()]].append(m.start())
        pos, rest = array("H"), array("H")
        for (v, h), used in zip(hist, plan.x):
            assert len(index[v]) == h
            pos.extend(index[v][:used])
            rest.extend(index[v][used:])
        pos.extend(rest)
        at = 0
        out = [0, 0, 0, 0]
        for j in range(r):
            end = at + data[2*j+1] + 1
            sums = [0, 0, 0, 0]
            while at < end:
                p = 4 * pos[at]
                for t in range(4):
                    sums[t] += b[p+t]
                at += 1
            for t in range(4):
                assert -32768 <= sums[t] <= 32512
                out[t] += code[2*j] * sums[t]
        for j in range(left):
            p = 4 * pos[at]
            for t in range(4):
                out[t] += code[2*r+j] * b[p+t]
            at += 1
        assert at == len(pos) and tuple(out) == unpack_from("<4i", answer, 16 * i)


def fixture(meta):
    m, k, z = (int(meta[f]) for f in ("m", "k", "nnz"))
    name = meta["case"]
    raw = (FIXTURES / (name + ".pmm1")).read_bytes()
    assert unpack_from("<4I", raw) == (0x314d4d50, len(raw), 1, 0)
    assert unpack_from("<4I", raw, 36) == (m, k, 4, 0)
    start = 64 + ((m*k+31) & ~31)
    end = start + ((4*k+31) & ~31)
    a, b, out = raw[64:64+m*k], raw[start:start+4*k], raw[end:end+16*m]
    digest = sha256(a)
    digest.update(b)
    assert digest.hexdigest() == meta["inputs"] and sha256(out).hexdigest() == meta["answer"]
    groups = defaultdict(list)
    for i in range(m):
        nonzero = a[i*k:(i+1)*k].replace(b"\0", b"")
        groups[tuple(sorted(Counter(nonzero).items()))].append(i)
    empty = groups.pop((), [])
    assert all(out[16*i:16*i+16] == bytes(16) for i in empty)
    b = memoryview(b).cast("b")
    assert len(groups) == int(meta["canonical"]) and len(empty) == int(meta["blank"])
    base = 6 * len(empty) + 4 * bool(empty) + 13 * len(groups)
    fixed = 2 * (m + z)
    mode = ("literal", "runs", "binary", "whole", "core", "split", "limited")
    steps = dict.fromkeys(mode, base)
    sizes = dict.fromkeys(mode, fixed)
    stats = Counter()
    selected_plans = []
    for hist, ids in groups.items():
        h = tuple(v for _, v in hist)
        w, r, whole, core, tail = choices(h)
        p = min(w, r)
        selected = min(p, core, tail)
        capped = limited(h, p, core, tail)
        assert selected[:2] <= min(p, whole)[:2]
        assert selected.steps <= capped.steps <= p.steps and capped.size <= p.size
        for key, choice in zip(mode, (w, r, p, min(p, whole), min(p, core), selected, capped)):
            steps[key] += len(ids) * choice.steps
            sizes[key] += choice.size
        if selected.mixed:
            stats["classes"] += 1
            stats["rows"] += len(ids)
            stats["tail"] += len(ids) * (selected == tail and tail != core)
        selected_plans.append((hist, ids, p, selected, capped))
    assert steps["literal"] + 89 == int(meta["literal_steps"]) + 13 * len(groups)
    assert steps["runs"] + 90 == int(meta["run_steps"]) + 13 * len(groups)
    assert sizes["literal"] == fixed + 4 * len(groups) + int(meta["sorted_bytes"])
    assert sizes["runs"] == fixed + 4 * len(groups) + int(meta["run_bytes"])
    # The third section is optional. Four instructions once per product.
    for key in ("whole", "core", "split", "limited"):
        steps[key], sizes[key] = min((steps["binary"], sizes["binary"]), (steps[key]+4, sizes[key]))
    stats["outputs"] = 4*m
    stats["saved"] = steps["binary"] - steps["split"]
    stats["bytes"] = sizes["binary"] - sizes["split"]
    stats["whole_saved"] = steps["binary"] - steps["whole"]
    stats["core_saved"] = steps["binary"] - steps["core"]
    stats["limited_saved"] = steps["binary"] - steps["limited"]
    stats["limited_bytes"] = sizes["binary"] - sizes["limited"]
    use_split = stats["saved"] or stats["bytes"]
    use_limited = stats["limited_saved"] or stats["limited_bytes"]
    if not use_split:
        stats["classes"] = stats["rows"] = stats["tail"] = 0
    for hist, ids, pure, split, capped in selected_plans:
        plan = split if use_split else pure
        other = capped if use_limited else pure
        verify(a, b, out, k, hist, ids, plan)
        if other != plan:
            verify(a, b, out, k, hist, ids, other)
    return stats, steps, sizes


def corpus():
    totals = Counter()
    with CONTROLS.open() as f:
        cases = list(csv.DictReader(f))
    assert len(cases) == len(set(x["case"] for x in cases)) == 50
    print("case binarySteps partialSteps saved binaryB partialB savedB classes rows tailRows limitedSaved limitedB")
    for meta in cases:
        stats, steps, sizes = fixture(meta)
        totals.update(stats)
        totals["improved"] += stats["saved"] > 0
        totals["smaller"] += stats["bytes"] > 0
        totals["larger"] += stats["bytes"] < 0
        totals["limited_improved"] += stats["limited_saved"] > 0
        assert 0 <= stats["limited_saved"] <= stats["saved"] and stats["limited_bytes"] >= 0
        if stats["saved"] or stats["bytes"]:
            print(meta["case"], steps["binary"], steps["split"], stats["saved"],
                  sizes["binary"], sizes["split"], stats["bytes"],
                  stats["classes"], stats["rows"], stats["tail"],
                  stats["limited_saved"], stats["limited_bytes"])
    print("cases", len(cases), dict(totals))
    assert (totals["outputs"], totals["classes"], totals["rows"]) == (513216, 2853, 5480)
    assert (totals["improved"], totals["smaller"], totals["larger"]) == (17, 5, 11)
    assert (totals["whole_saved"], totals["core_saved"], totals["saved"]) == (78682, 78706, 79155)
    assert (totals["bytes"], totals["tail"]) == (7290, 449)
    assert (totals["limited_improved"], totals["limited_saved"], totals["limited_bytes"]) == (13, 55575, 9195)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--corpus", action="store_true", help="read 50 existing PMM1 inputs without writing")
    args = parser.parse_args()
    oracle()
    if args.corpus:
        corpus()
