"""Independent cyclic words for the signed 9-bit table. No timing or device access."""
import argparse
from collections import Counter, defaultdict
import csv
from functools import cache
from hashlib import sha256
from pathlib import Path
from random import Random
from statistics import median


ROOT = Path(__file__).resolve().parents[1]
BASE = ROOT / "results/row-order/overlap"
MASK = 0xff8
EVEN = ((1 << 128) - 1)//3


def require(test, what):
    if not test:
        raise ValueError(what)


def marks(x):
    """Return the four directed arc sets 00,11,10,01 as column masks."""
    d = x ^ (x >> 1)
    start = d & ~(d << 1)
    single = d & ((d + (start & EVEN)) ^ (EVEN << 1))
    edge = d & ~(single | (single >> 1))
    return single & x, single & ~x, edge & ~x, edge & x


def histogram(pieces):
    a, b, c, u = (v.bit_count() for v in pieces)
    return a, b, c, u-c


def valid(a, b, c, d):
    return min(a, b, c) >= 0 and d in (0,1) and (not b or c+d > 0)


def size(a, b, c, d):
    return a+b+2*c+d


def peel(a, b, c, d):
    """The fixed two-word variant only needs pure groups of four."""
    left = max(0, size(a,b,c,d)//4 - 2)
    pos = min(left, a//4)
    neg = min(left-pos, b//4)
    pairs = left-pos-neg
    return a-4*pos, b-4*neg, c-2*pairs


def open_part(a, b, c, d, limit):
    """At most four choices of j, no search through shortest decompositions."""
    f = size(a,b,c,d)
    if limit == 2:
        return peel(a,b,c,d)
    t = min(f, f%4 + 4*limit)
    for j in range(min(c, (t-d)//2) + 1):
        take = t-2*j-d
        if take > a+b:
            continue
        if j+d == 0:
            if take > a:
                continue
            u = take
        else:
            # Remaining plus-loops x lie in [lo,hi]. Their combined
            # remainder with the minus-loops is total%4 or total%4+4.
            total = a+b-take
            lo, hi = max(0,a-take), min(a,total)
            x = lo
            if lo%4 > total%4 and (lo+3)&~3 <= hi:
                x = (lo+3)&~3
            u = a-x
        v = take-u
        if (a-u)%4 + (b-v)%4 <= 2*(c-j):
            return u, v, j
    return None


@cache
def oracle(a,b,c,d):
    """Remove any closed word and minimize the remaining open word count."""
    best = size(a,b,c,d)//4
    for x,y,z in ((4,0,0),(0,4,0),(0,0,2),(2,0,1),(1,1,1),(0,2,1)):
        if valid(a-x,b-y,c-z,d):
            best = min(best, oracle(a-x,b-y,c-z,d))
    return best


def encode(x, limit):
    pieces = marks(x)
    a,b,c,d = hist = histogram(pieces)
    chosen = open_part(*hist,limit)
    require(chosen is not None, "unavailable scan variant")
    u,v,j = chosen
    groups = [[i | (t << 7) for i in range(p.bit_length()) if (p>>i)&1]
              for p,t in zip(pieces, (0,1,0,1))]
    plus, minus, down, up = groups
    body = []

    def trail(npos, nneg, pairs, end):
        body.extend(plus.pop() for _ in range(npos))
        if pairs or end:
            body.append(up.pop())
            body.extend(minus.pop() for _ in range(nneg))
            for _ in range(pairs + end - 1):
                body.extend((down.pop(), up.pop()))
            if not end:
                body.append(down.pop())
        else:
            require(not nneg, "disconnected path")

    trail(u,v,j,d)
    for bucket in (plus,minus):
        while len(bucket) >= 4:
            body.extend(bucket.pop() for _ in range(4))
    while plus or minus:
        h = min(2,len(plus))
        trail(h,2-h,1,0)
    while down:
        trail(0,0,2,0)
    require(not any(groups) and len(body) == size(*hist), "lost term")
    q,r = divmod(len(body),4)
    return bytes(body[r:] + body[:r][::-1] + [q + 32*r])


def decode(data, limit, k):
    """Read the high tail, a fixed number of linked words, then closed words."""
    h = prev = data[-1]
    q, r = h & 31, h >> 5
    require(4*q + r + 1 == len(data) and r < 4, "payload")
    offsets = []
    for ix in range(2,2+r):
        prev = ((prev | (data[-ix]<<12)) >> 8) & MASK
        offsets.append(prev)
    for i in range(q):
        word = int.from_bytes(data[4*i:4*i+4],"little")
        if i < limit:
            start = ((prev | (word << 12)) >> 8) & MASK
        else:
            start = ((word >> 28) | (word << 4)) & MASK
        prev = (word >> 20) & MASK
        offsets.extend((start, (word>>4)&MASK, (word>>12)&MASK, prev))
    out = [0]*k
    for v in offsets:
        s,j,t = (v>>3)&1, (v>>4)&127, v>>11
        require(j < k and not v & 7, "table bounds")
        for i in range(j if t == s else 0,j+1):
            out[i] += 1 - 2*s
    require(all(v in (0,1) for v in out), "nonbinary sum")
    return sum(b << i for i,b in enumerate(out))


def check():
    hist = Counter()
    for d in (0,1):
        for c in range((64-d)//2+1):
            for a in range(65-2*c-d):
                for b in range(65-a-2*c-d):
                    if not valid(a,b,c,d):
                        continue
                    f = size(a,b,c,d)
                    need = oracle(a,b,c,d)
                    hist[need] += 1
                    for limit in (0,1,2):
                        plan = open_part(a,b,c,d,limit)
                        require((plan is not None) == (limit >= need), "word minimum")
                        if plan is not None:
                            u,v,j = plan
                            require(valid(u,v,j,d) and u<=a and v<=b and j<=c
                                    and (a-u)%4+(b-v)%4 <= 2*(c-j)
                                    and size(u,v,j,d) == min(f,f%4+4*limit), "plan")
                    require((need==2) == (d==0 and c==1 and a%4==3 and b%4==3), "obstruction")
    require(not valid(3,1,0,0), "unreachable negative single")
    rng = Random(202612280306)
    cases = [(k,x) for k in range(1,11) for x in range(1<<k)]
    for k in (15,16,31,32,33,63,64,65,96,127,128):
        cases.extend((k,rng.getrandbits(k)) for _ in range(24))
    for n in range(65):
        cases.append((128,sum(1 << (2*j+1) for j in range(n))))
    bad = int("0001110101011100010101"[::-1],2)
    late = int.from_bytes(b"\x9f"*16,"little")
    require(histogram(marks(bad)) == (3,3,1,0), "two-word obstruction")
    require(histogram(marks(late)) == (1,0,15,1), "fixed cost witness")
    cases += [(22,bad),(128,late),(128,(1<<128)-1),(128,0)]
    tests = 0
    for k,x in cases:
        parts = histogram(marks(x))
        for limit in range(oracle(*parts),3):
            require(decode(encode(x,limit),limit,k) == x, "formal product")
            tests += 1
    print("all count tuples", sum(hist.values()), sorted(hist.items()), "formal products", tests)
    oracle.cache_clear()


def read_rows(r):
    src = ROOT / "build/row-groups-inputs" / (r["case"]+".pmm1")
    m = int(r["m"])
    buf = src.read_bytes()
    require(sha256(buf[64:64+128*m+512]).hexdigest() == r["inputs"], "input digest")
    require(sha256(buf[64+128*m+512:64+144*m+512]).hexdigest() == r["answer"], "answer digest")
    raw = buf[64:64+128*m].translate(bytes.maketrans(b"\x00\x01", b"01"))
    return Counter(histogram(marks(int(raw[i:i+128][::-1],2))) for i in range(0,len(raw),128))


def analyze_case(r, data):
    m = int(r["m"])
    freq = read_rows(r)
    def total(fn):
        return sum(count*fn(*k) for k,count in freq.items())
    f = total(size)
    n = total(lambda a,b,c,d:b+c)
    window = total(lambda a,b,c,d:14+20*(size(a,b,c,d)//4)+8*(size(a,b,c,d)%4))
    require((sum(freq.values()),f,n,window) == tuple(int(r[z]) for z in
            ("m","signed","negative","scan_window")), "reconstruction")
    minimum = next(k for k in (0,1,2) if all(open_part(*t,k) is not None for t in freq))
    result = dict(m=m, minimum=minimum, f=f)
    for name in ("aligned","tuned","window","stagger","index"):
        result[name] = data[r["case"],name,"full"]
        result[name+"_setup"] = data[r["case"],name,"setup"]
    require(result["stagger"]-window == 2339 and result["window"]-window == 2336 and
            result["aligned"]-int(r["scan_aligned"]) == result["tuned"]-int(r["scan_tuned"]) == 1583,
            "changed measured controls")
    for name,k in (("two",2), ("adaptive",minimum)):
        saved = total(lambda a,b,c,d:max(0,size(a,b,c,d)//4-k))
        result[name] = result["stagger"] - saved
    result["pipe"] = result["two"] + total(lambda a,b,c,d:int(size(a,b,c,d)>=12))
    # Zero B_0 is available because only P_1 can address the first column by itself.
    words = total(lambda a,b,c,d:(size(a,b,c,d)+3)//4)
    result.update(padded=2339+12*m+20*words,pad_bytes=4*words-f)
    require(result["two"]-2339 <= int(r["scan_tuned"]), "no row penalty")
    return result


def report():
    with (BASE/"arm/counts.csv").open() as f:
        data = {(r["case"],r["method"],r["phase"]):int(r["insns"]) for r in csv.DictReader(f)}
    groups = defaultdict(list)
    with (BASE/"cases.csv").open() as f:
        for row in csv.DictReader(f):
            out = analyze_case(row, data)
            groups[row["band"] if row["band"] in ("public","columns") else "artificial"].append(out)
            groups["all"].append(out)
    require([len(groups[g]) for g in ("public","columns","artificial","all")] == [14,7,24,45], "bands")
    for name,rs in groups.items():
        print(name,len(rs),"modes",sorted(Counter(r["minimum"] for r in rs).items()),
              "added zero bytes",sum(r["pad_bytes"] for r in rs))
        for variant in ("two","adaptive","pipe"):
            savings = sum(r["stagger"]-r[variant] for r in rs)
            print(variant, "delta from stagger", savings, "per row", round(savings/sum(r["m"] for r in rs),3))
            for ref in ("window","stagger","aligned","tuned","index","padded"):
                ratios = [r[ref]/r[variant] for r in rs]
                win,eq = sum(x>1 for x in ratios), sum(x==1 for x in ratios)
                line = f"  {ref:9s} {median(ratios):.5f} {win}/{eq}/{len(rs)-win-eq}"
                if ref+"_setup" in rs[0]:
                    for uses in (1,16,128):
                        budget = [(r[ref+"_setup"]-r["stagger_setup"]+uses*(r[ref]-r[variant]))/r["m"] for r in rs]
                        line += f" {median(budget):.2f}({sum(x>0 for x in budget)})"
                print(line)


if __name__ == "__main__":
    cli = argparse.ArgumentParser(description=__doc__)
    cli.add_argument("--corpus", action="store_true")
    args = cli.parse_args()
    check()
    if args.corpus:
        report()
