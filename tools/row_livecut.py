"""Build independent live-cut byte images from the public and synthetic matrices."""
from argparse import ArgumentParser
from hashlib import sha256
from pathlib import Path
import os
import subprocess

from armprobe.report import require
from exploration.rivals.seventeenth.codec import check_cut_pairs as oracle
import row_compact
import row_compactcut
import row_match
from row_order import output
import row_recut


ROOT = row_recut.ROOT/"live"
ORIGINAL = row_compactcut.ORIGINAL
CONTROLS = row_recut.NAMES[:6]
VARIANTS = ("stage-", "live-")
NAMES = CONTROLS+ORIGINAL+tuple(x+y for x in VARIANTS for y in ORIGINAL)
PAIRS = [(u, v) for i, u in enumerate(NAMES) for v in NAMES[:i]]
MODE = {"unit-many": 8, "unit-two": 9, "many": 2, "low3": 3, "pair2": 4, "pair3": 5}
PRIMARY = [f"{a}{x}/{b}{x}" for x in ORIGINAL
           for a, b in (("stage-", ""), ("live-", "stage-"), ("live-", ""))]
PRIMARY += [f"live-{x}/{y}" for x in ORIGINAL for y in CONTROLS]
PRIMARY += ["live-pair2/live-unit-two", "live-pair2/live-many", "live-pair3/live-pair2",
            "live-pair3/live-many", "live-many/live-unit-many"]


def compile_groups(tree, keys, a, rebase, unit):
    """Classify columns by the first changed edge on the path to the root.

    Determine which directions must exist before substitutions from the
    input rows, independently of the Go backward physical-slot analysis.
    """
    used = {x for _, ids in keys for x in ids}
    ops = [[] for _ in range(8)]
    if unit:
        ops[0] = [(u, u-1-(u == 129)) for u in sorted(used)]
        return rebase, ops
    k = len(tree)
    common = False
    root = flip = 0
    if rebase:
        for i, (x, _, q) in enumerate(tree):
            if len(set(a[x::k])) == 1:
                root, flip = i, q ^ a[x]
                common = True
                break
    graph = [[] for _ in range(k)]
    for i, (_, p, _) in enumerate(tree[1:], start=1):
        graph[i].append((p, i ^ (128*flip)))
        graph[p].append((i, i ^ (128*(1-flip))))
    # List the edges in child-to-parent order for every input column.
    paths = {root: []}
    queue = [root]
    for v in queue:
        for u, edge in graph[v]:
            if u not in paths:
                # Traversal went from v to u; we need the slot whose
                # value is the signed sum on the u side of the cut.
                paths[u] = [edge ^ 128]+paths[v]
                queue.append(u)
    path = []
    v = root
    while True:
        path.append(v)
        if v == 0:
            break
        v = tree[v][1]
    order = path+[i for i in range(k) if i not in path]
    initialized = set()
    links = []
    for v in order:
        x, _, q = tree[v]
        sign = q ^ flip
        if sign or not common:
            ops[7-sign].append((x,))
        live = [z for z in paths[v] if z in used or z ^ 128 in used]
        if not live:
            continue
        dest = live[0]
        fresh = dest not in initialized
        ops[sign + (0 if fresh else 2)].append((dest, x))
        if fresh:
            initialized.add(dest)
            if dest ^ 128 in used:
                ops[5].append((dest,))
            if len(live) > 1:
                links.append((live[1], dest))
    ops[4] = links[::-1]
    return common, ops


def generate():
    manifest, profiles = [], []
    for source in row_recut.archive(True).values():
        name = source["case"]
        m, k = int(source["m"]), int(source["k"])
        raw = (row_match.FIXTURES/(name+".pmm1")).read_bytes()
        a = raw[64:64+m*k]
        tree = row_recut.column_tree(raw, m, k)
        signed, units = row_recut.encode(raw, m, k)
        row = dict(case=name, inputs=source["inputs"], answer=source["answer"])
        for label in ORIGINAL:
            unit = label.startswith("unit-")
            keys = units if unit else signed
            width = row_recut.FIXED.get(label, 0)
            rules = int(source[label+"_rules"])
            accepted = rules >= 0
            digest = "-"
            size = int(source[label+"_left"])
            if accepted:
                ans = oracle.plan(keys, floor=3 if label == "low3" else None, width=width)
                require(len(ans[2]) == rules, name+" "+label+" rule count")
                payload = oracle.payload(([], keys, None, None), ans, width)[1+int(bool(width)):]
            for rebase, prefix in enumerate(VARIANTS):
                key = prefix+label
                common = False
                lengths = [0]*8
                if accepted:
                    common, ops = compile_groups(tree, keys, a, bool(rebase), unit)
                    lengths = list(map(len, ops))
                    image = bytearray([1+width+8*int(common), *lengths, rules & 255, rules >> 8])
                    image.extend(x for group in ops for pair in group for x in pair)
                    image.extend(payload)
                    digest, size = sha256(image).hexdigest(), len(image)
                manifest.append(dict(case=name, mode=MODE[label], rebase=rebase, left_B=size, sha256=digest))
                row[key+"_left"] = size
                row[key+"_shared"] = int(common)
                row[key+"_raw"] = sum(lengths[:4])
                row[key+"_links"] = lengths[4]
                row[key+"_mirrors"] = lengths[5]
                row[key+"_base"] = sum(lengths[6:])
        profiles.append(row)
    require(len(manifest) == 720 and len(profiles) == 60, "live-cut roster")
    return manifest, profiles


def archive(write=False):
    refs = row_recut.archive(write)
    meta = row_compact.read(ROOT/"profiles.csv")
    require(len(meta) == len(refs), "live-cut profiles")
    for r, s in zip(refs.values(), meta, strict=True):
        require(all(r[k] == s[k] for k in ("case", "inputs", "answer")), "live-cut source")
        r.update(s)
    return refs


def base(label):
    return label.removeprefix("setup-").removeprefix("stage-").removeprefix("live-")


def costs(r):
    all_old = row_recut.costs(r)
    return {x: (int(r[x+"_left"]), all_old[base(x)][1]) if x.startswith(VARIANTS) else all_old[x] for x in NAMES}


def cap(label, r):
    return row_recut.cap(base(label), r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 60, "live-cut plans")
    for name, r in refs.items():
        expected = {("setup-" if setup else "")+x: v for x, v in costs(r).items()}
        require(actual[name] == expected, f"{name}: {actual[name]} != {expected}")


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-"+x, "setup-"+y) for x, y in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, setup=True)


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    p.add_argument("--prepare", action="store_true", help="rebuild the independent profiles")
    p.add_argument("--go", action="store_true", help="also compare full byte images and basis vectors")
    args = p.parse_args()
    if not (args.go or args.prepare):
        import row_recovery
        output(ROOT/"recovery.csv", row_recovery.recovery("row-livecut", "row-livecut-pack", archive(), PAIRS), args.check)
        raise SystemExit
    manifest, profiles = generate()
    output(ROOT/"images.csv", manifest, args.check)
    output(ROOT/"profiles.csv", profiles, args.check)
    if args.go:
        env = dict(os.environ, FMATRIX_RECUT_INPUTS=str(row_match.FIXTURES.resolve()),
                   FMATRIX_LIVE_IMAGES=str((ROOT/"images.csv").resolve()))
        subprocess.run(["go", "test", "-count=1", "-v", "-run", "^TestLiveCutFixtures$", "./internal/indexpanel"],
                       cwd=Path(__file__).resolve().parents[1], env=env, check=True)
    print("verified", len(profiles), "inputs,", len(manifest), "plans")
