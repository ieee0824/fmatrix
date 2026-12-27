"""Independent cost and reconstruction checks for a fixed-order binary grid.

python3 check_axis.py             # small exhaustive checks, no timing
python3 check_axis.py --jsonl     # test vectors for another implementation
python3 check_axis.py --stdin     # one {"name":..., "rows":["010", ...]} per line
Add --details to either JSON mode for signed witnesses, with zero-based indices.
No input sorting, padding, fallback formats, external modules or data files.
"""
import argparse
from functools import lru_cache
from itertools import product
import json
import sys


def factors(m):
    for a in range(2, m):
        if m % a == 0:
            yield a, m // a


def expand(axis, f, a, b):
    return "".join(v * b for v in f) if axis == "i" else f * a


@lru_cache(maxsize=32)
def all_modes(a, b, axis):
    """All actual line-bit masks and both bases. No per-line majority rule."""
    n = a if axis == "i" else b
    return [(int(expand(axis, f, a, b), 2), p, f.count(str(1 - p)), f)
            for bits in product("01", repeat=n) for f in ["".join(bits)]
            for p in (0, 1)]


def brute(col, a, b, axis):
    x = int(col, 2)
    return min((p + lines + 3 * (y ^ x).bit_count(), p, f)
               for y, p, lines, f in all_modes(a, b, axis))


def scalar(col, a, b, axis):
    """Larger grids. Compare two encoded choices at each line for each base."""
    line = ([col[i:i+b] for i in range(0, a*b, b)] if axis == "i"
            else [col[j::b] for j in range(b)])
    costs = [(3 * s.count("1"), 3 * s.count("0")) for s in line]
    def candidate(p):
        f = "".join("0" if u + p <= v + 1 - p else "1" for u, v in costs)
        pred = expand(axis, f, a, b)
        errors = (int(col, 2) ^ int(pred, 2)).bit_count()
        return p + f.count(str(1 - p)) + 3 * errors, p, f
    return min(candidate(0), candidate(1))


def witness(col, a, b, details=False):
    # Tie order is representative only. Another encoder may choose differently.
    def choose(axis):
        n = a if axis == "i" else b
        solver = brute if a*b <= 64 and n <= 10 else scalar
        cost, p, f = solver(col, a, b, axis)
        return cost, axis, p, f
    cost, axis, p, f = min(map(choose, "ij"))
    lines = errors = 0
    patch = []
    for t, bit in enumerate(col):
        z = p
        index = t // b if axis == "i" else t % b
        if f[index] != str(p):
            z += 1 - 2*p
            if (axis == "i" and t % b == 0) or (axis == "j" and t < b):
                lines += 1
        if z != int(bit):
            delta = 1 if bit == "1" else -1
            z += delta
            errors += 1
            if details:
                patch.append([t, delta])
        assert z == int(bit)
    assert cost == p + lines + 3*errors
    info = {"axis": axis, "p": p, "f": f, "patch": patch} if details else None
    return p, lines, errors, info


def report(name, rows, details=False):
    m = len(rows)
    if not 1 <= m <= 65535 or not 1 <= len(rows[0]) <= 128:
        raise ValueError("expected 1..65535 rows and 1..128 columns")
    if not all(isinstance(s, str) and len(s) == len(rows[0])
               and set(s) <= {"0", "1"} for s in rows):
        raise ValueError("expected equal-length binary strings")
    cols = ["".join(col) for col in zip(*rows)]
    out = dict(name=name, rows=rows, factors=[])
    for a, b in factors(m):
        sol = {s: witness(s, a, b, details) for s in set(cols)}
        base, lines, errors = (sum(sol[s][i] for s in cols) for i in range(3))
        payload = base + lines + 3*errors
        left, scratch = 4 + a + b + payload, 8*(a+b)
        shape = dict(a=a, b=b, base=base, lines=lines, errors=errors,
                     payload=payload, left=left, scratch=scratch, total=left+scratch)
        if details:
            shape["columns"] = [sol[s][3] for s in cols]
        out["factors"].append(shape)
    for key in ("left", "total"):
        value = min((d[key] for d in out["factors"]), default=None)
        out["min_" + key] = value
        out["best_" + key] = [[d["a"], d["b"]] for d in out["factors"]
                             if d[key] == value]
    return out


def examples():
    yield "prime", ["0", "1", "0", "1", "0", "0", "1"]
    yield "ties", ["0011", "0110", "0101", "0010"]
    yield "all128base", ["1"*128]*4
    yield "all128line", ["1"*128]*3 + ["0"*128]*3
    yield "axis_flip", list("011"*3 + "110101" + "100"*5)
    yield "scratch_flip", ["11" if t % 18 == 0 else "00" for t in range(36)]
    yield "noisy", [f"{t//6%2}{t%6==1:d}{int(t//6==2) ^ int(t==17)}"
                    f"{int(t%6<3) ^ int(t==12)}{int(t in (0, 19, 21))}"
                    for t in range(24)]
    yield "wide", [format(t, "012b")*10 + format(t*t % 256, "08b")
                   for t in range(36)]


