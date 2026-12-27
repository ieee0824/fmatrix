"""Independent occupancy and correction counts for three local subset tables."""
from array import array
from functools import cache
from random import Random

from armprobe.product_cases import Problem
from armprobe.report import require
from exploration.rivals.thirteenth.build import check_windows
from exploration.rivals.thirteenth.build import detect_groups
import factor_inputs
import row_groups
import row_match
import row_projection
import row_repair_cases as cases
import row_residue

SIZES = (4099, 65543)
FAMILIES = ("eight4", "six6", "eight5")
STYLES = ("eighth", "every", "diffuse", "library")


def roster():
    for m in SIZES:
        for f, fam in enumerate(FAMILIES):
            for j, style in enumerate(STYLES):
                yield m, fam, style, 202701080000+16*m+4*f+j


def generate():
    row_match.FIXTURES.mkdir(parents=True, exist_ok=True)
    for m, fam, style, seed in roster():
        rng = Random(seed)
        n = row_projection.FAMILIES[fam][0]
        image = rng.sample(range(128), n)
        b = array("b", rng.randbytes(512))
        a = array("b", [0])*(128*m)
        active = set()
        pool = [rng.sample(range(n), 16) for _ in range(64)] if style == "library" else None
        for i in range(m):
            if style == "diffuse":
                src = rng.sample(range(n), 16)
            elif style == "library":
                src = rng.choice(pool)
            else:
                src = set(row_projection.select(rng, fam))
                if style == "every" or i % 8 == 0:
                    src = cases.modify(rng, src, fam, n, False)
            require(len(set(src)) == 16, "degree")
            active.update(src)
            for t in src:
                a[128*i+image[t]] = 1
        require(len(active) == n, "coverage")
        name = f"transfer-{fam}-{style}-{m}"
        raw, inputs, answer = row_groups.raw_input(Problem(name, m, 128, 4, a, b))
        r = dict(suite=fam+"-"+style, case=name, seed=seed, m=m, k=128, n=4, degree=16, live=n,
                 inputs=inputs, answer=answer)
        factor_inputs.check(raw, r)
        path = row_match.FIXTURES/(name+".pmm1")
        if path.exists():
            require(path.read_bytes() == raw, "conflicting fixture "+name)
        else:
            path.write_bytes(raw)
        yield r


def block_stats(out, label, shapes, masks):
    dims = sorted(len(m) if not isinstance(m, int) else m for m in masks)
    width = max(3, *(3*(x-1).bit_length()-j for j, x in enumerate(dims)))
    extra = max((1 << (n//2))+(1 << ((n+1)//2)) for n in shapes)
    require(width <= 42 and all(1 <= x <= 1 << ((width+j)//3) for j, x in enumerate(dims)), "width")
    for j, x in enumerate(dims):
        out[label+"_n"+str(j)] = x
    out[label+"_width"] = width
    out[label+"_temp"] = extra
    out[label+"_cols"] = sum(shapes)+1


@cache
def pattern(n):
    _, width, quota, pivot, t, blocks, old, final, _ = next(
        entry for entry in check_windows.cases() if entry[1]*len(entry[2]) == n)
    local = [check_windows.visible(width, quota, block) for block in blocks]
    plain = [item[2] for item in local]
    normal = [item[3] for item in local]
    assert tuple(map(len, plain)) == old
    move = 0 if t is None else (1 << t)
    donor = {mask for mask in plain[0] if mask in normal[0] or not mask & move or (mask ^ move) not in plain[0]}
    live = [donor, *(plain[j] | {v | move for v in normal[j]} for j in (1, 2))]
    require(tuple(map(len, live)) == final, "template lengths")
    # The code at index zero gives the dummy value on an outlier row.
    # Local bit order need not be the order of the detected columns.
    def start(i):
        def rank(mask):
            return sum(1 << j for j, x in enumerate(blocks[i]) if (mask >> x) & 1)
        return min((x for x in live[i] if not (i and x & move)), key=rank)
    return blocks, pivot, move, plain, live, [start(i) for i in range(3)]


def describe(r, collect=None):
    n = int(r["live"])
    rows = row_residue.positions(r)
    masks = [sum(1 << j for j in row) for row in rows]
    frames = [masks[k:k+64] for k in cases.windows(len(masks))]
    route, result = detect_groups.detect(frames, list(range(n)), retry=True)
    out = dict(case=r["case"], route=route, nomove_full=0, transfer_full=0, moved=0)
    if "common_status" not in r:
        profile = cases.profile(rows, [v for f in cases.samples(rows, n) for v in f], n)
        out.update({"fit_"+k: v for k, v in profile.items()})
    else:
        for field in ("status", "q", "terms", "check_bits", "swaps", "rewrites", "gaps"):
            out["fit_"+field] = r["common_"+field]
    sizes = [(n-1+j)//3 for j in range(3)]
    natural = [{(x >> sum(sizes[:j])) & ((1 << size)-1) for x in masks} for j, size in enumerate(sizes)]
    block_stats(out, "observed", sizes, natural)
    if collect is not None:
        collect["observed"] = list(zip(sizes, natural))
    blocks, pivot, move, plain, tables, dummy = pattern(n)
    local = list(map(len, blocks))
    moved = [size+int(move != 0 and j > 0) for j, size in enumerate(local)]
    block_stats(out, "nomove", local, plain)
    block_stats(out, "transfer", moved, tables)
    observed, used = [set() for _ in range(3)], [set() for _ in range(3)]
    if result is not None:
        order = [j for _, group in sorted(result, key=lambda x: (-x[0], min(x[1]))) for j in sorted(group)]
        require(sorted(order) == list(range(n)), "group memberships")
        remap = {x: 1 << i for i, x in enumerate(order)}
        groups = [sum(1 << j for j in block) for block in blocks]
        for row in rows:
            x = sum(remap[i] for i in row)
            a, b, c = (x & g for g in groups)
            observed[0].add(a)
            observed[1].add(b)
            observed[2].add(c)
            if not all(y in z for y, z in zip((a, b, c), plain)):
                out["nomove_full"] += 1
            # Exhaust all three assignments of the moving point. Prefer
            # the first recipient over the second exactly as in Go.
            tests = [(a, b, c)]
            if a & move:
                tests.extend([(a ^ move, b | move, c), (a ^ move, b, c | move)])
            found = next((t for t in tests if all(v in tab for v, tab in zip(t, tables))), None)
            if found is None:
                found = dummy
                out["transfer_full"] += 1
            else:
                out["moved"] += int(found != (a, b, c))
                require(sum(found) == (found[0] | found[1] | found[2]) == x & ~(1 << pivot), "bad transfer")
            for z, item in zip(used, found):
                z.add(item)
        if collect is not None:
            for key, sets in (("grouped", observed), ("transfer", tables), ("trimmed", used)):
                collect[key] = []
                for i, group in enumerate(sets):
                    axes = blocks[i][:]
                    if i > 0 and move and key != "grouped":
                        axes.append(move.bit_length()-1)
                    local_ids = {sum(((x >> p) & 1) << j for j, p in enumerate(axes)) for x in group}
                    require(len(local_ids) == len(group), "non-injective compression")
                    collect[key].append((len(axes), local_ids))
    else:
        # Declines have no per-table costs. Keep a constant schema.
        observed = used = [1, 1, 1]
    block_stats(out, "grouped", local, observed)
    block_stats(out, "trimmed", moved, used)
    return out
