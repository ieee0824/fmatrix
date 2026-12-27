"""Close remaining profiles with one-sided nonempty and incidence tests."""
from collections import Counter
from bound import W4, data
from refine import refine, dual, tighten


def branch(c, cap, left, right, lm, rm):
    left, right = ([v.copy() for v in rows] for rows in (left, right))
    # At least one half must have every pure triple in an opposite T.
    for row in left:
        row.discard(0)
    for step in range(256):
        if not tighten(c, left, right):
            return "empty"
        if any(lm[i] not in left[1 << i] or rm[i] not in right[1 << i]
               for i in range(4)):
            return "representative"
        if dual(c,cap,left,8) or dual(c,cap,right,8):
            return "nonzero bound" if step == 0 else "propagated bound"
        changed = False
        for src, dst in ((left,right),(right,left)):
            for i, row in enumerate(src):
                for p in tuple(row):
                    # A single occurrence of pattern p at class i forces ALL
                    # triples in any opposite class j disjoint from p to
                    # choose a placement containing at least one member of i.
                    narrowed = [choices if j & p else {q for q in choices if q & i}
                                for j,choices in enumerate(dst)]
                    if (any(c[j] and not choices for j,choices in enumerate(narrowed))
                            or dual(c,cap,narrowed,8)):
                        row.remove(p)
                        changed = True
        if not changed:
            return "retained"
    raise AssertionError("finite monotone propagation")


def main():
    c, cap, _, _ = data(W4)
    profiles = refine()
    tally = Counter()
    for m,n,left,right in profiles:
        first = branch(c,cap,left,right,m,n)
        last = branch(c,cap,right,left,n,m)
        tally[first] += 1
        tally[last] += 1
        print("last",m,n,first,last)
    print("branches",sum(tally.values()),dict(tally))


if __name__ == "__main__":
    main()
