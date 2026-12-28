"""Audit the row-order halfword pipeline without running a guest."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from csv import DictReader
from hashlib import sha256
from pathlib import Path
from struct import unpack_from

from armprobe.report import require
from four512_words import ROOT, SOURCE, assemble, linked_words
from half512_words import BIAS, GET, LEAF_RET, LOAD, PIPE, POS, PROMOTE, SUM, branch


AHEAD = SOURCE.with_name("ahead512_arm.s")
LAST = (GET, 0xe15b0001, *SUM)  # Compare low against high. Preserve carry.


def check(w):
    require(len(w) == 533, "ahead size")
    require(w[:12] == (0xe59d0004, 0xe59db008, 0xe59d200c, 0xe59d1010,
                       0xe081100b, 0xe3a03102, POS, BIAS, 0xe0534c04,
                       0x50db50b2, 0x208ffa24, LEAF_RET), "setup or dispatch")
    end = 12+128*4
    require(w[12:end] == PIPE*127+LAST, "pipeline or last comparison")
    require(w[end:end+5] == (*PROMOTE, 0xe8a003c0) and w[end+6] == 0xe151000b and
            w[-1] == LEAF_RET, "signed expansion, write or tail")
    branch(w, end+5, 0x3a, 6)
    branch(w, end+7, 0x1a, 6)
    entries = set()
    for t in range(256):
        raw = 0x80000000-(t << 24)
        reg = raw & 0xffffffff
        pl, cs = reg < 0x80000000, raw >= 0
        require(pl == (1 <= t <= 128) and cs == (t <= 128), "load or jump guard")
        if not cs:
            continue
        entry = 10+2+((reg >> 20)//4)
        require(entry == end-4*t and not (reg >> 20) % 4, "entry alignment")
        entries.add(entry)
        body = w[entry:end]
        require(body == (PIPE*(t-1)+LAST if t else ()), "entry suffix")
        require(int(pl)+body.count(LOAD) == body.count(GET) == t, "reads per row")
        for last in (False, True):
            # At t=0 the carry from SUBS is still set. Otherwise the
            # final CMP has C=1 exactly when both cursors coincide.
            carry = cs if t == 0 else last
            again = not carry or not last
            require(again != last, "continuation")
            n = 5+len(body)+6+2*carry
            require(n == 11+4*t+2*(t == 0)+2*(last and t > 0), "cost")
    require(len(entries) == 129, "distinct valid entries")
    return len(entries)


def scan_cost(lengths):
    return 7+11*len(lengths)+4*sum(lengths)+2*lengths.count(0)+2*(lengths[-1] != 0)


def fixtures():
    totals = defaultdict(Counter)
    with (ROOT/"results/row-order/pairs512/cases.csv").open() as f:
        cases = list(DictReader(f))
    require(len(cases) == 42, "fixture roster")
    for c in cases:
        m = int(c["m"])
        data = (ROOT/"build/row-groups-inputs"/(c["case"]+".pmm1")).read_bytes()
        end = 64 + m*128
        at = end+512+((16*m+31) & ~31)
        recipe = data[at:at+1088]
        require(sha256(data[64:end+512]).hexdigest() == c["inputs"] and
                sha256(recipe).hexdigest() == c["recipe_sha"], "fixture identity")
        terms = unpack_from("<I", recipe, 4)[0]
        require(terms == int(c["after"]), "term total")
        # A positive merger replaces two live terms by one. The row
        # can only be empty if it already matched the shared origin.
        flip = int.from_bytes(recipe[546:562], "little")
        origin = bytes((flip >> i) & 1 for i in range(128))
        z = sum(data[p:p+128] == origin for p in range(64, end, 128))
        final = int(data[end-128:end] != origin)
        serial = 6+11*m+4*terms
        ahead = serial+1+2*z+2*final
        group = c["band"]
        if group.startswith("piece"):
            group = "piece"
        elif group not in ("public", "columns"):
            group = "held"
        for name in (group, "all"):
            totals[name].update(cases=1, m=m, T=terms, Z=z, last_positive=final,
                                serial=serial, ahead=ahead, gross_B=2*terms+m)
    require(totals["all"]["serial"] == 9676664 and totals["all"]["Z"] == 49005 and
            totals["public"]["serial"] == 2500253 and totals["public"]["Z"] == 18769,
            "serial control drift")
    for name in ("public", "columns", "piece", "held", "all"):
        print(name, dict(totals[name]))


def verify(elf):
    address, words = linked_words(elf, "pairsAhead512ARM")
    print(elf, hex(address), 4*len(words), "bytes", check(words), "valid widths")


if __name__ == "__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("elf", type=Path, nargs="*")
    cli.add_argument("--fixtures", action="store_true")
    args = cli.parse_args()
    if not args.elf:
        code = assemble(AHEAD)
        print(AHEAD.name, len(code)*4, "bytes", check(code), "valid widths")
    for path in args.elf:
        verify(path)
    if args.fixtures:
        fixtures()
