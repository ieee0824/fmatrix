"""Independent costs of compact state commands and one-parent arithmetic programs."""
from argparse import ArgumentParser
from collections import Counter

from armprobe.report import require
from exploration.rivals.sixteenth.codec import expand
from exploration.rivals.seventeenth.table.check_stream import encode
from row_order import output
import row_compact
import row_recovery
import row_states

ROOT = row_states.ROOT/"lineage"
NAMES = ("dense", "direct8", "panel-byte", "panel-four", "three", "few", "sparse3", "sparsefew",
         "bytes3", "go3", "short3", "prefix3", "parents3", "sweeps3", "small3", "shortfew",
         "smallfew", "bytesmall", "bytesfew", "fastfew", "prune3", "tight3", "tightfew", "bytetight")
PAIRS = [(a, b) for i, a in enumerate(NAMES) if i >= 4 for b in NAMES[:i]]


def bits(mask):
    while mask:
        bit = mask & -mask
        mask ^= bit
        yield bit


def delete_steps(order, labels):
    # Slow independent oracle. Test feasibility of deleting the next
    # step by checking each leaf word as a subsequence from scratch.
    word = [bit for _, bit in sorted(order)]
    leaves = labels.keys()-{v ^ bit for v, bit in labels.items()}
    paths = []
    for v in leaves:
        path = []
        while v:
            path.append(labels[v])
            v ^= labels[v]
        paths.append(path[::-1])

    def possible(path, candidate):
        seq = iter(candidate)
        return all(bit in seq for bit in path)

    kept = []
    for i, bit in enumerate(word):
        candidate = kept+word[i+1:]
        if not all(possible(path, candidate) for path in paths):
            kept.append(bit)
    require(all(possible(path, kept) for path in paths), "invalid subsequence")
    return len(kept)


def parents(goal, allowed):
    # Integer masks on actual local rows, independent of the Go
    # reconstruction from the sparse command stream.
    todo = set(goal)
    labels = {}
    for depth in range(max(v.bit_count() for v in goal), 0, -1):
        layer = sorted(v for v in todo if v.bit_count() == depth)
        count = Counter(v ^ bit for v in layer for bit in bits(v))
        for v in layer:
            candidates = [bit for bit in bits(v) if v ^ bit in allowed]
            chosen = max((bit for bit in candidates if v ^ bit in todo), default=0)
            if not chosen:
                chosen = max(candidates, key=lambda bit: (count[v ^ bit], bit))
            todo.add(v ^ chosen)
            labels[v] = chosen
    require(todo == labels.keys() | {0}, "parent closure")
    times = {0: (0, 0)}
    levels = set()
    for v in sorted(labels, key=int.bit_count):
        bit = labels[v]
        phase, previous = times[v ^ bit]
        times[v] = (phase+int(bit <= previous), bit)
        levels.add((v.bit_count(), bit))
    passes = set(times.values())-{(0, 0)}
    return [len(levels), len(passes), delete_steps(levels, labels), delete_steps(passes, labels)], len(labels)


def table(p, sig, group):
    classes = [(1 << p.m)-1]
    short, bias, updates, live = 3, 0, 0, 0
    for i, j in enumerate(group):
        flags = tuple(0 if not a & sig[j] else 1 if a & sig[j] == a else 2 for a in classes)
        short += len(encode(j, flags, False))
        classes, flip, _, fork, correction, _ = expand.extend(classes, sig[j])
        bias |= flip << i
        updates += fork.bit_count()+correction.bit_count()
        live += bool(fork or correction)
    goal = {bias ^ sum(p.a[r*p.k+j] << t for t, j in enumerate(group)) for r in range(p.m)}
    require(len(goal) == len(classes) < 256, "roster premise on maximum stage size")
    masks = [(1 << i)-1 for i in range(len(group)+1)]
    forward = {x & mask for x in goal for mask in masks}
    union = forward | {x & ~mask for x in goal for mask in masks}
    require(len(forward) == updates+1, "signed prefix count")
    n = bias.bit_count()

    def tree(stages, moves):
        return 4+n+3*stages+moves, moves, stages

    original = tree(live, updates)
    (a, b, aa, bb), x = parents(goal, forward)
    (c, d, cc, dd), y = parents(goal, union)
    require(x <= updates, "restricted growth")
    choices = [original, tree(a, x), tree(b, x)]
    pruned = [tree(aa, x), tree(bb, x)]
    if y <= updates:
        choices.extend((tree(c, y), tree(d, y)))
        pruned.extend((tree(cc, y), tree(dd, y)))
    return {"prefix": original, "parents": tree(a, x), "sweeps": tree(b, x),
            "small": min(choices), "prune": tree(bb, x), "tight": min(choices+pruned),
            "short": (short, updates, len(group))}


