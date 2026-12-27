"""Arithmetic checks for BALANCED, STABILITY and SIGNED. These are not enumerations of graphs on 128 points."""
from fractions import Fraction as F
from itertools import product
from math import ceil, comb
from pathlib import Path


def balanced():
    other = {1: 6146, 8: 5568, 9: 5314, 10: 5250, 11: 5251, 12: 5276, 13: 5264,
             14: 5344, 15: 5288, 16: 5344, 19: 5570, 22: 5568}
    totals = {}
    for g in range(1, 129):
        x = [(128+i)//g for i in range(g)]
        assert sum(x) == 128 and max(x)-min(x) <= 1
        triples = sum(comb(s, 3) for s in x)
        # The three sharper graph lower bounds rely on the separate proofs.
        pairs = {10: 2394, 11: 2923, 12: 3348}.get(g, max(0, 64*(127-sum(x[-7:]))) if g <= 21 else 5440)
        totals[g] = 128+triples+pairs
        assert totals[g] >= other[max(t for t in other if t <= g)]
    assert [g for g in totals if totals[g] <= 5250] == [10]
    assert 2*2922-124*47 == 16
    for k in range(3, 78):
        assert 47+8*k-12*((44+k)//10) > 16
    for r, k, u, w in product(range(5), range(3), range(129), range(129)):
        if w > u:
            continue
        cap = 12*r
        if r == 3:
            cap += min(0, 12-w)-F(u-w, 2)
        if r == 4:
            cap -= F(3*u, 4)
        lower = max(0, ceil(47+8*k-cap))
        if lower <= 16:
            assert r >= 3 and (r != 3 or k == 0)
            assert 3*u <= 4*(lower+1) and u <= 22
    assert 4*(16+4)//3 == 26
    for i, j in product((11, 12), repeat=2):
        for a, b in product(range(i+1), range(j+1)):
            waste = a*max(0, j-1-b)+b*max(0, i-1-a)
            if a >= 3 and (b < 3 or a <= i-4):
                assert waste >= 30
            if 3 <= a <= i-4:
                assert a*(i-a) > 22
        assert 3*i+26//8 < 4*i and 8*(5*(i-1)-4*i-2) > 22
        assert 22//(i-3) <= 2 and 22//(i-3-1-2) <= 4 and j-6 >= 4
    return min(totals.values())


def stability():
    def hit(n, r):
        return comb(n, 3)-comb(n-r, 3)

    table = Path(__file__).with_name("STABILITY.md").read_text().splitlines()
    cases = []
    for a, b in ((12, 12), (12, 13), (13, 13)):
        assert F(comb(a-1, 2), b) < F(34, 5)
        for i, j in product(range(1, b+1), range(1, a+1)):
            if a == b and i > j:
                continue
            hi = hit(a, j)+hit(b, i)
            lo_e, hi_e = max(a*i, b*j), (5*hi-1)//34
            if lo_e > hi_e:
                continue
            r = min(i, j)
            # Either bound must hold throughout the exceptional interval.
            label, cap = "", hi
            if (i+1)*(hi_e-a*i) < (b-i)*j:
                cap -= comb(b-i-1, 2)
                label += "A"
            if (j+1)*(hi_e-b*j) < (a-j)*i:
                cap -= comb(a-j-1, 2)
                label += "B"
            answers = {}
            if label and 5*cap <= 34*lo_e:
                answers[label] = cap
            if 3*r < min(a, b):
                def bound(e):
                    return F(comb(a-1, 2)*(e-a*r), b-3*r)+F(comb(b-1, 2)*(e-b*r), a-3*r)
                if all(5*bound(e) <= 34*e for e in range(lo_e, hi_e+1)):
                    answers["R"] = ceil(bound(hi_e))
            prefix = f"|{a},{b}|{i},{j}|{lo_e}〜{hi_e}|"
            assert any(prefix+f"{key}|{v}|" in table for key, v in answers.items()), (prefix, answers)
            cases.append(prefix)
    assert len(cases) == sum(line.startswith(("|12,", "|13,")) for line in table)
    return len(cases)


def signed():
    c = F(353, 12)
    for size in (12, 13):
        for t in range(size+1):
            saving = sum(F(k, k+1)*comb(t, k)*comb(size-t, 3-k) for k in range(1, min(t, 4)))
            assert saving <= c*t and (saving == 0 or t >= 2)
    assert 2*c/89 == F(353, 534) < F(2, 3)
    assert F(13, 100)+F(1, 4)+c/50 == F(581, 600) < 1
    # If at most five neighbours cannot fit a 3,2,...,2 witness,
    # they must include four in one block, leaving at most one elsewhere.
    def counts(total, k=7):
        if not k:
            if not total:
                yield ()
            return
        for n in range(total+1):
            for tail in counts(total-n, k-1):
                yield (n, *tail)
    checked = 0
    for total in range(6):
        for ns in counts(total):
            if not any(all(n <= 2+int(i == j) for j, n in enumerate(ns)) for i in range(7)):
                assert max(ns) >= 4 and sum(n >= 2 for n in ns) <= 1
            checked += 1
    return checked


if __name__ == "__main__":
    if not __debug__:
        raise SystemExit("requires assertions")
    print("balanced bound", balanced(), "exceptional bipartite ranges", stability(), "degree vectors", signed())
