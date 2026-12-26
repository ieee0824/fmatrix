"""Independent frontier at EVERY descriptor count. Decode the actual row widths and check all sums."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from functools import cache
from struct import unpack_from

from armprobe.report import require
import factor_inputs
import row_bands
import row_compact
import row_fragments
import row_grid
import row_match
import row_order

ROOT = row_fragments.ROOT/"intervals"
NEW = ("free4", "short4", "exact4")
NAMES = ("dense", "direct16", "local6", "part4", *NEW)
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 3 for b in NAMES[:i]]


def frontier(x, q):
    """Shortest prefix ending at each used coordinate, by number of groups."""
    dp, pred = [{0: 0}], [{}]
    for j, right in enumerate(x):
        costs, prev = {}, {}
        for i in range(j, -1, -1):
            width = right+1-x[i]
            if width > q:
                break
            for k, length in dp[i].items():
                if k+1 not in costs or length+width < costs[k+1]:
                    costs[k+1], prev[k+1] = length+width, (i, width)
        dp.append(costs)
        pred.append(prev)
    n, z = len(x), dp[-1]
    first = min(z)
    exact = min(k for k, length in z.items() if length == n)
    require(sorted(z) == list(range(first, n+1)), "skipped count")
    require(all(z[k-1]+z[k+1] >= 2*z[k] for k in range(first+1, n)), "nonconvex frontier")

    def path(k):
        j, rev = n, []
        while j:
            j, w = pred[j][k]
            rev.append((x[j], w))
            k -= 1
        return rev[::-1]

    return path(first), path(exact), [z[i]-z[i+1] for i in range(first, exact)]


def fixed(x, q=4, n=128):
    require(n % q == 0, "fixed interval grid")
    anchors = []
    for v in x:
        if not anchors or v >= anchors[-1]+q:
            anchors.append(v)
    return [(min(v, n-q*(len(anchors)-i)), q) for i, v in enumerate(anchors)]


def selected(raw, m):
    for off in range(64, 64+128*m, 128):
        x = [j for j, v in enumerate(raw[off:off+128]) if v]
        require(len(x) == 16, "degree")
        choices = []
        for s in range(2):
            y = x[s:]+x[:s]
            pairs = [((j-i) % 128, i) for i, j in zip(y[::2], y[1::2])]
            gaps = sorted(k for k, _ in pairs)
            if gaps[-2] <= 32 and all(k < 57 or (k == 57 and not i%2) for k, i in pairs):
                choices.append((max(gaps), sum(gaps), s, pairs))
        a = min(choices)[-1]
        lo = min(range(8), key=lambda i: (a[i][0], i))
        hi = max(range(8), key=lambda i: (a[i][0], i))
        yield [a[lo], a[hi]]+[z for i, z in enumerate(a) if i not in (lo, hi)]


def decode(shapes, b, c, rows, last, variable):
    rank, table, pos = {}, [], 0
    for d, x, w in shapes:
        y = (x+d) % 128
        if variable:
            desc = x | y << 7 | (w-1) << 14
            x, y, w = desc & 127, desc >> 7 & 127, (desc >> 14)+1
        else:
            require(w == 4, "fixed width")
        require(x+w <= 128, "crossed boundary")
        for i in range(4):
            if i < w:
                require((d, x+i) not in rank and pos <= (d-1)*128+x, "bad interval rank")
                rank[d, x+i] = pos+i
            # Always perform four writes. Later stores can overwrite the suffix.
            table[pos+i:pos+i+1] = [tuple(b[4*((x+i)%128)+j]+b[4*((y+i)%128)+j] for j in range(4))]
        pos += w
    if last:
        for i in range(0, 128, 2):
            rank[57, i] = pos
            table[pos:pos+1] = [tuple(b[4*i+j]+b[4*((i+57)%128)+j] for j in range(4))]
            pos += 1
    require(pos <= 7232 and len(table) <= pos+3*variable, "guard overflow")
    widths = (11, 13, 12, 12, 12, 12, 12, 12)
    shifts = (0, 11, 24, 36, 48, 60, 72, 84)
    for idx, row in enumerate(rows):
        ids = [rank[p] for p in row]
        bits = sum(i << s for i, s in zip(ids, shifts))
        reads = [(bits >> s) & ((1 << w)-1) for s, w in zip(shifts, widths)]
        require(reads == ids, "96-bit rank")
        require(tuple(map(sum, zip(*(table[i] for i in reads)))) == c[idx*4:idx*4+4], "output")


def plan(r, old):
    raw = (row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes()
    factor_inputs.check(raw, r)
    m = int(r["m"])
    rows, used = list(selected(raw, m)), defaultdict(set)
    for row in rows:
        for d, x in row:
            used[d].add(x)
    last = int(57 in used)
    require(last == int(old["last"]) and sum(map(len, used.values())) == int(old["pairs"]), "support")
    used.pop(57, None)
    fixed4, short4, exact4, drops = [], [], [], []
    for d, xs in sorted(used.items()):
        x = sorted(xs)
        a, b, savings = frontier(x, 4)
        c = fixed(x)
        require(len(a) == len(c), "greedy not minimal")
        for dest, src in ((fixed4, c), (short4, a), (exact4, b)):
            dest.extend((d, v, w) for v, w in src)
        drops.extend(savings)
    b = unpack_from("<512b", raw, 64+128*m)
    c = unpack_from(f"<{4*m}i", raw, 64+128*m+512)
    for schedule in (fixed4, short4, exact4):
        decode(schedule, b, c, rows, last, schedule is not fixed4)
    u, length = sum(map(len, used.values())), sum(z[2] for z in short4)
    require(len(fixed4) <= int(old["part4"]) and length-u == sum(drops) and
            sum(z[2] for z in exact4) == u, "frontier endpoints")
    row = {k: old[k] for k in ("case", "m", "inputs", "pairs", "last", "bands", *row_fragments.PLANS)}
    row.update(U=u, Kmin=len(fixed4), LminK=length, Kexact=len(exact4),
               deltas=" ".join(f"{a}:{b}" for a, b in sorted(Counter(drops).items())))
    costs = sizes(r, row)
    row.update({k+"_B": sum(costs[k]) for k in NAMES[3:]})
    return row


def records(write):
    refs = {**row_bands.references(write), **row_grid.archive(write)}
    old = {**row_fragments.ledger(), **row_grid.archive(False)}
    require(len(refs) == 48 and refs.keys() == old.keys(), "interval inventory")
    return refs, old


@cache
def ledger():
    refs, old = records(False)
    rows = row_compact.read(ROOT/"plans.csv")
    require([r["case"] for r in rows] == list(refs), "interval roster")
    for r in rows:
        require(all(r[k] == old[r["case"]][k] for k in ("m", "inputs", "pairs", "last", "part4")), "metadata")
        costs = sizes(refs[r["case"]], r)
        require(all(sum(costs[k]) == int(r[k+"_B"]) for k in NAMES[3:]), "totals")
    return {r["case"]: r for r in rows}


def sizes(ref, row):
    result = row_fragments.sizes(ref, row)
    m, h, u, k, length, top = (int(row[x]) for x in ("m", "last", "U", "Kmin", "LminK", "Kexact"))
    require(k <= top <= k+length-u and u <= length <= 4*k <= 4*int(row["part4"]), "frontier")
    result["free4"] = (12*m+2*k+1, 8*(4*k+64*h))
    result["short4"] = (12*m+2*k+1, 8*(length+3+64*h))
    result["exact4"] = (12*m+2*top+1, 8*(u+3+64*h))
    regions = 1+int(u > 2048)+int(u > 4096)
    result["shape4"] = (12*m+2*k+1+16*regions, 8*(u+64*h))
    return result


def check(refs, plans, names):
    rows = ledger()
    require(plans.keys() == refs.keys() and len(refs) in (15, 24), "interval cohort")
    for key, plan_info in plans.items():
        costs = sizes(refs[key], rows[key])
        require(plan_info == {k: costs[k.removeprefix("setup-")] for k in names}, key+": interval sizes")


def check_plans(refs, plans):
    check(refs, plans, NAMES)


class Pack:
    NAMES = tuple("setup-"+s for s in ("part4", *NEW))
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in ("part4", *NEW)]

    @staticmethod
    def check_plans(refs, actual):
        check(refs, actual, Pack.NAMES)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    refs, old = records(True)
    row_order.output(ROOT/"plans.csv", (plan(r, old[k]) for k, r in refs.items()), args.check)
    print("Verified frontiers, ranks and every output for", len(ledger()), "inputs")
