"""Independent set-based cost oracle for selective preparation and 16-row blocks."""
from argparse import ArgumentParser
from bisect import bisect_right

from armprobe.report import require
import row_compact
import row_match
import row_offsets
from row_order import output
import row_recovery
import row_windows

ROOT = row_windows.ROOT.parent/"used"
NEW = ("used5", "arc24", "arc25")
NAMES = ("dense", "direct16", "shape4", "win6", "carry4", "stride5", "stride7", "rank6", "rank5", *NEW)
ARM = (*NAMES[2:], "direct16", "dense")
SETUP = NAMES[2:]
PAIRS = [(a, b) for i, a in enumerate(NAMES) if a in NEW for b in NAMES[:i]]


def properties(raw, m):
    # Do not call the implementation's mask or atom rank functions.
    # Every set of selected columns is identified by its 128-bit support.
    bounds = [128*i//14 for i in range(15)]
    sections = [(1 << y)-(1 << x) for x, y in zip(bounds, bounds[1:])]
    used, starts = set(), []
    compact = {24: 0, 25: 0}
    for off in range(64, 64+128*m, 128):
        xs = [x for x, a in enumerate(raw[off:off+128]) if a]
        require(len(xs) == 16, "wrong degree")
        gap = max(range(16), key=lambda j: (xs[j]-xs[j-1]) % 128)
        start = xs[gap]
        require((start-xs[gap-1]) % 128 >= 105, "invalid local row")
        block = bisect_right(bounds, start)-1
        mask = sum(1 << x for x in xs)
        for j in (1, 2):
            part = mask & sections[(block+j) % 14]
            used.add(part)
            mask ^= part
        require(mask and not mask & ~(sections[block] | sections[(block+3) % 14]), "wrong outer set")
        used.add(mask)
        starts.append(start)
        if len(starts) == 16:
            starts.sort()
            widest = max(y-x for x, y in zip(starts, starts[1:]+[128+starts[0]], strict=True))
            for width in compact:
                compact[width] += int(129-widest <= width)
            starts.clear()
    require(len(starts) == m % 16 and len(used) <= min(3*m, 9665), "stream size")
    return dict(active=len(used), shared_zero=int(0 in used),
                short24=compact[24], short25=compact[25])


def inventory():
    for name, r in row_windows.archive(True).items():
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        yield {**r, **properties(raw, int(r["m"]))}


def archive(write=False):
    base = row_windows.archive(write)
    items = row_compact.read(ROOT/"inputs.csv")
    require(len(base) == len(items), "used cohort")
    for r, row in zip(base.values(), items, strict=True):
        require(all(row[k] == v for k, v in r.items()), "changed window input")
    return {r["case"]: r for r in items}


def costs(r):
    m, u, z, n24, n25 = (int(r[t]) for t in ("m", "active", "shared_zero", "short24", "short25"))
    require(0 <= n24 <= n25 <= m//16 and z in (0, 1) and 1 <= u <= min(3*m, 9665), "active metadata")
    ref = row_offsets.costs(r)
    rows = {a: ref[a] for a in NAMES if a not in NEW}
    rows["used5"] = (5*m+56+2*(u-z), 8*(u+80))
    for width, n in ((24, n24), (25, n25)):
        rows["arc"+str(width)] = (2048+52*(m//16)-4*n+(26*(m%16)+7)//8, ref["stride7"][1])
    return rows


def reads(method, r):
    # Number of dynamic work-buffer access records during construction,
    # corresponding bytes, and number of 8 B reads during the scan per row.
    if method == "used5":
        b = 12*row_offsets.normal(4)+16*row_offsets.normal(5)
        # Each regular sum uses one LDM reported as 2 words. Each active
        # rank uses 2 LDRD instructions reported as two 8-byte loads.
        require(b == 548, "half tables")
        p = int(r["active"])-int(r["shared_zero"])
        return 2*b+2*p, 8*(b+2*p), 3
    before, q = row_offsets.guest_reads("stride7" if method in ("arc24", "arc25") else method)
    return 2*before, 8*before, q


def validate(refs, actual, setup):
    require(refs.keys() == actual.keys() and len(actual) == 27, "used roster")
    for name, r in refs.items():
        wanted = costs(r)
        if setup:
            wanted = {"setup-"+k: wanted[k] for k in SETUP}
        require(actual[name] == wanted, name+": wrong active footprint")


def check_plans(refs, actual):
    validate(refs, actual, False)


class Pack:
    NAMES = tuple("setup-"+a for a in SETUP)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS if b in SETUP]

    @staticmethod
    def check_plans(refs, actual):
        validate(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"inputs.csv", inventory(), args.check)
    else:
        pairs = [(a, b) for a, b in PAIRS if b in SETUP]
        rows = row_recovery.recovery("row-used", "row-used-pack", archive(), pairs)
        output(ROOT/"recovery.csv", rows, args.check)
