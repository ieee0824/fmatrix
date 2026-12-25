"""Check Share4 ARMv6 instruction bounds on all small support multisets.

Only the Python standard library is used. No emulator or timing measurements.
See docs/SHARE_DUAL.md for the model and the exact scope of the search.
"""
from functools import cache
from itertools import combinations_with_replacement
from typing import NamedTuple


def build(t):
    assert 2 <= t <= 256
    return 14 if t == 2 else 20 if t == 3 else 5*t + 8 - t % 2


def header(r, u):
    """Nonconstant instructions in one physical header."""
    assert 0 <= r <= 2047 and 0 <= u <= 4094
    return (9*r + 4*(r > 0) + (u > 0) + 16*((u+255)//256)
            + 18*(u//4) + 6*(u % 4))


def residual(u):
    """Direct residual in sixteenths for one virtual row, including spills."""
    full, last = divmod(u, 4094)
    return 66*full + 16*(last > 0) + (-last) % 256 + 24*(last % 4)


@cache
def relaxed(n, a):
    """Minimum residual and a minimizing direct count. Prefer direct on ties."""
    cost, count = residual(n) - a*n, n
    for u in range(n-1):  # a reference must replace at least two positions
        other = 64 + residual(u) - a*u
        if other < cost:
            cost, count = other, u
    return cost, count


class Plan(NamedTuple):
    price: int  # unadjusted cost in sixteenths, without common charges
    direct: int
    insns: int  # exact, including common charges


def partitions(rows, k, copies):
    """In tie order, enumerate the sharable classes of every partition."""
    for cuts in sorted(range(1 << (k-1)), key=int.bit_count):
        start, classes = 0, []
        for end in range(1, k+1):
            if end != k and not cuts & (1 << (end-1)):
                continue
            mask = (1 << end) - (1 << start)
            members = {}
            for i, row in enumerate(rows):
                positions = mask & row
                if positions.bit_count() >= 2:
                    members.setdefault(positions, []).append(i)
            for positions, ids in members.items():
                if copies*len(ids) >= 2:
                    classes.append((positions.bit_count(), ids))
            start = end
        yield classes


def enumerate_plans(rows, k, copies):
    """One physical header per virtual row in these small test instances."""
    assert 1 <= k <= 256 and copies > 0
    sizes = [x.bit_count() for x in rows]
    fixed = 98 + 16*len(rows)*copies
    for classes in partitions(rows, k, copies):
        # The empty subset comes first. Equal class prices prefer direct.
        for choice in range(1 << len(classes)):
            u, r = sizes.copy(), [0]*len(rows)
            setup = 0
            for j, (t, ids) in enumerate(classes):
                if choice & (1 << j):
                    assert t >= 2 and copies*len(ids) >= 2
                    setup += build(t)
                    for i in ids:
                        u[i] -= t
                        r[i] += 1
            direct = copies*sum(u)
            price = 73*direct + 144*copies*sum(r) + 16*setup
            cost = fixed + 4*bool(choice) + setup + copies*sum(
                header(x, y) for x, y in zip(r, u))
            rem = copies*sum(64*(x > 0) + residual(y) for x, y in zip(r, u))
            assert 16*(cost-fixed) == price + 64*bool(choice) + rem
            yield Plan(price, direct, cost)


class Trial(NamedTuple):
    lower: int
    upper: int
    slope: int


def check(rows, k, copies):
    plans = list(enumerate_plans(rows, k, copies))
    direct = plans[0].insns
    optimum = min(p.insns for p in plans)
    sizes = [x.bit_count() for x in rows]
    fixed = 98 + 16*copies*len(rows)

    # All prices give the same ordering within a fixed direct count.
    # Keep the earliest plan in the original tie order for equal prices.
    winners = {}
    for i, plan in enumerate(plans):
        if plan.direct not in winners or plan.price < plans[winners[plan.direct]].price:
            winners[plan.direct] = i
    candidates = [plans[i] for i in sorted(winners.values())]

    def evaluate(a):
        best = min(candidates, key=lambda p: p.price + a*p.direct)
        value, slope = best.price + a*best.direct, best.direct
        for n in sizes:
            adjust, u = relaxed(n, a)
            value += copies*adjust
            slope -= copies*u
        # The extra four instructions apply only to a nonempty dictionary.
        lower = min(direct, fixed + (value + 64 + 15)//16)
        upper = min(direct, best.insns)
        assert lower <= optimum <= upper
        return Trial(lower, upper, slope)

    base = evaluate(0)
    lower, upper = base.lower, base.upper
    left, right = 0, 128
    while left <= right and lower < upper:
        a = (left+right)//2
        trial = evaluate(a)
        lower = max(lower, trial.lower)
        upper = min(upper, trial.upper)
        if trial.slope == 0:
            break
        if trial.slope > 0:
            left = a+1
        else:
            right = a-1

    # Check the search against every integer price, even if it stopped early.
    sweep = [evaluate(a) for a in range(129)]
    full = min(t.upper for t in sweep)
    assert lower == max(t.lower for t in sweep)
    assert base.lower <= lower <= optimum <= full <= upper <= base.upper
    return (len(plans), base.upper-base.lower, upper-lower, base.upper-optimum,
            upper-optimum, upper-full, full-optimum, int(lower == upper))


def check_edges():
    for u in range(4095):
        assert 16*header(0, u) == 73*u + residual(u)
    for r in range(2048):
        assert 16*header(r, 0) == 144*r + 64*(r > 0)
    for n in (0, 1, 2, 3, 255, 256, 257, 4093, 4094, 4095, 8188, 65536):
        assert relaxed(n, 0)[0] == (residual(n) if n < 2 else min(residual(n), 64))
        for r in (0, 1, 2047, 2048, 32768):
            u = max(0, n-2*r)
            if u+2*r > n:
                continue
            slots = max(1, (n+4093)//4094)
            cost = sum(header(min(2047, max(0, r-2047*j)), min(4094, max(0, u-4094*j)))
                       for j in range(slots))
            assert 16*cost == 73*u + 144*r + residual(u) + 64*((r+2046)//2047)
    # Neither a lone use nor a single position may enter the dictionary.
    assert all(p.direct == 4 for p in enumerate_plans((15,), 4, 1))
    assert all(p.direct == 112 for p in enumerate_plans((1,), 4, 112))
    # A tied price with two positions and 112 copies attains the loss bound.
    assert check((3,), 4, 112)[1:5] == (1774, 0, 1774, 0)
    # The best lower bound need not select the best plan. Even a full
    # price sweep can miss the optimum because one price applies to all rows.
    assert check((3, 3, 7, 15), 4, 1)[4:7] == (9, 9, 0)
    assert check((1, 3, 3, 7), 4, 1)[4:7] == (1, 0, 1)


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("Run without -O to enable the checks")
    check_edges()
    print("copies inputs plans gap0 gap loss0 loss above_sweep sweep_loss certified")
    # Regression totals also checked by a separate enumeration in JavaScript.
    expected = {
        1: (33442, 130906, 19071, 24804, 958, 86, 872, 1567),
        3: (68916, 355246, 3245, 286382, 2952, 2952, 0, 2983),
        10: (68916, 773179, 0, 723520, 0, 0, 0, 3060),
    }
    for copies, want in expected.items():
        cases = [check(rows, 4, copies)
                 for rows in combinations_with_replacement(range(1, 16), 4)]
        assert len(cases) == 3060
        totals = tuple(map(sum, zip(*cases)))
        assert totals == want, (copies, totals, want)
        print(copies, len(cases), *totals)