def shared_case(a, b, strings, prices, optimum, dual4):
    """Separate experiment: one error byte, plus 3 per *active row*."""
    def modes(s, price):
        x = int(s, 2)
        for axis in "ij":
            for y, p, lines, _ in all_modes(a, b, axis):
                mask = x ^ y
                fixed = p + lines + mask.bit_count()
                surcharge = sum(v for t, v in enumerate(price)
                                if mask >> (a*b - 1 - t) & 1)
                yield mask, fixed, 4*fixed + surcharge
    assert all(u >= 0 and v >= 0 and u+v <= 12 for u, v in zip(*prices))
    u, v = [list(modes(s.ljust(a*b, "0"), price))
            for s, price in zip(strings, prices)]
    best = min(c + d + 3*(x | y).bit_count()
               for x, c, _ in u for y, d, _ in v)
    bound4 = sum(min(w for _, _, w in table) for table in (u, v))
    assert best == optimum and bound4 == dual4 <= 4*best, (best, bound4)


def count_run_bound(n, g, w, z, rho, lower):
    """Joint count and cyclic-run bound in RELATED_AXIS, by direct minimization."""
    ans = 3*n*g + n + 1
    for y in range(n+1):
        runs = range(1, min(y, n-y)+1) if 0 < y < n else (0,)
        delta = min(abs(z-rho*q) for q in runs)
        if 0 < y < n:
            nearest = min(abs(z-rho*q) for q in range(1, n+1))
            assert delta == max(nearest, z-rho*y, z-rho*(n-y))
        err = max(lower, abs(w-g*y), delta)
        err += (err - w + g*y) % 2
        ans = min(ans, 3*err + min(y, 1+n-y))
    return ans


def bounds(col, a, b, axis, optimum):
    """Audit build/GRID.md via the enumerated costs, never prune the oracle."""
    m = a*b
    lines = [col[i:i+b] for i in range(0, m, b)]
    cross = [col[j::b] for j in range(b)]
    if axis == "j":
        lines, cross = cross, lines
    n, g = len(lines), len(cross)
    h = [s.count("1") for s in cross]
    assert min(3*sum(abs(t-y) for t in h) + min(y, 1+n-y)
               for y in range(n+1)) <= optimum
    rare = min(col.count("0"), col.count("1"))
    if 2*rare <= g:
        assert optimum == 3*rare + (2*col.count("1") > m)
    counts = [s.count("1") for s in lines]
    e = sum(min(t, g-t) for t in counts)
    ones = sum(2*t > g for t in counts)
    zeros = sum(2*t < g for t in counts)
    assert optimum == 3*e + min(ones, 1+zeros)
    z = sum(s == "1" and col[t-1] == "0" for t, s in enumerate(col))
    rho = 1 if axis == "i" else a
    if axis == "i":
        shift = sum(s != col[t-1] and t % b != 0 for t, s in enumerate(col))
    else:
        shift = sum(s != col[t-b] for t, s in enumerate(col))
    lower = (shift+1)//2
    assert lower <= e
    for bound in (lower, e):
        assert 3*bound + max(0, (z-bound+rho-1)//rho) <= optimum
    w = col.count("1")
    joint = count_run_bound(n, g, w, z, rho, lower)
    assert 3*lower + max(0, (z-lower+rho-1)//rho) <= joint <= optimum
    assert min(3*abs(w-g*y) + min(y, 1+n-y) for y in range(n+1)) <= joint
    for groups, size in factors(n):
        u, v = (groups, g*size) if axis == "i" else (g*size, groups)
        rhs = 3*e + min((ones+size-1)//size, 1+(zeros+size-1)//size)
        assert rhs <= brute(col, u, v, axis)[0]


def check():
    trials = 0
    for m in (4, 6, 8, 9, 10, 12):
        for a, b in factors(m):
            for x in range(1 << m):
                col = format(x, f"0{m}b")
                for axis in "ij":
                    optimum = brute(col, a, b, axis)
                    assert optimum == scalar(col, a, b, axis), (a, b, col, axis)
                    bounds(col, a, b, axis, optimum[0])
                    trials += 1
    shared_case(5, 5, ("11100", "11010"), ((6, 6, 3, 9, 6), (6, 6, 9, 3, 6)), 15, 54)
    shared_case(5, 2, ("10", "01"), ((4, 0), (8, 12)), 6, 24)
    for name, rows in examples():
        data = report(name, rows)
        if name == "axis_flip":
            assert [brute("".join(rows), 10, 3, s)[0] for s in "ij"] == [35, 34]
        if name == "scratch_flip":
            assert data["best_left"] == [[2, 18]] and data["best_total"] == [[6, 6]]
        print(name, data["min_left"], data["min_total"], data["best_total"])
    print("OK", trials, "column/shape/axis checks and 2 shared-row cases")


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    group = parser.add_mutually_exclusive_group()
    group.add_argument("--jsonl", action="store_true")
    group.add_argument("--stdin", action="store_true")
    parser.add_argument("--details", action="store_true")
    args = parser.parse_args()
    if args.stdin or args.jsonl:
        inputs = ((json.loads(s) for s in sys.stdin if s.strip()) if args.stdin
                  else (dict(name=name, rows=rows) for name, rows in examples()))
        for case in inputs:
            print(json.dumps(report(case.get("name"), case["rows"], args.details),
                             separators=(",", ":")))
    else:
        check()
