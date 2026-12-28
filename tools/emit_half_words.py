"""Verify the A32 stage scanner for halfword offsets, without executing ARM."""
from argparse import ArgumentParser
from collections import Counter
from pathlib import Path
from struct import unpack_from


SOURCE_C = Path(__file__).resolve().parents[1]/"internal/indexpanel/emit_half_arm.s"


def scan_cost(hist):
    """A32 instructions for one nonempty C stage; excludes alignment and caller."""
    cost, groups = 11, 0
    for t, n in hist.items():
        if not 0 <= t <= 128 or n < 0:
            raise ValueError("invalid width or count")
        g = (n+255)//256
        groups += g
        cost += (12*g + 5*n) if t == 0 else (11*g + (10+4*t)*n)
    if not 1 <= groups <= 255:
        raise ValueError("a stage must have 1..255 groups")
    return cost


def require(condition, message):
    if not condition:
        raise ValueError(message)


def check(code):
    """Validate every word and the computed PC used at each possible width."""
    from four512_words import target

    code = tuple(code)
    load = 0xe0d150b2        # LDRH R5,[R1],#2
    get = 0xe18260d5         # LDRD R6,R7,[R2,R5]
    pos = 0xe17350b2         # LDRH R5,[R3,#-2]!
    add = (0xe6188f16, 0xe6199f17)
    promote = (0xe6bf6078, 0xe1a07848, 0xe6bf8079, 0xe1a09849)
    scatter = (0xe0805205, 0xe88503c0)
    read_next = (get, load, *add)
    read_last = (get, pos, *add)
    p = 0

    def take(*words):
        nonlocal p
        require(code[p:p+len(words)] == words, f"unexpected instruction at +{4*p:#x}")
        p += len(words)

    def branch(op):
        nonlocal p
        dest = target(code, p, op)
        require(0 <= dest < len(code), "branch target")
        p += 1
        return dest

    take(0xe28d5004, 0xe895001f, 0xe0833001)  # leaf ABI0, ADD R3,R3,R1
    group = p
    take(0xe5735001, 0xe573c001, 0xe8920300, 0xe3550000)
    empty = branch(0x0a)
    before_empty = p-group
    take(0xe2755081)  # RSB.S R5,R5,#129
    pc = p
    take(0xe08fb205, 0xc0d150b2, 0xc1a0f00b)  # ADD R11,PC,... / LDRHGT / MOVGT PC,R11
    invalid = p
    take(0xe3a01000, 0xe1a02001)
    bad_return = branch(0xea)
    base = p
    for _ in range(127):
        take(*read_next)
    take(*read_last)
    end = p
    take(*promote, *scatter, 0xe25cc001, 0xa8920300, 0xa0d150b2, 0xa1a0f00b)
    again = p
    take(0xe2544001)
    require(branch(0x1a) == group, "group countdown")
    done = p
    take(0xe59d0008, 0xe59d2010, 0xe0411000, 0xe0822000, 0xe0422003)
    require(p == bad_return, "invalid width result")
    take(0xe58d1018, 0xe58d201c, 0xe28ef000)
    require(p == empty, "zero-width jump")
    take(*promote)
    zero_row = p
    take(pos, *scatter, 0xe25cc001)
    require(branch(0xaa) == zero_row, "zero-row backedge")
    zero_end = p
    require(branch(0xea) == again and p == len(code), "zero exit or unexpected suffix")

    fixed = group + (empty-done)
    update = done-again
    targets = {empty}
    for t in range(256):
        if t == 0:
            row_cost = zero_end-zero_row
            header = before_empty + (zero_row-empty) + (p-zero_end) + update
            require((row_cost, header) == (5, 12), "zero price")
        elif 129-t <= 0:
            # With a byte width the subtraction cannot overflow. Both GT
            # instructions are skipped; no low or position load can occur.
            require(t >= 129 and invalid == pc+3, "bad-width guard")
            continue
        else:
            entry = pc+2+4*(129-t)
            targets.add(entry)
            require(entry == end-4*t and entry >= base, "computed PC")
            require(code[entry:end] == read_next*(t-1)+read_last, "pipeline tail")
            row_cost = again-entry
            header = invalid-group+update
            require((row_cost, header) == (10+4*t, 11), "nonzero price")
        for n in (1, 2, 127, 128, 255, 256, 257, 511, 512, 513, 16384):
            g = (n+255)//256
            require(scan_cost({t:n}) == fixed+header*g+row_cost*n, "histogram formula")
            if t:
                # First load by LDRHGT, intermediate loads in the slots and
                # one LDRHGE after each non-final row of every group.
                require(g+n*code[entry:end].count(load)+(n-g) == n*t, "offset overread")
                require(code[entry:end].count(pos) == 1, "position count")
    require(len(targets) == 129 and fixed == 11, "reachable width count or fixed charge")
    return len(targets)


