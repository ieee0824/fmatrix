"""Run paired single-CPU ARM measurements of cyclic and two-level products."""
import argparse
import csv
import struct
import sys

if __package__:
    from . import cycle_cases as inputs
    from . import probe
else:
    import cycle_cases as inputs
    import probe

METHODS = ("dense", "bits", "runs", "auto", "pulse", "floors", "bitmap", "words", "csa", "fast")


def methods(flags, detectors=False, shared=False):
    if shared:
        return [1, 7, 8, 9] if flags & inputs.DENSE else []
    if detectors:
        return [1, 3, 6] if flags & inputs.DENSE else []
    return [i for i in range(6) if flags & (inputs.DENSE if i < 4 else inputs.DESCRIPTORS)]


def once(root, markers, suite, cases, reverse, timeout, detectors=False, shared=False):
    path = root / f"{suite}.bin"
    with path.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", int(reverse)+2*detectors+4*shared))
    records = []

    def receive(words):
        for i, (case, oracle) in enumerate(cases, 1):
            if words(1) != (i,):
                raise ValueError(f"case {i} missing in {suite}")
            for index in sorted(methods(case.flags, detectors, shared), reverse=reverse):
                method = METHODS[index]
                if words(1) != (index+1,):
                    raise ValueError(f"expected {method} of {case.name}")
                size, arena, fallback = words(3)
                if fallback != int(index in (3, 6, 9) and case.flags == inputs.DENSE):
                    raise ValueError(f"unexpected fallback for {method} of {case.name}")
                for phase in ("prepare", "mul") if index else ("mul",):
                    records.append(dict(suite=suite, case=case.name, m=case.m, k=case.k, n=case.n,
                                        flags=case.flags, oracle=oracle, method=method, phase=phase,
                                        fallback=fallback, retained_B=size, arena_B=arena if
                                        phase == "prepare" else 0))
                print(f"{suite}-{int(reverse)} {case.name} {method}", file=sys.stderr, flush=True)

    trace = probe.boot(root, markers, f"{suite}-{int(reverse)}", path, receive,
                       timeout, shift=7 if reverse else 3)[3:]
    for row, stats in zip(records, trace, strict=True):
        if row["phase"] == "prepare" and (stats["dst_read_B"] or stats["dst_write_B"]):
            raise ValueError("preparation touched the output")
        if row["phase"] == "mul" and stats["dst_write_B"] < 8*row["m"]*row["n"]:
            raise ValueError("incomplete output writes")
        row.update(stats)
    return sorted(records, key=lambda row: (row["case"], row["method"], row["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--timeout", type=float, default=1800)
    parser.add_argument("suites", nargs="*", default=["cycle-edge", "cycle-public"])
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--shared", action="store_true", help="match packing loops and use carry-save counts")
    mode.add_argument("--detectors", action="store_true", help="compare both dense packing strategies and bits")
    args = parser.parse_args()
    if (args.detectors or args.shared) and "cycle-virtual" in args.suites:
        parser.error("virtual inputs have no dense values to detect")
    root, markers = probe.build()
    writer = None
    for suite in args.suites:
        cases = inputs.build(root / f"{suite}.bin", suite)
        first, second = (once(root, markers, suite, cases, reverse, args.timeout, args.detectors, args.shared)
                         for reverse in (False, True))
        if first != second:
            raise ValueError(f"inconsistent ARM counters in {suite}")
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(first[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(first)
        sys.stdout.flush()
        print(f"{suite}: {len(cases)} inputs, {len(first)} regions per boot, both orders identical",
              file=sys.stderr)


if __name__ == "__main__":
    main()
