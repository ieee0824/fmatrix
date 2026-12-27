"""m行×k列の二値行列を短い表に分ける。入力に次数・属性名・ラベルは不要。"""
import argparse
import csv
import hashlib
from pathlib import Path
import random
import struct
import sys
from statistics import median


def signatures(a, m, k):
    assert 0 < m and 0 < k <= 128 and len(a) == m*k
    out = [0] * k
    for i in range(m):
        for j, x in enumerate(a[i*k:i*k+k]):
            if x:
                assert x == 1
                out[j] |= 1 << i
    return out


def path(sig, live, m):
    """絶対相関の二乗が大きい辺で別の道の端をつなぐ。常数列も許す。"""
    counts = [v.bit_count() for v in sig]
    edges = []
    for i, a in enumerate(live):
        u = counts[a]
        for b in live[:i]:
            v = counts[b]
            t = m*(sig[a] & sig[b]).bit_count() - u*v
            w = t*t / max(1, u*(m-u)*v*(m-v))
            edges.append((-w, b, a))
    owner = {j: (j,) for j in live}
    for w, a, b in sorted(edges):
        x, y = owner[a], owner[b]
        if x is y or a not in (x[0], x[-1]) or b not in (y[0], y[-1]):
            continue
        z = (x if x[-1] == a else x[::-1]) + (y if y[0] == b else y[::-1])
        for j in z:
            owner[j] = z
        if len(z) == len(live):
            break
    return owner[live[0]]


def periodic(p, mask):
    if not mask & 1:
        return 0
    if mask == 1:
        return p
    tail = mask ^ 1
    step = (tail & -tail).bit_length() - 1
    runs = (p-1)//step + 1
    return step if mask == ((1 << (runs*step))-1)//((1 << step)-1) else 0


def tag(p, split, add):
    if split == (1 << p)-1:
        return 0
    if not (split | add):
        return 1
    if split and add:
        return 4
    step = periodic(p, split | add)
    if split:
        return 4 + step if 1 <= step <= 123 else 2
    return 127 + step if 1 <= step <= 128 else 3


def extend(classes, col):
    """子は常に元の 0,1 順。補集合は数値和にだけ用いる。"""
    split = ones = 0
    new = []
    p = len(classes)
    for i, group in enumerate(classes):
        hi = group & col
        lo = group ^ hi
        if lo:
            new.append(lo)
        if hi:
            new.append(hi)
            if lo:
                split |= 1 << i
            else:
                ones |= 1 << i
    zeros = ((1 << p)-1) ^ ones ^ split
    flip = ones.bit_count() > zeros.bit_count()
    extra = zeros if flip else ones
    op = tag(p, split, extra)
    n = (p+7)//8
    length = n*((op in (2, 4)) + (op in (3, 4)))
    return new, flip, op, split, extra, length


def costs(sig, m, order):
    result = [[] for _ in order] + [[]]
    for start in range(len(order)):
        classes = [(1 << m)-1]
        meta, adds = 3, 0
        for last in range(start, len(order)):
            classes, flip, op, split, extra, length = extend(classes, sig[order[last]])
            meta += 2 + length
            adds += split.bit_count() + extra.bit_count() + flip
            size = len(classes)
            bits = (size-1).bit_length()
            cost = 8*(meta + 8*size) + m*bits
            result[last+1].append((start, cost, adds, size))
    return result


def solve(sig, m, limit=8, cap=256):
    live = tuple(j for j, s in enumerate(sig) if s) or (0,)
    corr = path(sig, live, m)
    orders = dict.fromkeys((live, corr, corr[::-1]))
    plans = {}
    # 語の最後の1バイトだけ切上げ。目的はまず総ビット、次に構築加算、次に表数。
    for number, order in enumerate(orders):
        graph = costs(sig, m, order)
        for bound in (None, cap):
            last = {0: (0, 0, ())}
            for g in range(1, min(len(order), limit)+1):
                level = {}
                for right, candidates in enumerate(graph):
                    best = None
                    for left, local, adds, count in candidates:
                        if (bound and count > bound) or left not in last:
                            continue
                        p, q, steps = last[left]
                        key = (p + local, q + adds, steps + (right,))
                        if best is None or key < best:
                            best = key
                    if best is not None:
                        level[right] = best
                last = level
                if len(order) not in level or g < min(3, len(order)):
                    continue
                c, a, steps = level[len(order)]
                first = (0,) + steps[:-1]
                groups = tuple(order[i:j] for i, j in zip(first, steps))
                code = (c + 8, a, g, number, groups)
                names = []
                if bound is None:
                    if number == 0:
                        names += ["natural3"] if g == 3 else []
                    names += ["three"] if g == 3 else []
                    names += ["few"]
                elif bound == cap:
                    names += ["short3"] if g == 3 else []
                    names += ["short"]
                for name in names:
                    if name not in plans or code < plans[name]:
                        plans[name] = code
    return plans


