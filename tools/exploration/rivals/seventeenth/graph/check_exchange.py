"""EXCHANGE.md の整数高さと最少削除数を標準ライブラリだけで照合する。"""

from itertools import combinations, product


def require(actual, expected, case):
    if actual != expected:
        raise AssertionError((case, actual, expected))


def heights(t, w):
    # 順序は x, y, A_1, B_1, ..., A_t, B_t, C_1, ..., C_w。
    # x を0に固定し、各道ごとに可能な高さを直接生成する。
    radius = 2 if w else 3
    for y in range(-radius, radius + 1):
        pairs = [(a, b) for a in (-1, 0, 1) for b in (y-1, y, y+1)
                 if abs(a-b) <= 1]
        common = [c for c in (-1, 0, 1) if abs(c-y) <= 1]
        for arms in product(pairs, repeat=t):
            head = (0, y) + tuple(h for arm in arms for h in arm)
            for short in product(common, repeat=w):
                yield head + short


def score(h, leaves):
    count = [0] * 10
    for level, n in zip(h, leaves):
        count[level+4] += 1
        count[level+5] += n
    need, value = len(h), -sum(h)
    for j in range(9, -1, -1):
        take = min(count[j], need)
        value += (j-4) * take
        need -= take
        if not need:
            return value
    raise AssertionError("目標数不足")


def removal_formula(t, w):
    if t < 2:
        return 0
    f = t // 2
    l0 = min(2*t, t + 2*f - 1 + max(0, t//3-1))
    return min(w+l0, 2*t+max(0, w-1)-(w >= max(1, t-2)), 2*t+2*f-2)


def remaining(caps, drop):
    # 各位置で独立に削る。長い道の4種への簡約や対称性を用いない。
    out = list(caps)

    def rec(i, left):
        if i == len(caps):
            if not left:
                yield tuple(out)
            return
        for n in range(min(left, caps[i]) + 1):
            out[i] = caps[i] - n
            yield from rec(i+1, left-n)

    yield from rec(0, drop)


def check_heights(t, w, allocations):
    r = 2*t+w+2
    caps = (t+w, t+w) + (2,) * (r-2)
    threshold = 2*r-2
    best = count = 0
    bad = []
    for h in heights(t, w):
        count += 1
        v = score(h, caps)
        best = max(best, v)
        if allocations and v > threshold:
            bad.append(h)
    prediction = threshold+(3*t+1)//5-(w == 0 and t > 0 and t % 5 == 0)
    require(best, prediction, ("distance", t, w))
    tested = 0
    if allocations:
        target = removal_formula(t, w)
        # 各高さで、もとの上位 r 個の和は削除により増えない。
        # もともと超過した高さだけ再評価すれば十分。
        for drop in range(target+1):
            possible = False
            for leaves in remaining(caps, drop):
                tested += 1
                if not any(score(h, leaves) > threshold for h in bad):
                    possible = True
                    break
            require(possible, drop == target, ("delete", t, w, drop))
    return count, tested


def payment(t, a, b, c, u):
    # 最大利得は貪欲則や閉じた式を使わず、0/1ナップサックで求める。
    dp = [0] * (t+1)
    for cost, gain, copies in ((2, 3, a), (2, 2, b), (3, 1, c), (1, 1, u)):
        for _ in range(copies):
            for n in range(t, cost-1, -1):
                dp[n] = max(dp[n], dp[n-cost]+gain)
    return max(0, dp[t]-1)


def check_payments(t, w):
    answer = 4*(t+w)+2*t
    for a in range(t+1):
        for b in range(t+1-a):
            for c in range(t+1-a-b):
                for u in range(w+1):
                    x = payment(t, a, b, c, u)
                    y = payment(t, a, c, b, u)
                    if max(x, y) <= t+w:
                        answer = min(answer, 2*t+w-2*a-b-c-u+x+y)
    require(answer, removal_formula(t, w), ("knapsack", t, w))


def check_seventeen():
    """赤8点・青17枚の全配分に第7節の高さを当てる。次数上限なし。"""
    def pair(n, endpoints):
        # S は同じ長道の2点、または2本の短道の中間点。
        return 4 + min(6, endpoints+n) + min(8, n) > 14

    def side(x, a, b, e, f, common):
        # 同じ側の A 2点、端点 x、端点と短道2点、長道の三層。
        if 3 + min(6, x+a+b+e+f) + min(8, a+e) > 14:
            return True
        if 3 + min(7, x+a+e+common) + min(8, x) > 14:
            return True
        if x+common >= 8:
            return True
        if 1 + min(5, 17-f) + min(7, x+a+b) + min(8, a) > 14:
            return True
        return 1 + min(5, 17-b) + min(7, x+e+f) + min(8, e) > 14

    count = 0
    for i, j, k, l, p, q, s in combinations(range(24), 7):
        count += 1
        x, y, a, b = i, j-i-1, k-j-1, l-k-1
        e, f, c, d = p-l-1, q-p-1, s-q-1, 23-s
        if pair(a+b, x+y) or pair(e+f, x+y) or pair(c+d, x+y):
            continue
        if side(x, a, b, e, f, c+d) or side(y, b, a, f, e, c+d):
            continue
        if any(5 + min(7, x+y+z) + min(8, z) > 14 for z in (c, d)):
            continue
        raise AssertionError(("17 leaves", x, y, a, b, e, f, c, d))
    require(count, 346104, "17 leaf count")
    return count


def main():
    cases = [(t, d-2*t) for d in range(4, 11) for t in range(d//2+1)]
    cases.append((5, 1))
    direct = {(2, 0), (2, 1), (2, 2), (3, 0), (3, 1)}
    count = tested = 0
    for t, w in cases:
        n, checked = check_heights(t, w, (t, w) in direct)
        count += n
        tested += checked
    require((len(cases), count), (31, 450307), "height count")
    checks = 0
    for t in range(2, 11):
        for w in range(t+3):
            check_payments(t, w)
            checks += 1
    print("距離の組と高さ", len(cases), count)
    print("削除の組と葉配分", len(direct), tested)
    print("整数選択の組", checks)
    print("赤8点・青17枚の全配分", check_seventeen())


if __name__ == "__main__":
    main()