def check_counts():
    for n in range(1, 257):
        count = n-1
        for row in range(n):
            count -= 1
            require((count >= 0) == (row+1 < n), "conditional prefetch")
    # One 16K-row stage can attain 192 groups, even though 255 still
    # fits in the byte field accepted by the internal scan.
    maximal = Counter({0: 16384-128, **{t: 1 for t in range(1, 129)}})
    require(scan_cost(maximal) == 11+64*12+128*11+5*maximal[0]+sum(10+4*t for t in range(1, 129)),
            "maximal canonical stage")
    for groups in range(1, 256):
        for left in range(groups, 0, -1):
            require((left-1 != 0) == (left > 1), "group countdown")
    for bad in ({}, {0:0}, {-1:1}, {129:1}, {7:-1}, {1:256*255+1}):
        try:
            scan_cost(bad)
        except ValueError:
            continue
        raise ValueError("bad histogram accepted")


def mutations(code):
    """A flipped low bit in each of the 557 instruction words must be caught."""
    for i in range(len(code)):
        bad = list(code)
        bad[i] ^= 1
        try:
            check(bad)
        except ValueError:
            continue
        raise ValueError(f"undetected change at +{4*i:#x}")
    print("mutations rejected", len(code))


def verify(elf, mutate=False):
    from four512_words import linked_words

    address, code = linked_words(elf, "emitHalfARM")
    print(elf, hex(address), 4*len(code), "bytes", check(code), "valid widths")
    if mutate:
        mutations(code)


def fixtures():
    """Check stage lengths, positions and every halfword against the fixed plan."""
    from emit_fixed import cases, solve
    from emit_four_words import scan_cost as four_cost
    from emit_scan import align, layout, wire
    from reclaim_table_words import table_cost

    totals = Counter()
    for case in cases():
        plan = solve(case)
        data = wire(case, plan, "C")
        lo, hi = align(18+2*case.d), len(data)-2
        require(unpack_from("<H", data, hi)[0] == len(plan.stages), "stage count")
        prev = scan = updates = four = 0
        written = set()
        for i, stage in enumerate(plan.stages):
            delta = stage.stop-prev
            prev = stage.stop
            hi -= 2
            g, n = data[hi:hi+2]
            require(n == delta and 1 <= g <= 255, "stage header")
            updates += table_cost(n)
            lo += align(3*n)
            low, high = lo, hi
            hist = Counter(len(ids) for _, ids in stage.rows)
            scan += scan_cost(hist)
            four += four_cost(hist)
            grouped = [(t, min(256, hist[t]-x)) for t in sorted(hist)
                       for x in range(0, hist[t], 256)]
            require(len(grouped) == g, "group count")
            expected = dict(stage.rows)
            for t, count in grouped:
                hi -= 2
                require(tuple(data[hi:hi+2]) == (count-1, t), "width, row count")
                for _ in range(count):
                    hi -= 2
                    row = unpack_from("<H", data, hi)[0]
                    require(row < case.m and row not in written, "invalid or repeated output")
                    written.add(row)
                    ids = expected.pop(row)
                    offsets = unpack_from(f"<{t}H", data, lo)
                    require(offsets == tuple(8*x for x in ids), "operand mismatch")
                    lo += 2*t
            require(not expected and lo <= hi and not (lo | hi) & 1, "stage boundary")
            require((lo-low, high-hi) == (2*sum(t*n for t,n in hist.items()),
                                         2*(g+len(stage.rows))), "consumption")
            totals.update(stages=1, groups=g, zero_groups=(hist[0]+255)//256, zero_delta=int(delta == 0),
                          rows=len(stage.rows), zeros=hist[0], lo=lo-low, hi=high-hi)
            if i+1 < len(plan.stages):
                totals["pad_B"] += align(lo)-lo
                lo = align(lo)
            else:
                totals["final_half"] += int(bool(lo & 2))
        require(lo == hi and len(written) == case.m, "final cursor or missed row")
        previous, size = layout(case, plan, "C")
        # The earlier model charged 13 per scanner and two instructions
        # between stages. Neither table updates nor alignment run in this leaf.
        require(previous == scan+updates+2*len(plan.stages)+2*(len(plan.stages)-1)
                and size == len(data), "old model difference")
        totals.update(cases=1, scan=scan, updates=updates, left_B=len(data),
                      four_scan=four, four_B=layout(case, plan, "A")[1])
    require(totals["cases"] == 42, "fixture roster")
    print("fixed", dict(totals))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--fixtures", action="store_true")
    cli.add_argument("--mutations", action="store_true")
    args = cli.parse_args()
    check_counts()
    if not args.elf:
        from four512_words import assemble
        code = assemble(SOURCE_C)
        print(SOURCE_C.name, 4*len(code), "bytes", check(code), "valid widths")
        if args.mutations:
            mutations(code)
    for path in args.elf:
        verify(path, args.mutations)
    if args.fixtures:
        fixtures()


if __name__ == "__main__":
    main()
