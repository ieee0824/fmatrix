"""4群の窓の物理順を決定し、独立の全支持検算を呼ぶ。"""
import sys
from math import exp
from random import Random
import check4 as ck


def prepare():
    chunks = []
    for group in ck.S + [ck.TAIL]:
        kinds = []
        for mask in range(16):
            names = sorted(t for t in group if ck.FLAGS[t] == mask)
            if names:
                kinds.append((mask, ck.count(names), names))
        chunks.append(kinds)
    return chunks


def score(segments):
    # 使う各区間の間にある穴を埋める。最短の穴から使うと区間数が最小。
    gaps = [[], [], [], []]
    ends = [None] * 4
    x = 0
    for seg in segments:
        for flags, size, _ in seg:
            end = x + size
            for i in range(4):
                if flags & (1 << i):
                    if ends[i] is not None and x > ends[i]:
                        gaps[i].append(x - ends[i])
                    ends[i] = end
            x = end
    n = []
    over = 0
    for g, free in zip(gaps, (41,61,41,72)):
        g.sort()
        over += sum(max(0, sum(g[:max(0, len(g)-limit+1)]) - free) for limit in (3,4,5))
        cnt = len(g) + 1
        for t in g:
            if t > free:
                break
            free -= t
            cnt -= 1
        n.append(cnt)
    return (sum(n), max(n), over), sum(n) * 160 + max(n) * 45 + over


def arrange(rounds=5000, seed=1712):
    rng = Random(seed)
    best = None
    seg = prepare()
    for i in range(rounds):
        if i % 1000 == 0:
            for a in seg:
                rng.shuffle(a)
            _, old = score(seg)
        t = rng.randrange(5)
        a = seg[t]
        l = rng.randrange(len(a))
        r = rng.randrange(len(a) - 1)
        if r >= l:
            r += 1
        a[l], a[r] = a[r], a[l]
        quality, value = score(seg)
        if best is None or quality < best:
            best = quality
            ans = [u for g in seg for _,_,types in g for u in types]
        temp = 115 * (1-(i % 1000)/1000) + 2
        if value <= old or rng.random() < exp((old-value)/temp):
            old = value
        else:
            a[l], a[r] = a[r], a[l]
    print('best', best, flush=True)
    print('order', *ans, flush=True)
    ck.validate(ans)


if __name__ == '__main__':
    arrange(*map(int, sys.argv[1:]))
