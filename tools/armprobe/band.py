"""Pair fixed and planned row bands with matched masked byte controls."""
import argparse
import csv
import sys

if __package__:
    from . import band_cases as inputs, layout, probe, shared_cases, fork_cases
else:
    import band_cases as inputs
    import layout
    import probe
    import shared_cases
    import fork_cases


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*")
    parser.add_argument("--timeout", type=float, default=1800)
    methods = parser.add_mutually_exclusive_group()
    methods.add_argument("--csr", action="store_true")
    methods.add_argument("--near", action="store_true")
    methods.add_argument("--shared", action="store_true")
    methods.add_argument("--fork", action="store_true")
    args = parser.parse_args()
    directory, markers = probe.build()
    writer = None
    variant = fork_cases if args.fork else shared_cases if args.shared else None
    for suite in args.suites or (variant.SUITES if variant else
                                inputs.NEAR_SUITES if args.near else
                                inputs.CSR_SUITES if args.csr else inputs.SUITES):
        if variant:
            packet, tests, shapes = variant.series(suite)
        else:
            packet, tests, shapes = inputs.series(suite, args.csr, args.near)

        def describe(code, meta, size):
            if variant:
                return variant.configuration(code, meta, shapes, size[5])
            return inputs.configuration(code, meta, shapes, size[5], args.near)

        a, b = (layout.run(directory, markers, f"{suite}-{int(rev)}", packet, tests,
                          rev, args.timeout, describe) for rev in (False, True))
        if a != b:
            x, y = next((x, y) for x, y in zip(a, b, strict=True) if x != y)
            raise ValueError(f"order-dependent counts at {x} vs {y}")
        if not writer:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        print(f"{suite}: {len(tests)} cases, {len(a)//3} products, "
              f"{sum(r['m'] for r in a if r['phase']=='mul')} outputs per order, identical traces",
              file=sys.stderr, flush=True)


if __name__ == "__main__":
    main()
