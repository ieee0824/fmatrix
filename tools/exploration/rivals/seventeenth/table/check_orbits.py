"""RAGGED.md 第8節の周期探索と全幅評価の有限検算。標準ライブラリのみ。"""

from bisect import bisect_right
from collections import Counter, defaultdict
from itertools import product
from math import gcd


def floors(n, a, b, d):
    if n == 0:
        return 0
    ans = (a//d)*n*(n-1)//2 + (b//d)*n
    a, b = a % d, b % d
    h = (a*(n-1)+b)//d
    if not h:
        return ans
    return ans+n*h-floors(h, d, d-b+a-1, a)


def count_arc(l, r, u, d, start, stop):
    n = r-l
    return floors(n, u, u*l-start, d)-floors(n, u, u*l-stop, d)


def add_vote(acc, h, g, count):
    """初期の全零票との差だけを加える。"""
    assert 0 <= h <= g
    acc[0] += count*min(h, g-h)
    acc[1] += count*(2*h > g)
    acc[2] -= count*(2*h >= g)


def circular(events, d, start, length):
    """巡回区間を半開区間へ分ける。"""
    if length == 0:
        return
    start %= d
    end = start+length
    events[start] += 1
    events[min(d, end)] -= 1
    if end > d:
        events[0] += 1
        events[end-d] -= 1


def sweep(events, d, value):
    events[0] += 0
    events[d] += 0
    points = sorted(events)
    for l, r in zip(points, points[1:]):
        value += events[l]
        yield l, r, value


def runs(word):
    out = []
    start = None
    for i, v in enumerate(tuple(word)+(0,)):
        if v and start is None:
            start = i
        elif not v and start is not None:
            out.append((start,i))
            start = None
    return out


def run_votes(m, b, blocks):
    a, p = (m-1)//b+1, (m-1)%b+1
    acc = [0,0,b]
    events, value = Counter(), 0
    events[p] += 0
    for x,y in blocks:
        q, r = divmod(y-x, b)
        value += q
        circular(events,b,x,r)
    for l,r,h in sweep(events,b,value):
        add_vote(acc,h,a-(l >= p),r-l)
    return tuple(acc)


def period_votes(m, b, d, phases, edits):
    a, p = (m-1)//b+1, (m-1)%b+1
    h = gcd(b,d)
    u, D = b//h, d//h
    inverse = pow(u,-1,D) if D > 1 else 0
    support = defaultdict(list)
    for j in phases:
        support[j % h].append((j//h)*inverse % D)
    acc = [0,0,b]
    records = {}
    for c, active in support.items():
        for start, stop, g in ((0,p,a), (p,b,a-1)):
            if start == stop:
                continue
            lo = (start-c+h-1)//h
            hi = (stop-c+h-1)//h
            q, r = divmod(g, D)
            events = Counter()
            for x in active:
                circular(events,D,x-r+1,r)
            lefts, values = [], []
            total = 0
            for l,r,count in sweep(events,D,q*len(active)):
                weight = count_arc(l,r,u,D,lo,hi)
                assert weight >= 0
                total += weight
                add_vote(acc,count,g,weight)
                lefts.append(l)
                values.append(count)
            assert total == hi-lo
            records[c,g] = lefts, values
    residual = Counter()
    for t, change in edits:
        residual[t % b] += change
    for j, change in residual.items():
        g = a-(j >= p)
        key = (j % h,g)
        prev = 0
        if key in records:
            lefts, values = records[key]
            at = (j//h)*inverse % D
            prev = values[bisect_right(lefts, at)-1]
        add_vote(acc,prev,g,-1)
        add_vote(acc,prev+change,g,1)
    return tuple(acc)


def fit(word, d):
    phases = set()
    for i in range(d):
        line = word[i::d]
        if 2*sum(line) > 1+len(line):
            phases.add(i)
    edits = [(i,v-int(i%d in phases)) for i,v in enumerate(word)
             if v != int(i%d in phases)]
    return phases, edits


def candidates(word, limit):
    items = [i for i,v in enumerate(word) if v]
    assert len(items) >= 2*limit
    diffs = Counter()
    for i in range(2*limit):
        for j in range(i+1, min(i+1+limit,len(items))):
            diffs[items[j]-items[i]] += 1
    result = {d for d,count in diffs.items() if count >= limit}
    assert len(result) <= 2*limit
    return result


def sparse_cost(m, pos, d):
    return sum(min(v, 2+(m-1-j)//d-v)
               for j,v in Counter(i%d for i in pos).items())


def find_length(word):
    words = [word, tuple(1-x for x in word)]
    best = min(len(runs(x)) for x in words)
    if best == 0:
        return best
    limit = 1
    while True:
        for x in words:
            pos = [i for i,v in enumerate(x) if v]
            ds = (candidates(x,limit) if len(pos) >= 2*limit
                  else range(1,len(word)+1))
            for d in ds:
                best = min(best,sparse_cost(len(word),pos,d))
        if best <= limit:
            return best
        limit *= 2


def exact(word, b):
    counts = [sum(word[j::b]) for j in range(b)]
    lens = [len(word[j::b]) for j in range(b)]
    return (sum(min(x,g-x) for x,g in zip(counts,lens)),
            sum(2*x > g for x,g in zip(counts,lens)),
            sum(2*x < g for x,g in zip(counts,lens)))


def check(word):
    m = len(word)
    target = [exact(word,b) for b in range(1,m+1)]
    blocks = runs(word)
    assert [run_votes(m,b,blocks) for b in range(1,m+1)] == target
    costs = {}
    pos = [i for i,x in enumerate(word) if x]
    for d in range(1,m+1):
        phases, edits = fit(word, d)
        costs[d] = len(phases)+len(edits)
        assert costs[d] == sparse_cost(m,pos,d)
        assert [period_votes(m,b,d,phases,edits)
                for b in range(1,m+1)] == target
        # 同じ周期の別の表でも正解であることを検査する。
        phases = {i for i in range(d) if word[i]}
        edits = [(i,v-word[i%d]) for i,v in enumerate(word) if v != word[i%d]]
        assert [period_votes(m,b,d,phases,edits)
                for b in range(1,m+1)] == target
    for limit in range(1,sum(word)//2+1):
        keep = candidates(word,limit)
        assert all(d in keep for d, cost in costs.items() if cost <= limit)
    opposite = tuple(1-x for x in word)
    opposite_cost = min(sum(map(len,fit(opposite,d))) for d in range(1,m+1))
    expected = min(len(blocks),len(runs(opposite)),min(costs.values()),opposite_cost)
    assert find_length(word) == expected


if __name__ == "__main__":
    n = 0
    for m in range(1,9):
        for word in product((0,1), repeat=m):
            check(word)
            n += 1
    for m in (31, 48):
        check(tuple(int(i % 7 in (0,2,5)) ^ (i in (0,7,16,m-1))
                    for i in range(m)))
    print("OK", n, "binary words and two longer inputs, all periods and widths")
