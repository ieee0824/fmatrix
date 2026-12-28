"""Four plain ternary dictionaries. The host transmits no row hints."""
from argparse import ArgumentParser
from collections import Counter
from hashlib import sha256
from struct import iter_unpack, pack

import trit_joint_basis as basis
from trit_pilot import cases, require


OPTIONS = (("plain2", False, 256), ("plain4", False, 512),
           ("pdual2", True, 128), ("pdual4", True, 256))


def plans(c):
    """Return dual, logical peak, physical program, empty hints, and reference body."""
    require(c.k == 128 and 1 <= c.m <= 4096, "plain shape")
    raw = basis.residual(c, tuple(((i,), 0) for i in range(c.m)))
    learned = basis.discover(raw, compact=False)
    result = {}
    for key, dual, limit in OPTIONS:
        trace = basis.prefix(learned, limit, dual)
        rows, slots = basis.materialize(raw, trace, compact=False)
        data, _ = basis.wire(raw, trace, rows, route=False, dual=dual)
        split = 4*len(trace)
        require(128 <= slots <= limit, "slot count")
        result[key] = dual, slots, data[:split], b"", data[split:]
    return result


def fixtures():
    totals = {key: Counter() for key, _, _ in OPTIONS}
    digest = sha256()
    for c in cases():
        target = basis.prepare(c)
        digest.update(c.name.encode()+b"\0")
        for key, (dual, slots, program, hints, body) in plans(c).items():
            require(not hints and len(program) % 4 == 0, "plain packet")
            num = len(program)//4
            peak = 128
            for word, in iter_unpack("<I", program):
                x, y, z = word & 511, (word >> 9) & 511, word >> 23
                if dual:
                    require((x | z) & 1 == 0 and not word & (1 << 19), "dual alignment")
                    x, y, z = x >> 1, y >> 1, z >> 1
                require(x != y and max(x, y) < peak and z <= peak, "initialized")
                peak = max(peak, z+1)
            require(peak == slots, "unclipped peak")
            data = program + body
            basis.verify(c, target, data, num, slots, False, dual)
            terms, remainder = divmod(len(body)-(2-dual)*c.m, 2)
            require(not remainder and 0 <= terms <= 128*c.m, "body")
            totals[key].update(cases=1, rows=c.m, commands=num, terms=terms,
                               program=len(program), body=len(body), left=len(data))
            digest.update(pack("<II", num, len(data)))
            digest.update(data)
    # Static development totals of the four plain streams in TRIT_JOINT_BASIS.
    for key, terms, commands, left in (
            ("plain2", 905090, 3116, 1892120), ("plain4", 634688, 7432, 1368580),
            ("pdual2", 2040720, 560, 4118418), ("pdual4", 905090, 3116, 1857382)):
        s = totals[key]
        require((s["cases"], s["rows"], s["terms"], s["commands"], s["left"]) ==
                (26, 34738, terms, commands, left), key+" reference")
        print(key, dict(s))
    require(digest.hexdigest() == "03ed9f16c7d1a6051534adb2fcc8c5a33acff7d2ebd9c8d42a0cd1470f57e48f",
            "plain stream digest")
    print("wire SHA256", digest.hexdigest())


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures", action="store_true", help="check the 26 development cases")
    opts = cli.parse_args()
    if opts.fixtures:
        fixtures()
    else:
        cli.print_help()