def profile():
    refs = row_states.archive()
    cache = {}
    for row, p, _ in row_states.problems():
        r = refs[p.case]
        sig = expand.signatures(p.a, p.m, p.k)
        key = p.k, tuple(sorted(p.a[i*p.k:(i+1)*p.k] for i in range(p.m)))
        if key not in cache:
            cache[key] = expand.solve(sig, p.m)
        out = dict(case=p.case, inputs=row["inputs"])
        for mode, suffix, tag in (("short3", "3", "three"), ("short", "few", "few")):
            _, adds, _, _, groups = cache[key][mode]
            entries = [table(p, sig, group) for group in groups]
            for method in entries[0]:
                length, moves, steps = map(sum, zip(*(e[method] for e in entries), strict=True))
                out[method+suffix+"_header"] = length+1
                out[method+suffix+"_moves"] = moves
                out[method+suffix+"_steps"] = steps
            require(out["prefix"+suffix+"_moves"] == adds-int(r[tag+"_flips"]), "wrong move count")
            require(out["short"+suffix+"_header"] <= int(r[tag+"_append"]), "long short encoding")
        yield out


def archive(write=False):
    refs = row_states.archive(write)
    extra = row_compact.read(ROOT/"profiles.csv")
    require(len(refs) == len(extra) == len({r["case"] for r in extra}), "lineage roster")
    for row in extra:
        ref = refs[row["case"]]
        require(ref["inputs"] == row["inputs"], "mismatched lineage pair")
        ref.update(row)
    return refs


def costs(r):
    base = row_states.costs(r)
    base["go3"] = base["sparse3"]
    base["fastfew"] = base["bytesfew"]
    for m in NAMES:
        if m not in base:
            tag = "few" if m.endswith("few") else "three"
            same = "bytes3" if m in ("bytesmall", "bytetight") else "sparse"+("3" if tag == "three" else "few")
            head = {"bytesmall": "small3", "bytetight": "tight3"}.get(m, m)
            old, work = base[same]
            base[m] = old-int(r[tag+"_append"])+int(r[head+"_header"]), work
    return {name: base[name] for name in NAMES}


def cap(method, r):
    return row_states.cap(method, r)


def check_plans(refs, actual, setup=False):
    require(refs.keys() == actual.keys() and len(actual) == 48, "lineage input set")
    for name, row in refs.items():
        wanted = costs(row)
        if setup:
            wanted = {"setup-"+m: cost for m, cost in wanted.items()}
        require(actual[name] == wanted, f"{name}: lineage plans {actual[name]} vs {wanted}")


class Pack:
    NAMES = tuple("setup-"+m for m in NAMES)
    PAIRS = [("setup-"+a, "setup-"+b) for a, b in PAIRS]

    @staticmethod
    def check_plans(refs, actual):
        check_plans(refs, actual, True)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--prepare", action="store_true")
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    if args.prepare:
        output(ROOT/"profiles.csv", profile(), args.check)
        print("verified", len(archive(True)), "lineage inputs")
    else:
        output(ROOT/"recovery.csv", row_recovery.recovery("row-lineage", "row-lineage-pack",
                                                         archive(), PAIRS), args.check)
