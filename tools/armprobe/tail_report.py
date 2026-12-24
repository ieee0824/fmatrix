"""Check exact traffic and ARM instruction changes for computed tail jumps."""
import argparse
import collections
import csv
import io
from pathlib import Path

if __package__:
    from . import band_report as br, fork_report as fr, shared_delta as delta, tail_lengths as tl
    from .report import require
else:
    import band_report as br
    import fork_report as fr
    import shared_delta as delta
    import tail_lengths as tl
    from report import require


DEFAULT = fr.DEFAULT.parent/"tail"
DYNAMIC = {"insns", "bcc", "taken", "flips", "model_mispredict"}


def raw(directory, short=False, verify_inputs=False):
    fork = directory/"fork-short.csv" if short else directory.parent/"fork"/"unified.csv"
    with fork.open() as stream:
        if not short:
            fr.render(stream, True, verify_inputs)
            stream.seek(0)
        rows = br.read(stream, shared=True, extension=(fr.fc.TOTALS, fr.fc.FIELDS))
    with (directory/("edges-short.csv" if short else "edges-loop.csv")).open() as stream:
        extra = br.read(stream, shared=True)
        require(len(extra) == 15 and all(s == "edges" for s, _ in extra), "wrong boundary suite")
    if not short:
        for group in extra.values():
            list(br.price(group))
    return {**rows, **extra}


def geometry(x, bins):
    if x["layout"] == "armcsr":
        pieces, live, batches, tails = (x[k] for k in br.bc.CSR_META)
    else:
        pieces, live, batches, tails = (x[k] for k in br.PAIR[2:])
    require(sum(bins) == pieces and pieces-bins[0] == live and
            sum(bins[8:]) <= batches and bool(sum(bins[8:])) == bool(batches) and
            sum(n*(r % 8) for r, n in enumerate(bins)) == tails, "tail distribution")
    jumps = pieces-bins[0]-bins[8]
    return tails, jumps


def compare(a, b, hist):
    require(set(a) == set(b), "case set changed")
    out = io.StringIO()
    writer, seen = None, set()
    for case, methods in sorted(a.items()):
        require(methods.keys() == b[case].keys(), "method set changed")
        for name, phases in sorted(methods.items()):
            new = b[case][name]
            require(new.keys() == phases.keys(), "phase set changed")
            for phase, x in phases.items():
                affected = phase == "mul" and tl.target(name)
                y = new[phase]
                changed = {k for k in x if x[k] != y[k]} - delta.CACHE
                require(changed <= (DYNAMIC if affected else set()),
                        f"unrelated change at {case} {name} {phase}: {changed}")
            if not tl.target(name):
                continue
            ident = (*case, name)
            require(ident in hist, "missing tail histogram")
            seen.add(ident)
            x, y = phases["mul"], new["mul"]
            t, jumps = geometry(x, hist[ident])
            saved = 3*(t-jumps)
            require(x["insns"]-y["insns"] == saved and x["bcc"]-y["bcc"] == t,
                    f"unexpected exact-width jump cost at {ident}")
            require(x["taken"]-y["taken"] == t-jumps,
                    f"unexpected taken branches at {ident}")
            right = phases["right"]["insns"]
            row = dict(suite=case[0], case=case[1], layout=name, m=x["m"], k=x["k"],
                       inputs=x["inputs"], answer=x["answer"], tails=t, indirect=jumps,
                       loop_mul=x["insns"], short_mul=y["insns"], saved=saved,
                       loop_fresh=right+x["insns"], short_fresh=right+y["insns"],
                       read_B=x["read_B"], write_B=x["write_B"], loop_bcc=x["bcc"],
                       short_bcc=y["bcc"], loop_model=x["model_mispredict"],
                       short_model=y["model_mispredict"])
            if not writer:
                writer = csv.DictWriter(out, list(row), lineterminator="\n")
                writer.writeheader()
            writer.writerow(row)
    require(seen and seen == set(hist), "unexpected histogram")
    return out.getvalue()


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=DEFAULT)
    p.add_argument("--check", action="store_true")
    p.add_argument("--verify-inputs", action="store_true")
    args = p.parse_args()
    baseline = raw(args.dir, verify_inputs=args.verify_inputs)
    short = raw(args.dir, True)
    path = args.dir/"lengths.csv"
    if args.verify_inputs:
        data = tl.generate(baseline)
        if args.check:
            require(path.read_text() == data, "tail bins changed")
        else:
            path.write_text(data)
    with path.open() as stream:
        hist = tl.load(stream)
    result = compare(baseline, short, hist)
    dest = args.dir/"summary.csv"
    if args.check:
        require(dest.read_text() == result, "stale tail summary")
    else:
        dest.write_text(result)


if __name__ == "__main__":
    main()
