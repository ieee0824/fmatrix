"""One-time conversion and a sequence of right-hand sides. Point estimates only."""
from argparse import ArgumentParser
from decimal import Decimal

from armprobe.report import require
import row_compact
import row_holdout
from row_order import output
import row_triples
import scan_common


def times(root, prefix):
    data = {}
    for i, folder in enumerate((root, root/"repeat"), 1):
        for r in row_compact.read(folder/"timings.csv"):
            x = Decimal(r["time_ns"])*1000
            key = r["case"], r["method"].removeprefix(prefix), i
            require(key not in data and int(x) == x and x > 0, "invalid picosecond estimate")
            data[key] = int(x)
    return data


def decisions(root, prefix):
    return {(r["case"], r["method"].removeprefix(prefix), r["reference"].removeprefix(prefix)): r["decision"]
            for r in row_compact.read(root/"paired.csv")}


def first(extra, saving):
    # Strictly faster from this many products onwards, with no upper cutoff.
    if saving < 0 or (saving == 0 and extra >= 0):
        return ""
    if extra < 0:
        return 1
    count = extra//saving+1
    require((count-1)*saving <= extra < count*saving, "threshold")
    return count


def recovery(full_name, pack_name, refs, pairs, recipe=lambda m: m, *, repeat_setup=False):
    run, pack = (scan_common.folder(name, True) for name in (full_name, pack_name))
    if repeat_setup:
        pack = pack/"replication"
    require((run/"program.sha256").read_bytes() == (pack/"program.sha256").read_bytes(), "different binaries")
    use, prepare = times(run, ""), times(pack, "setup-")
    ud, pd = decisions(run, ""), decisions(pack, "setup-")
    for name, r in refs.items():
        for a, b in pairs:
            key = (name, a, b)
            aa, bb = recipe(a), recipe(b)
            conversion = "same" if aa == bb else pd.get((name, aa, bb))
            if conversion is None:
                conversion = {"faster": "slower", "slower": "faster", "unresolved": "unresolved",
                              "reversal": "reversal"}[pd[name, bb, aa]]
            result = dict(suite=r["suite"], case=name, m=r["m"], method=a, reference=b,
                          product=ud[key], conversion=conversion)
            for i in (1, 2):
                extra = prepare[name, aa, i]-prepare[name, bb, i]
                saving = use[name, b, i]-use[name, a, i]
                result[f"setup_extra_ns{i}"] = f"{Decimal(extra)/1000:.3f}"
                result[f"saved_ns{i}"] = f"{Decimal(saving)/1000:.3f}"
                result[f"strict_from{i}"] = first(extra, saving)
            yield result


def triples():
    pairs = [(a, b) for a, b in row_triples.PAIRS if b in ("circle2", "triple8")]
    return recovery("row-triples", "row-triple-pack", row_holdout.archive(), pairs)


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    output(row_triples.ROOT/"recovery.csv", triples(), args.check)
