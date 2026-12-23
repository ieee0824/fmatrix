"""Compare interval and recency counts under ARM, with zero product writes."""
import argparse
import csv
import json
import struct
import subprocess
import sys

import probe

NAMES = ("incidence", "walk", "tree", "word-tree")


def run_once(directory, markers, suite, manifest, reverse, timeout):
    name = f"{suite}-inspect-{int(reverse)}"
    payload = directory / f"{suite}.bin"
    with payload.open("r+b") as f:
        f.seek(12)
        f.write(struct.pack("<I", 2 | reverse))
    rows = []

    def receive(words):
        for i, case in enumerate(manifest["Cases"], 1):
            if words(1) != (i,):
                raise ValueError(f"wrong case in {name}")
            start = len(rows)
            values = {}
            for side, method in enumerate(("left", "right")):
                tag, _, arena = words(3)
                if tag != 0xff01 + side:
                    raise ValueError("bad input")
                rows.append(dict(method=method, phase="input", arena_B=arena))
            selected = [0, 1, 2]
            if manifest["Names"].index("word") in case["Methods"]:
                selected.append(3)
            for index in sorted(selected, reverse=reverse):
                tag, prep, arena = words(3)
                if tag != index + 1:
                    raise ValueError(f"unexpected inspector {tag}")
                values[index] = [lo + (hi << 32) for lo, hi in (words(2) for _ in range(3))]
                if index:
                    rows.append(dict(method=NAMES[index], phase="prepare", arena_B=prep))
                rows.append(dict(method=NAMES[index], phase="count", arena_B=arena))
            p, h1, h2 = values[0]
            v, u, _ = values[2]
            if p != case["P"] or not max(h1, h2) <= case["Rank"] <= h1+h2 <= p:
                raise ValueError(f"interval oracle mismatch {case}")
            if v != values[1][0] or v != case["V"] or not max(v, case["Rank"]) <= u <= min(4*case["Rank"], 3*p):
                raise ValueError(f"switch oracle mismatch {case}")
            if 3 in values and values[3][0] > v:
                raise ValueError(f"narrow visit count grew {case}")
            data = dict(suite=suite, case=case["Name"],
                        **{k.lower(): case[k] for k in ("M", "K", "N", "ZA", "ZB", "P", "Rank")},
                        h1=h1, h2=h2, u=u, v=v, vw=values[3][0] if 3 in values else -1)
            for row in rows[start:]:
                row.update(data)

    trace = probe.boot(directory, markers, name, payload, receive, timeout,
                       shift=7 if reverse else 3)[3:]
    for row, stats in zip(rows, trace, strict=True):
        if stats["dst_write_B"] or stats["dst_read_B"]:
            raise ValueError(f"touched destination {row}")
        row.update(stats)
    return sorted(rows, key=lambda r: (r["case"], r["method"], r["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=["pilot"])
    parser.add_argument("--timeout", type=float, default=600)
    args = parser.parse_args()
    directory, markers = probe.build()
    subprocess.run(["go", "build", "-buildvcs=false", "-o", directory / "input",
                    "./tools/armprobe/input"], check=True, cwd=probe.ROOT)
    writer = None
    for suite in args.suites:
        subprocess.run([directory / "input", "-out", directory, "-suite", suite],
                       check=True, cwd=probe.ROOT)
        manifest = json.loads((directory / f"{suite}.json").read_text())
        a, b = [run_once(directory, markers, suite, manifest, order, args.timeout)
                for order in (False, True)]
        if a != b:
            raise ValueError(f"order dependence in {suite}")
        print(f"{suite}: {len(manifest['Cases'])} cases, {len(a)} regions per boot, "
              "both orders identical", file=sys.stderr)
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()


if __name__ == "__main__":
    main()
