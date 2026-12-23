"""Sample interval ranks with two reproducible ARM boots per input suite."""
import argparse
import csv
import json
import struct
import subprocess
import sys

import implicit
import probe

DRAWS = (0, 256, 4096, 256, 4096, 256, 4096)
LABELS = ("incidence", "sample256", "sample4096", "strat256", "strat4096",
          "balanced256", "balanced4096")


def once(root, markers, suite, cases, reverse, timeout):
    path = root / f"{suite}.bin"
    with path.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", 4 | reverse))
    records = []

    def receive(words):
        for i, case in enumerate(cases, 1):
            if words(1) != (i,):
                raise ValueError(f"case {i} missing")
            base = dict(suite=suite, case=case["Name"],
                        **{k.lower(): case[k] for k in ("M", "K", "N", "ZA", "ZB", "P", "Rank")})
            for side in range(2):
                tag, _, allocated = words(3)
                if tag != 0xff01+side:
                    raise ValueError("load failed")
                records.append(dict(base, phase=["left", "right"][side], arena_B=allocated,
                                    h1=0, h2=0, draws=0, optional=0, odd=0, steps=0))
            centers = None
            totals = {}
            for index in sorted(range(len(DRAWS)), reverse=reverse):
                tag, allocated, draws, optional, odd = words(5)
                if tag != index+1:
                    raise ValueError(f"rank method {index} failed")
                p, h1, h2, steps = (lo + (hi << 32) for lo, hi in (words(2) for _ in range(4)))
                if p != case["P"] or not max(h1, h2) <= case["Rank"] <= h1+h2 <= p:
                    raise ValueError(f"incidence mismatch {case}")
                if centers is not None and centers != (h1, h2):
                    raise ValueError(f"incidence changed {case}")
                centers = h1, h2
                expected = min(DRAWS[index], h1+h2) if index >= 3 else DRAWS[index] if p else 0
                if index >= 3 and h1+h2 <= DRAWS[index] and 2*(h1+h2-case["Rank"]) != optional+odd:
                    raise ValueError(f"inexact census {case}")
                valid = odd + optional <= draws if index >= 5 else odd <= optional <= draws
                if draws != expected or not valid or steps < odd:
                    raise ValueError(f"bad score {case}")
                totals[index] = optional, odd, steps
                label = LABELS[index]
                records.append(dict(base, phase=label, arena_B=allocated, h1=h1, h2=h2,
                                    draws=draws, optional=optional, odd=odd, steps=steps))
            if any(a > b for a, b in zip(totals[1], totals[2])):
                raise ValueError(f"inconsistent sample prefixes {case}")
            for index in (5, 6):
                if h1+h2 <= DRAWS[index] and totals[index] != totals[index-2]:
                    raise ValueError(f"census disagreement {case}")

    name = f"{suite}-rank-{int(reverse)}"
    trace = probe.boot(root, markers, name, path, receive, timeout, shift=7 if reverse else 3)[3:]
    for row, stats in zip(records, trace, strict=True):
        if stats["dst_read_B"] or stats["dst_write_B"]:
            raise ValueError("access to result region")
        row.update(stats)
    return sorted(records, key=lambda r: (r["case"], r["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=["pilot", "implicit"])
    parser.add_argument("--timeout", type=float, default=1200)
    args = parser.parse_args()
    directory, markers = probe.build()
    subprocess.run(["go", "build", "-buildvcs=false", "-o", directory / "input",
                    "./tools/armprobe/input"], check=True, cwd=probe.ROOT)
    writer = None
    for suite in args.suites:
        if suite == "implicit":
            cases = implicit.build(directory / f"{suite}.bin")
        else:
            subprocess.run([directory / "input", "-out", directory, "-suite", suite],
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
