"""Hold one actual A on an ARM guest while changing the input B."""
import argparse
import csv
import json
import struct
import subprocess
import sys

import probe

SERIES = ["series-" + s for s in ("rect", "noise", "burst", "tall", "wide")]
METHODS = "stream,word-lift,scaled,position,overlap,dense,one-left,one-right"
HELD = {"stream", "position", "overlap", "one-left", "table"}
PANELS = {"panel24", "panel48", "panel96", "panel192", "visit48"}


def validate_and_select(buf, manifest, panels=False):
    names, cases = manifest["Names"], manifest["Cases"]
    methods = set(cases[0]["Methods"])
    at = 16
    first = None
    seen = set()
    for case in cases:
        size, m, k, n, za, zb, mask, dense = struct.unpack_from("<8I", buf, at)
        if dense not in (0, 1) or methods != set(case["Methods"]) or mask != sum(1 << i for i in methods):
            raise ValueError("incompatible series method masks")
        if [case[x] for x in ("M", "K", "N", "ZA", "ZB")] != [m, k, n, za, zb]:
            raise ValueError("packet dimensions")
        sa, sb = (4*m*k, 4*k*n) if dense else (16*za, 16*zb)
        if size != 32+sa+sb+8*m*n:
            raise ValueError("packet size")
        start = at + 32
        a = (m, k, dense, bytes(buf[start:start+sa]))
        if first is None:
            first = a
        if a != first:
            raise ValueError("left changed")
        b = (n, bytes(buf[start+sa:start+sa+sb]))
        if b in seen:
            raise ValueError("right reused")
        seen.add(b)
        extra = ({"table"} if dense else set()) | (PANELS if panels else set())
        mask |= sum(1 << names.index(x) for x in extra)
        struct.pack_into("<I", buf, at+24, mask)
        at += size
    if at != len(buf):
        raise ValueError("packet suffix")
    methods.update(names.index(label) for label in extra)
    return sorted(methods)


def measure(out, markers, suite, reverse, timeout, panels):
    subprocess.run([out / "input", "-suite", suite, "-out", out, "-methods", METHODS],
                   check=True, cwd=probe.ROOT)
    manifest = json.loads((out / f"{suite}.json").read_text())
    cases, names = manifest["Cases"], manifest["Names"]
    path = out / f"{suite}.bin"
    buf = bytearray(path.read_bytes())
    methods = validate_and_select(buf, manifest, panels)
    struct.pack_into("<I", buf, 12, 6+int(reverse))
    path.write_bytes(buf)
    rows = []

    def add(i, method, phase, retained, arena, work=0):
        c = cases[max(i, 0)]
        rows.append(dict(suite=suite, case=c["Name"] if i >= 0 else "shared",
                         m=c["M"], k=c["K"], n=c["N"] if i >= 0 else 0,
                         za=c["ZA"], zb=c["ZB"] if i >= 0 else 0,
                         source=c["Source"], method=method, phase=phase,
                         retained_B=retained, work_B=work, arena_B=arena))

    def receive(words):
        def expect(value):
            got, = words(1)
            if got != value:
                raise ValueError(f"{suite}: expected {value}, received {got}")

        expect(0xff01)
        add(-1, "left", "input", *words(2))
        for method in methods:
            if names[method] in HELD | PANELS:
                expect(method+1)
                add(-1, names[method], "prepare-left", *words(2))
        for i in sorted(range(len(cases)), reverse=reverse):
            expect(i+1)
            expect(0xff02)
            add(i, "right", "input", *words(2))
            for method in sorted(methods, reverse=reverse):
                expect(method+1)
                retained, work, arena = words(3)
                label = names[method]
                if label in {"stream"} | PANELS:
                    add(i, label, "prepare-right", *words(2))
                add(i, label, "prepare", retained, arena, work)
                add(i, label, "mul", retained, 0, work)

    stats = probe.boot(out, markers, f"{suite}-repeat-{int(reverse)}", path,
                       receive, timeout, shift=7 if reverse else 3)[3:]
    for row, counters in zip(rows, stats, strict=True):
        row.update(counters)
        if row["phase"] == "mul":
            if row["arena_B"] or row["dst_write_B"] < 8*row["m"]*row["n"]:
                raise ValueError(f"product storage {row}")
        elif row["dst_read_B"] or row["dst_write_B"]:
            raise ValueError(f"early access {row}")
    return sorted(rows, key=lambda r: (r["case"], r["method"], r["phase"]))


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("suites", nargs="*", default=SERIES)
    parser.add_argument("--timeout", type=float, default=600)
    parser.add_argument("--panels", action="store_true", help="add four panel sizes and a collecting callback")
    args = parser.parse_args()
    out, markers = probe.build()
    subprocess.run(["go", "build", "-buildvcs=false", "-o", out / "input",
                    "./tools/armprobe/input"], check=True, cwd=probe.ROOT)
    writer = None
    for suite in args.suites:
        a, b = (measure(out, markers, suite, reverse, args.timeout, args.panels) for reverse in (False, True))
        if a != b:
            for x, y in zip(a, b):
                if x != y:
                    raise ValueError(f"order dependence: {x} vs {y}")
            raise ValueError("count mismatch")
        if writer is None:
            writer = csv.DictWriter(sys.stdout, list(a[0]), lineterminator="\n")
            writer.writeheader()
        writer.writerows(a)
        sys.stdout.flush()
        products = [r for r in a if r["phase"] == "mul"]
        outputs = sum(r["m"]*r["n"] for r in products)
        print(f"{suite}: {len(products)} products, {outputs} outputs per boot, "
              f"opposite orders identical", file=sys.stderr)


if __name__ == "__main__":
    main()
