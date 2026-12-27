"""A counterexample to keeping only the first s+2 ranked neighbors."""
from itertools import combinations

from detect_groups import constraints, detect


def check():
    plain = sum(3 << (4 * g) for g in range(8))
    rows = [plain] * 7 + [plain ^ ((1 << 32) - 1)] * 7
    for group in range(8):
        for a, b in [(0, 2), (0, 3), (1, 2)]:
            rows.extend([plain ^ (1 << (4*group + a)) ^ (1 << (4*group + b))] * 2)
    rows.extend([plain ^ (1 << 4) ^ (1 << 10), plain ^ (1 << 8) ^ (1 << 2)])
    assert len(rows) == 64
    columns = list(range(32))
    equations = list(constraints(rows, columns))
    signatures = list(zip(*equations))
    assert len(set(signatures)) == 6 and len(set(signatures[:12])) == 1
    occ = [sum(((r >> x) & 1) << i for i, r in enumerate(rows)) for x in range(12)]
    scores = {j: 64*(occ[0] & occ[j]).bit_count() - occ[0].bit_count()*occ[j].bit_count()
              for j in range(1, 12)}
    assert scores[1] == 349
    assert {j for j, x in scores.items() if x < 0} == {2, 3, 6, 7, 10, 11}
    assert detect([rows] * 8, columns) == ("decline", None)
    answer = frozenset((2, frozenset(range(i, i+4))) for i in range(0, 32, 4))
    assert detect([rows] * 8, columns, retry=True) == ("split", answer)
    hist = {}
    for c in combinations(range(1, 12), 3):
        mask = 1 + sum(1 << j for j in c)
        hist[c] = sum((r & mask).bit_count() == 2 for r in rows)
    assert len(hist) == 165
    real = hist.pop((1, 2, 3))
    assert real == 63 and max(hist.values()) <= 60
    print("OK", "true group", real, "best spurious", max(hist.values()), "candidates", 1 + len(hist))


if __name__ == "__main__":
    check()
