"""付属閉路の二目標による十分条件。ATTACHED.md と独立の小検査。

例   python3 attached_cert.py 13 9 6
     python3 attached_cert.py 13 12 9 50000

PASS はその L, C と全ての k >= k0 について E(k)>=0 を示す。
OPEN はこの十分条件だけでは決まらない配置を一つ返す。
LIMIT は訪問上限に達しただけで、数学的な結論を持たない。
"""

from math import comb
from sys import argv


def distance(i, j, length):
    d = (i - j) % length
    return min(d, length - d)


def reference(length, k, q):
    """位置0は親。各起点の二目標の差をソートで直接計算する。"""
    answer = []
    for p in range(length):
        value = 0
        for sign in (1, -1):
            scores = []
            for i, count in enumerate(q, 1):
                h = sign * distance(p, i, length)
                scores.extend([h] * count)
                scores.append(h - 1)
            value += sum(sorted(scores, reverse=True)[:k])
        answer.append(value)
    return answer


def classifier(length, c, k, total):
    """各起点で k 個の最小費用を、距離の殻ごとの不足数から求める。"""
    radius = length // 2
    width = 2 * (radius + 1)
    assert 0 < k <= length - 1 and 0 <= c < length
    assert total >= 0 and total + length - 1 < 128 and width * k < 128
    threshold = k * radius - 2 * c
    assert 0 < threshold < 128

    def encode(values):
        return int.from_bytes(bytes(values), "little")

    def costs(p, i):
        d = distance(p, i, length)
        return d, radius - d

    def slots(i, penalty):
        return encode(
            int(cost + penalty <= layer)
            for p in range(length)
            for cost in costs(p, i)
            for layer in range(radius + 1)
        )

    base = sum(slots(i, 1) for i in range(1, length))
    unit = [slots(i, 0) for i in range(1, length)]
    ones = encode([1] * (length * width))
    sums = encode([1] * width)
    high = 128 * ones
    quota = (128 + k) * ones
    end = encode(([0] * (width - 1) + [1]) * length)
    high_end = end * 128
    low_end = end * 127
    cutoff = threshold * end

    def success(active):
        # 各桁は 0..127。quota から引いても桁をまたぐ借りはない。
        gap = quota - active
        positive = gap & high
        deficits = gap & (positive - (positive >> 7))
        # 連続 width 桁の和は 128 未満。各起点の最終桁だけ使う。
        cost = (deficits * sums) & low_end
        return high_end ^ (((cost | high_end) - cutoff) & high_end)

    def direct(mask, q):
        expected = 0
        for p, value in enumerate(reference(length, k, q)):
            if value > 2 * c:
                expected |= 1 << (8 * width * (p + 1) - 1)
        assert success(mask) == expected

    # 空、全て一位置、二位置の分配、均等配置で独立な式と照合する。
    for i in range(length - 1):
        for n in (0, total // 2, total):
            q = [0] * (length - 1)
            q[i] = n
            if n:
                q[(i + 2) % len(q)] += total - n
            direct(base + sum(v * z for v, z in zip(q, unit)), q)
    q = [0] * (length - 1)
    for j in range(total):
        q[j % len(q)] += 1
    direct(base + sum(v * z for v, z in zip(q, unit)), q)
    return base, unit, success, direct, high_end


class Limit(Exception):
    pass


def verify(length, c, k, limit):
    total = max(0, k + 2 * c - (length - 1))
    # k0+2C−(L−1) が負のときも、余分な k−k0 共通枠が必要。
    if total == 0 and k + 2 * c < length - 1:
        raise ValueError("not enough guaranteed slots for a common reservation")
    base, unit, success, direct, all_p = classifier(length, c, k, total)
    size = len(unit)
    multi = [[j * u for j in range(total + 1)] for u in unit]
    profiles = comb(total + size - 1, size - 1)
    ways = [[comb(n + m - 1, m - 1) for n in range(total + 1)]
            if m else [] for m in range(size + 1)]
    q = [0] * size
    seen = covered = 0

    def search(i, remaining, state):
        nonlocal seen, covered
        if seen == limit:
            raise Limit
        seen += 1
        # 通常枠の追加はどちらの上位和も減らさない。
        if success(state):
            covered += ways[size - i][remaining]
            return None
        if remaining == 0:
            q[i:] = [0] * (size - i)
            direct(state, q)
            return q[:]

        # 残りを一位置に集中した全場合で同じ起点が通るなら、
        # 上位和の凹性により任意の分配でもその起点が通る。
        good = all_p
        for j in range(i, size):
            good &= success(state + multi[j][remaining])
            if not good:
                break
        if good:
            covered += ways[size - i][remaining]
            return None
        if i + 1 == size:
            q[i] = remaining
            direct(state + multi[i][remaining], q)
            return q[:]

        # この位置だけで既に十分となる最小の追加数以降を一括で数える。
        lo, hi = 0, remaining + 1
        while lo + 1 < hi:
            mid = (lo + hi) // 2
            if success(state + multi[i][mid]):
                hi = mid
            else:
                lo = mid
        if hi <= remaining:
            covered += ways[size - i][remaining - hi]
        for count in range(lo, -1, -1):
            q[i] = count
            result = search(i + 1, remaining - count, state + multi[i][count])
            if result is not None:
                return result
        return None

    print("L C k0 Q0", length, c, k, total, "profiles", profiles, flush=True)
    try:
        unresolved = search(0, total, base)
    except Limit:
        print("LIMIT", seen, covered)
        return
    if unresolved is not None:
        assert sum(unresolved) == total
        values = reference(length, k, unresolved)
        assert max(values) <= 2 * c
        print("OPEN", seen, covered, unresolved, values)
    else:
        assert covered == profiles
        print("PASS", seen, covered)


if __name__ == "__main__":
    if len(argv) not in (4, 5):
        raise SystemExit("python3 attached_cert.py L C k0 [node_limit]")
    verify(*map(int, argv[1:4]), int(argv[4]) if len(argv) == 5 else 20000)
