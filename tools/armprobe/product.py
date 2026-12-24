"""Measure one preparation and a complete row-major product per format."""
import argparse
import csv
from pathlib import Path
import struct
import sys

if __package__:
    from . import probe, product_cases as pc
    from .report import counts, require
else:
    import probe
    import product_cases as pc
    from report import counts, require


HORIZONS = (1, 2, 10, 100, 1000, 0)


def run(out, markers, name, payload, tests, reverse, timeout, formats=pc.NAMES, choose=False, two=False,
        chain=False, cover=False):
    path = out/f"{name}-{int(reverse)}.bin"
    extended = formats != pc.NAMES
    struct.pack_into("<I", payload, 12, int(reverse)+2*extended+4*choose+8*two+16*chain+32*cover)
    path.write_bytes(payload)
    rows = []

    def receive(read):
        for i, (info, tables) in enumerate(tests, 1):
            require(read(1) == (i,), f"case {i} not reached")
            if choose:
                for uses in (reversed(HORIZONS) if reverse else HORIZONS):
                    actual, method = read(2)
                    require(actual == uses and method < len(formats), "invalid selection")
                    rows.append(dict(info, method=formats[method], phase="select", uses=uses))
            modes = range(len(formats))
            for j in (reversed(modes) if reverse else modes):
                method = formats[j]
                tag = info["case"]+" "+method
                require(read(1) == (j,), f"not reached {tag}")
                size, records, dense, pieces, right, table, temp, arena = read(8)
                got = (size, records, dense, pieces, right, 4*table, 4*temp)
                expected = tuple(tables[method][k] for k in (
                    "retained_B", "records", "dense_pairs", "dense_segments", "right_B", "table_B", "temp_B"))
                require(got == expected, f"wrong geometry {tag}: {got} vs {expected}")
                if extended:
                    mixed, = read(1)
                    require(mixed == tables[method]["mixed"], f"wrong split count {tag}")
                if two:
                    second, = read(1)
                    require(second == tables[method]["second"], f"wrong second range count {tag}")
                if chain:
                    extra, = read(1)
                    require(extra == tables[method]["extra"], f"wrong continuation count {tag}")
                error, = read(1)
                if error:
                    x, y = read(2)
                    raise ValueError(f"wrong {tag} at {error-1}: {x} vs {y}")
                for phase in ("left", "fresh"):
                    rows.append(dict(info, method=method, phase=phase, **tables[method],
                                     arena_B=arena if phase == "left" else 0))
    traces = probe.boot(out, markers, f"{name}-{int(reverse)}", path, receive, timeout,
                        shift=7 if reverse else 3, detail=True)
    probe.validate_branches(traces[3])
    for r, t in zip(rows, traces[4:], strict=True):
        counts(t)
        want = 4*r["m"]*r["n"] if r["phase"] == "fresh" else 0
        if r["phase"] == "select":
            require(not t["work_read_B"] and not t["arena_read_B"], "selection read prepared buffers")
        require(not t["dst_read_B"] and t["dst_write_B"] == want,
                f"wrong output traffic {r} {t}")
        r.update(t)
    return sorted(rows, key=lambda r: (r["case"], r["method"], r["phase"], r.get("uses", 0)))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("suites", nargs="*")
    p.add_argument("--timeout", type=float, default=1800)
    kind = p.add_mutually_exclusive_group()
    kind.add_argument("--patch", action="store_true")
    kind.add_argument("--two", action="store_true")
    kind.add_argument("--chain", action="store_true")
    kind.add_argument("--cover", action="store_true")
    kind.add_argument("--align", action="store_true")
    kind.add_argument("--select", type=Path, metavar="PICKS_CSV")
    p.add_argument("--holdout", action="store_true")
    family = p.add_mutually_exclusive_group()
    family.add_argument("--development", action="store_true", help="use the original 107 inputs for --two")
    family.add_argument("--addresses", action="store_true", help="repeat --two with four left offsets")
    family.add_argument("--prior", action="store_true", help="repeat --chain on the earlier 56 inputs")
    args = p.parse_args()
    cases = pc
    if args.align:
        if __package__:
            from . import align_cases as cases
        else:
            import align_cases as cases
    if args.patch or args.select:
        if __package__:
            from . import patch_cases as cases
        else:
            import patch_cases as cases
    if args.holdout:
        if not args.select:
            p.error("--holdout requires --select")
        if __package__:
            from . import holdout_cases as cases
        else:
            import holdout_cases as cases
    if args.two:
        if __package__:
            from . import two_cases as cases
        else:
            import two_cases as cases
    if args.chain:
        if __package__:
            from . import chain_cases as cases
        else:
            import chain_cases as cases
    if args.cover:
        if __package__:
            from . import cover_cases as cases
        else:
            import cover_cases as cases
    if args.development and not (args.two or args.chain or args.cover):
        p.error("--development requires --two, --chain or --cover")
    if args.addresses and not args.two:
        p.error("--addresses requires --two")
    if args.prior and not (args.chain or args.cover):
        p.error("--prior requires --chain or --cover")
    out, markers = probe.build()
    writer = None
    picks = []
    suites = cases.DEVELOPMENT if args.development else cases.ADDRESSES if args.addresses else cases.TOTALS
    if args.prior:
        suites = cases.PRIOR
    for suite in args.suites or suites:
        data, tests = cases.series(suite)
        a, b = (run(out, markers, suite, data, tests, rev, args.timeout, cases.NAMES, bool(args.select),
                    args.two or args.chain or args.cover, args.chain or args.cover, args.cover)
                for rev in (False, True))
        if a != b:
            x, y = next((x, y) for x, y in zip(a, b, strict=True) if x != y)
            raise ValueError(f"order-dependent results {x} vs {y}")
        if args.select:
            picks.extend(r for r in a if r["phase"] == "select")
            a = [r for r in a if r["phase"] != "select"]
        if not writer:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        answers = sum(r["m"]*r["n"] for r in a if r["phase"] == "fresh")
        print(f"{suite}: {len(tests)} inputs, {len(a)//2} products, {answers} elements, "
              "identical traces", file=sys.stderr, flush=True)
    if picks:
        with args.select.open("w", newline="") as stream:
            output = csv.DictWriter(stream, list(picks[0]), lineterminator="\n")
            output.writeheader()
            output.writerows(picks)


if __name__ == "__main__":
    main()
