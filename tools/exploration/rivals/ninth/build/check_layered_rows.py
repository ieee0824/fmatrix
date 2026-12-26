"""有限例で LAYERED_ROWS.md を検査する。外部パッケージ不要。"""
from fractions import Fraction
from functools import lru_cache
from itertools import combinations, product
from math import comb, gcd


def homogeneous(text):
    return (1,) + tuple(map(int, text))


class Basis:
    """分数を切り捨てず、有理数上の所属を整数の消去で求める。"""
    def __init__(self, initial=()):
        self.echelon = {}
        for y in initial:
            self.add(y)

    def __len__(self):
        return len(self.echelon)

    def reduce(self, y):
        for pivot in sorted(self.echelon):
            if not y[pivot]:
                continue
            base = self.echelon[pivot]
            s, t = base[pivot], y[pivot]
            y = tuple(s*a - t*b for a, b in zip(y, base))
            scale = 0
            for a in y:
                scale = gcd(scale, a)
            if scale > 1:
                y = tuple(a//scale for a in y)
        return y

    def contains(self, y):
        return not any(self.reduce(y))

    def add(self, y):
        row = self.reduce(y)
        if not any(row):
            return False
        col = next(i for i, x in enumerate(row) if x)
        assert col not in self.echelon
        self.echelon[col] = row
        return True


@lru_cache(None)
def reference_rank(rows):
    """標本構築の整数消去とは別の Fraction による全行の階数。"""
    if not rows:
        return 0
    mat = [list(map(Fraction, y)) for y in rows]
    rank = 0
    for j in range(len(mat[0])):
        i = next((i for i in range(rank, len(mat)) if mat[i][j]), None)
        if i is None:
            continue
        mat[rank], mat[i] = mat[i], mat[rank]
        scale = mat[rank][j]
        mat[rank] = [a/scale for a in mat[rank]]
        for i in range(rank + 1, len(mat)):
            scale = mat[i][j]
            mat[i] = [a-scale*b for a, b in zip(mat[i], mat[rank])]
        rank += 1
    return rank


def build(rows, ids, r, e, fixed=(), capped=True):
    """最後の層を最初に調べ、必要なときだけ二分探索する。"""
    fixed = tuple(fixed)
    bases = [Basis(rows[i] for i in fixed) for _ in range(e + 1)]
    dim = len(bases[0])
    assert dim == len(fixed) <= r
    layers = [[] for _ in bases]
    checks, seen = 0, 0

    def passes(j, y):
        nonlocal checks
        checks += 1
        return (capped and len(bases[j]) > r) or bases[j].contains(y)

    for i in ids:
        seen += 1
        y = rows[i]
        if passes(e, y):
            continue
        lo, hi = 0, e
        while lo < hi:
            mid = (lo + hi)//2
            if passes(mid, y):
                lo = mid + 1
            else:
                hi = mid
        ok = bases[lo].add(y)
        assert ok
        layers[lo].append(i)

    count = sum(map(len, layers))
    assert checks <= seen + count*e.bit_length()
    if capped:
        assert count <= (e+1)*(r+1-dim)
    assert all(len(a) >= len(b) for a, b in zip(layers, layers[1:]))
    # 各未満杯層が次の層に入る全行を張っていることを直接確認。
    for j in range(e):
        if capped and len(bases[j]) > r:
            continue
        assert all(bases[j].contains(rows[i]) for i in layers[j+1])
    return tuple(tuple(layer) for layer in layers)


def flat(layers):
    return tuple(i for layer in layers for i in layer)


def solve(rows, r, e):
    """返り値は実際の例外番号の組または解なしの None。"""
    first = build(rows, range(len(rows)), r, e)
    C = flat(first)
    fixed = ()
    layers = first
    while True:
        p = r - len(fixed)
        if len(layers[-1]) > p:
            return None
        if not layers[-1]:
            residual = flat(layers)
            assert len(residual) <= e*(p + 1)
            break
        fixed = fixed + layers[-1]
        mandatory = Basis(rows[i] for i in fixed)
        assert len(mandatory) == len(fixed)
        rest = tuple(i for i in C if not mandatory.contains(rows[i]))
        layers = build(rows, rest, r, e, fixed)
        if not layers[-1]:
            assert set(flat(layers)) == set(rest)

    def branch(X, left):
        W = Basis(rows[i] for i in fixed)
        witness = []
        for i in X:
            if W.add(rows[i]):
                witness.append(i)
            if len(W) > r:
                break
        if len(W) <= r:
            return W
        assert len(witness) == p + 1
        if left == 0:
            return None
        for i in witness:
            ans = branch(tuple(j for j in X if j != i), left - 1)
            if ans is not None:
                return ans
        return None

    W = branch(residual, e)
    if W is None:
        return None
    out = tuple(sorted(i for i in C if not W.contains(rows[i])))
    assert len(out) <= e
    # 検算用。実際の全行と照合し、標本にない例外がないか確認。
    assert out == tuple(i for i, row in enumerate(rows) if not W.contains(row))
    return out


def all_deletions(m, e):
    for size in range(e + 1):
        yield from combinations(range(m), size)


def missed(rows, indices, W):
    return {j for j in indices if not W.contains(rows[j])}


def candidate_spaces(universe, r):
    for i in range(r + 1):
        for chosen in combinations(universe, i):
            yield Basis(chosen)


def check_instance(rows, r, e, candidates):
    m = len(rows)
    ids = tuple(range(m))
    layers = build(rows, ids, r, e)
    C = flat(layers)
    full = build(rows, ids, r, e, capped=False)
    uncapped = flat(full)
    split = m//2
    block_sample = flat(build(rows, ids[:split], r, e)) + flat(build(rows, ids[split:], r, e))
    merged = flat(build(rows, block_sample, r, e))
    assert len(set(C)) == len(C)
    assert len(C) <= (r+1)*(e+1)
    if len(layers[-1]) <= r:
        assert reference_rank(tuple(rows[i] for i in C)) == reference_rank(rows)

    good = False
    for gone in all_deletions(m, e):
        all_rank = reference_rank(tuple(rows[i] for i in ids if i not in gone))
        good |= all_rank <= r
        for sample in (C, merged, uncapped):
            sub_rank = reference_rank(tuple(rows[i] for i in sample if i not in gone))
            assert min(r+1, sub_rank) == min(r+1, all_rank)
            if sub_rank <= r or sample == uncapped:
                assert sub_rank == all_rank

    for W in candidates:
        outside = missed(rows, ids, W)
        for sample in (C, merged):
            counted = missed(rows, sample, W)
            assert min(e+1, len(counted)) == min(e+1, len(outside))
            if len(counted) <= e:
                assert counted == outside
                if sample == C:
                    assert all(W.contains(rows[i]) for i in layers[-1])
        if len(outside) <= e:
            assert len(C) <= (r+1)*(e+1)-1
            excess = sum(max(0, len(layer)-r) for layer in full)
            assert excess <= e
            H = 0
            used = set()
            for layer in full:
                if not layer:
                    break
                H += max(1, len(layer)-r)
                used.update(layer)
                if H >= e:
                    assert outside <= used
                if H > e:
                    assert not outside.intersection(layer)
    found = solve(rows, r, e)
    assert (found is not None) == good
    if good:
        assert reference_rank(tuple(row for i, row in enumerate(rows) if i not in found)) <= r


def exhaustive():
    universe = tuple((1,) + x for x in product((0, 1), repeat=2))
    spaces = {r: list(candidate_spaces(universe, r)) for r in (1, 2)}
    count = 0
    for m in range(1, 5):
        for rows in product(universe, repeat=m):
            for r in (1, 2):
                for e in range(min(m, 3)):
                    check_instance(rows, r, e, spaces[r])
                    count += 1
    print("ordered matrices and budgets", count)


def hand_cases():
    # 最後の層だけからは分からないが、除外する正しい行は一意。
    square = tuple(map(homogeneous, ("000", "100", "010", "001", "110")))
    assert list(map(len, build(square, range(5), 3, 1))) == [4, 1]
    assert solve(square, 3, 1) == (3,)
    # 有理数階数で判定する。GF(2) では3行差が従属になる例。
    parity = tuple(map(homogeneous, ("000", "011", "101", "110")))
    assert reference_rank(parity) == 4
    assert solve(parity, 3, 0) is None
    # Σ max(0,R_i−r)=1 だけでは解があるとは限らない。
    plane = tuple(map(homogeneous, ("00", "01", "10", "11")))
    assert list(map(len, build(plane, range(4), 2, 1, capped=False))) == [3, 1]
    assert solve(plane, 2, 1) is None

    lost = tuple(map(homogeneous, ("00", "01", "10", "10", "10")))
    assert build(lost, range(5), 1, 2) == ((0, 1), (2,), (3,))
    assert solve(lost, 1, 2) == (0, 1)
    assert reference_rank(lost[:2]) == 2
    assert reference_rank(lost[:2] + lost[-1:]) == 3

    # 各行は49列中16列が1。共通15列と34種類の単位行を使う。
    kinds = [(1,) + (1,)*15 + tuple(int(i == j) for i in range(34))
             for j in range(34)]
    assert all(len(x) == 50 and sum(x[1:]) == 16 for x in kinds)
    for special in (0, 37, 70):
        ordinary = kinds[:33] * 2 + [kinds[0]]*4
        rows = tuple(ordinary[:special] + [kinds[-1]] + ordinary[special:])
        layers = build(rows, range(len(rows)), 33, 1)
        assert list(map(len, layers)) == [34, 33]
        assert solve(rows, 33, 1) == (special,)

    # 標本上限の等号。各種類を一つだけ外した空間で数える。
    for r in (1, 2, 3):
        for e in (1, 2, 3):
            vectors = [(1,) + tuple(int(i == j) for i in range(r+1)) for j in range(r+1)]
            for feasible in (False, True):
                rows = tuple(y for j, y in enumerate(vectors)
                             for _ in range(e+1-int(feasible and j == r)))
                layers = build(rows, range(len(rows)), r, e)
                assert len(flat(layers)) == len(rows) == (r+1)*(e+1)-int(feasible)
                for j in range(r+1):
                    W = Basis(y for k, y in enumerate(vectors) if k != j)
                    assert len(missed(rows, range(len(rows)), W)) == e+1-int(feasible and j == r)
    print("hand cases passed")


def sampling():
    # 3種類の独立な通常行をそれぞれ 5,3,2 回、外れを1回。
    ordinary = (0,)*5 + (1,)*3 + (2,)*2
    n, m, r0 = len(ordinary), len(ordinary)+1, 3
    rho = Fraction(2, n)
    for t in range(r0, n+1):
        good = sum(len({ordinary[i] for i in draw}) == r0
                   for draw in combinations(range(n), t))
        true_prob = Fraction(good, comb(m, t))
        bound = Fraction(comb(n, t), comb(m, t)) * sum(
            comb(t-1, j) * rho**j * (1-rho)**(t-1-j)
            for j in range(r0-1, t))
        assert 0 < bound <= true_prob
    print("sampling probability bound passed")


if __name__ == "__main__":
    exhaustive()
    hand_cases()
    sampling()
    print("all checks passed")