def pack(sig, m, groups):
    header = bytearray([len(groups)])
    codes = [0] * m
    width = 0
    for group in groups:
        cols = bytearray()
        stages = bytearray()
        classes = [(1 << m)-1]
        for j in group:
            p = len(classes)
            classes, flip, op, split, extra, _ = extend(classes, sig[j])
            cols.append(j + 128*flip)
            stages.append(op)
            if op in (2, 4):
                stages.extend(split.to_bytes((p+7)//8, "little"))
            if op in (3, 4):
                stages.extend(extra.to_bytes((p+7)//8, "little"))
        header.extend(struct.pack("<BH", len(cols), len(classes)-1))
        header.extend(cols)
        header.extend(stages)
        for state, users in enumerate(classes):
            while users:
                u = users & -users
                codes[u.bit_length()-1] |= state << width
                users ^= u
        width += (len(classes)-1).bit_length()
    payload = sum(x << (width*i) for i, x in enumerate(codes))
    return bytes(header) + payload.to_bytes((width*m+7)//8, "little")


def vector_sum(a, b):
    v = tuple(x+y for x, y in zip(a, b))
    assert all(-32768 <= x <= 32767 for x in v)
    return v


def unpack_and_check(buf, m, k, original, right, expected):
    """数値と一緒に元の支持も別途再構成する。検算用のマスクは実行時には要らない。"""
    pos = 1
    parts = []
    adds = scans = writes = 0
    for _ in range(buf[0]):
        t, n = struct.unpack_from("<BH", buf, pos)
        n += 1
        pos += 3
        cols = buf[pos:pos+t]
        pos += t
        entries = [None] * n
        bias = (0, 0, 0, 0)
        for col in cols:
            if col & 128:
                j = col & 127
                bias = vector_sum(bias, right[4*j:4*j+4])
                adds += 1
        entries[0] = 0, bias
        p = 1
        for col in cols:
            j, flip = col & 127, col >> 7
            delta = tuple((-x if flip else x) for x in right[4*j:4*j+4])
            op = buf[pos]
            pos += 1
            nbytes = (p+7)//8
            s = u = 0
            if op == 0:
                s = (1 << p)-1
            if op in (2, 4):
                s = int.from_bytes(buf[pos:pos+nbytes], "little")
                pos += nbytes
            if op in (3, 4):
                u = int.from_bytes(buf[pos:pos+nbytes], "little")
                pos += nbytes
            if 5 <= op <= 127:
                s = sum(1 << x for x in range(0, p, op-4))
            if op >= 128:
                u = sum(1 << x for x in range(0, p, op-127))
            assert s & u == 0 and (s | u) < 1 << p
            q = dest = p + s.bit_count()
            scans += p
            writes += q
            for i in range(p-1, -1, -1):
                mask, v = entries[i]
                children = (1, 0) if (s >> i) & 1 else (((u >> i) & 1) ^ flip,)
                for bit in children:
                    dest -= 1
                    assert dest >= i
                    change = bit ^ flip
                    entries[dest] = mask | (bit << j), vector_sum(v, delta) if change else v
                    adds += change
            assert dest == 0
            p = q
        assert n == p
        parts.append(entries)
    fields = [(len(v)-1).bit_length() for v in parts]
    width = sum(fields)
    assert len(buf) == pos + (width*m+7)//8
    stream = int.from_bytes(buf[pos:], "little")
    answer = bytearray()
    for r in range(m):
        mask = 0
        acc = (0, 0, 0, 0)
        for table, bits in zip(parts, fields):
            code = stream & ((1 << bits)-1)
            stream >>= bits
            support, x = table[code]
            assert not (support & mask)
            mask |= support
            acc = vector_sum(acc, x)
        for j in range(k):
            assert ((mask >> j) & 1) == original[r*k+j]
        answer.extend(struct.pack("<4i", *acc))
    assert stream == 0 and answer == expected
    counts = list(map(len, parts))
    work = 8*sum(counts)
    return dict(groups=len(parts), entries="/".join(map(str, counts)), peak=max(counts),
                bits=width, header_B=pos, row_B=len(buf)-pos, bytes=len(buf), work_B=work,
                total_B=len(buf)+work, build_adds=adds, build_states=scans, build_writes=writes,
                reads=m*len(parts), row_adds=m*(len(parts)-1))


def solve_cases(root, limit, cap, permute, only):
    sys.path.insert(0, str(root/"tools"))
    import row_categories as source
    base = root/"results"/"row-order"/"categorical"
    with (base/"plans.csv").open() as f:
        ref = {r["case"]: r for r in csv.DictReader(f)}
    with (base/"panels.csv").open() as f:
        panels = {r["case"]: r for r in csv.DictReader(f)}
    with (base/"qemu.csv").open() as f:
        selected = {r["case"]: r for r in csv.DictReader(f)
                    if r["method"] == "selected" and r["phase"] == "full"}
    cache = {}
    for ds in source.DATA:
        if only and ds.name not in only:
            continue
        for meta, p, buf in source.matrices(ds):
            name, m, k = meta["case"], p.m, p.k
            r, panel, sel = ref[name], panels[name], selected[name]
            assert meta["inputs"] == r["inputs"] and meta["answer"] == r["answer"]
            a, b = p.a, p.b
            if permute:
                order = list(range(k))
                random.Random(71267 + k).shuffle(order)
                a = [a[i*k+j] for i in range(m) for j in order]
                b = [b[4*j+t] for j in order for t in range(4)]
            sig = signatures(a, m, k)
            # 列順・二値の行多重集合だけをキーにする。並べ替え版の計画を再利用可能。
            key = (k, tuple(sorted(bytes(a[i*k:i*k+k]) for i in range(m))))
            if key not in cache:
                cache[key] = solve(sig, m, limit, cap)
            results = {}
            for style, plan in sorted(cache[key].items()):
                cost, adds, g, source_id, groups = plan
                if groups not in results:
                    image = pack(sig, m, groups)
                    out = unpack_and_check(image, m, k, a, b, buf[-16*m:])
                    assert out["total_B"] == (cost+7)//8 and out["build_adds"] == adds
                    results[groups] = out
                out = results[groups]
                if style.startswith("short"):
                    assert out["peak"] <= cap
                yield dict(case=name, inputs=meta["inputs"], answer=meta["answer"], permuted=int(permute),
                           mode=style, order=source_id, m=m, k=k, **out,
                           direct8=int(r["nnz"]), panel4=int(panel["bytes"]),
                           selected=int(sel["total_B"]), selected_reads=int(sel["reads"]))


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--root", type=Path, default=Path.cwd())
    ap.add_argument("--limit", type=int, default=8)
    ap.add_argument("--cap", type=int, default=256)
    ap.add_argument("--permute", action="store_true")
    ap.add_argument("--only", nargs="+")
    args = ap.parse_args()
    rows = list(solve_cases(args.root.resolve(), args.limit, args.cap, args.permute, args.only))
    if not args.only:
        assert sum(r["mode"] == "three" for r in rows) == 24
    writer = csv.DictWriter(sys.stdout, list(rows[0]), lineterminator="\n")
    writer.writeheader()
    writer.writerows(rows)
    for name in ("natural3", "three", "few", "short3", "short"):
        got = [r for r in rows if r["mode"] == name]
        if not got:
            print(name, "no feasible case", file=sys.stderr)
            continue
        print(name, len(got), "max", max(v["peak"] for v in got),
              "median bits", median(v["bits"] for v in got),
              "median groups", median(v["groups"] for v in got),
              [(key, sum(v["total_B"] < v[key] for v in got),
                round(median(v["total_B"]/v[key] for v in got), 4))
               for key in ("direct8", "panel4", "selected")],
              "fewer refs", sum(v["reads"] < v["selected_reads"] for v in got),
              file=sys.stderr)


if __name__ == "__main__":
    main()
