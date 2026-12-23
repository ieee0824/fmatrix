"""Compare deterministic bounds and stratified estimates in one raspi0 guest."""
import argparse
import csv
import json
import struct
import subprocess
import sys

if __package__:
    from . import probe, window_cases
else:
    import probe
    import window_cases


METHODS = ("incidence", "optional", "window0", "window1", "window2", "window3",
           "balanced256", "balanced4096")
LIMIT = (0, 1, 0, 1, 2, 3, 0, 0)
SCORES = "p h1 h2 lower upper t1l t1r t2l t2r t3l t3r draws optional odd".split()


def check_method(case, index, values):
    p, h1, h2, lo, hi, *rest = values
    draws, optional, odd = rest[-3:]
    limit = LIMIT[index]
    windows = case["Windows"]
    expected = [v for pair in windows[1:1+limit] for v in pair]+[0]*(6-2*limit)
    rank = case["Rank"]
    if (p != case["P"] or [h1, h2] != windows[0] or rest[:6] != expected
            or not max(h1, h2) <= rank <= h1+h2 <= p):
        raise ValueError(f"wrong incidence or windows in {case['Name']}: {values} vs {windows}")
    if index < 6:
        if (not max(h1, h2) <= lo <= rank <= hi <= h1+h2
                or (hi-lo)*(2*limit+3) > hi+lo or draws or optional or odd):
            raise ValueError(f"invalid bound for {case['Name']}: {values}")
    else:
        if (lo or hi or draws != min((256, 4096)[index-6], h1+h2) or optional+odd > draws
                or draws == h1+h2 and optional+odd != 2*(draws-rank)):
            raise ValueError(f"incorrect sample for {case['Name']}: {values}")


def once(root, markers, suite, cases, reverse, timeout):
    path = root / f"{suite}.bin"
    with path.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", 12 | reverse))
    records = []

    def receive(words):
        for i, case in enumerate(cases, 1):
            if words(1) != (i,):
                raise ValueError(f"missing case {i}")
            base = dict(suite=suite, case=case["Name"],
                        **{k.lower(): case[k] for k in ("M", "K", "N", "ZA", "ZB", "Rank")})
            for side in range(2):
                tag, _, allocated = words(3)
                if tag != 0xff01+side:
                    raise ValueError("input failed")
                records.append(dict(base, phase=["left", "right"][side],
                                    arena_B=allocated, **dict.fromkeys(SCORES, 0)))
            methods = {}
            for index in sorted(range(len(METHODS)), reverse=reverse):
                tag, allocated = words(2)
                if tag != index+1:
                    raise ValueError(f"method {index} failed in {case['Name']}")
                values = [lo+(hi << 32) for lo, hi in (words(2) for _ in range(11))]
                values.extend(words(3))
                check_method(case, index, values)
                methods[index] = values
                records.append(dict(base, phase=METHODS[index], arena_B=allocated,
                                    **dict(zip(SCORES, values, strict=True))))
            if methods[0] != methods[2] or methods[1] != methods[3]:
                raise ValueError("specialized and generalized counters disagree")

    name = f"{suite}-windows-{int(reverse)}"
    trace = probe.boot(root, markers, name, path, receive, timeout, shift=7 if reverse else 3)[3:]
    for row, stats in zip(records, trace, strict=True):
        if stats["dst_read_B"] or stats["dst_write_B"]:
            raise ValueError("counter accessed output")
        row.update(stats)
    return sorted(records, key=lambda r: (r["case"], r["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=["pilot", "adversarial", "implicit"])
    parser.add_argument("--timeout", type=float, default=1200)
    args = parser.parse_args()
    directory, markers = probe.build()
    subprocess.run(["go", "build", "-buildvcs=false", "-o", directory / "input",
                    "./tools/armprobe/input"], check=True, cwd=probe.ROOT)
    writer = None
    for suite in args.suites:
        if suite in {"implicit", "adversarial"}:
            cases = window_cases.build(directory / f"{suite}.bin", suite)
        else:
            subprocess.run([directory / "input", "-windows", "-out", directory, "-suite", suite],
                           check=True, cwd=probe.ROOT)
            cases = json.loads((directory / f"{suite}.json").read_text())["Cases"]
        a, b = [once(directory, markers, suite, cases, reverse, args.timeout)
                for reverse in (False, True)]
        if a != b:
            raise ValueError(f"order dependence in {suite}")
        print(f"{suite}: {len(cases)} cases, {len(a)} regions per boot, both orders identical",
              file=sys.stderr)
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()


if __name__ == "__main__":
    main()
