"""Generate and symbolically verify straight-line Arm64 programs for fixed triple lists."""
from argparse import ArgumentParser
from collections import defaultdict
from itertools import combinations
from pathlib import Path
import re
import sys

ROOT = Path(__file__).resolve().parents[1]
INDEX = ROOT/"internal/indexpanel"
sys.path.insert(0, str(ROOT/"tools/exploration/rivals/tenth/joint"))
import check18
sys.path.insert(0, str(ROOT/"tools/exploration/rivals/twelfth/modes"))
import center
import pairs
import star


def fixed():
    # The Go builder enumerates triples by increasing highest bit.
    runs = [[], [], []]
    for z, y, x in combinations(range(21, -1, -1), 3):
        label = "".join(check18.COLOR[i] for i in (x, y, z))
        left, right = label in check18.LEFT, label in check18.RIGHT
        if left or right:
            runs[1 if left and right else int(right)*2].append((x, y, z))
    assert list(map(len, runs)) == [339, 173, 335]
    return [t for run in runs for t in reversed(run)]+[None]


def recipes(source, name):
    # Read only the fixed, independently generated and tested recipes.
    raw = (INDEX/source).read_text().split("var "+name+" = [...]uint16{")[1].split("}")[0]
    return [None if k == 32767 else (k >> 10, (k >> 5) & 31, k & 31)
            for k in map(int, re.findall(r"\d+", raw))]


def greedy(triples):
    # Cover remaining triples by a most frequent pair. Deterministic tie
    # break. This handles any family and makes no optimality claim.
    remaining = defaultdict(list)
    for i, t in enumerate(triples):
        if t is not None:
            remaining[t].append(i)
    groups = {}
    while remaining:
        choices = defaultdict(list)
        for t in remaining:
            for pair in combinations(t, 2):
                choices[pair].append(t)
        p = min(choices, key=lambda e: (-len(choices[e]), e))
        groups[p] = [(next(x for x in t if x not in p), remaining.pop(t)) for t in choices[p]]
    return sorted(groups.items())


class Code:
    def __init__(self, name, table):
        self.reg = {}
        self.pending = {i: tuple(1-2*int(j in t) for j in range(22))
                        for i, t in enumerate(table) if t}
        self.count = len(self.pending)
        self.name = name
        self.lines = [f"TEXT ·{name}(SB),NOSPLIT,$0-24"]
        self.emit("MOVD dst+0(FP),R0")
        self.emit("MOVD b+8(FP),R1")
        self.emit("MOVD live+16(FP),R2")
        for i in range(22):
            self.emit(f"MOVBU {i}(R2),R3")
            self.emit(f"FMOVS (R1)(R3<<2),F{i}")
            self.emit(f"VSXTL V{i}.B8,V{i}.H8")
            self.reg[i] = tuple(int(j == i) for j in range(22))

    def emit(self, inst):
        self.lines.append("\t"+inst)

    def binary(self, dst, x, y, neg=False):
        assert 0 <= dst < 32
        value = tuple(a-b if neg else a+b for a, b in zip(self.reg[x], self.reg[y]))
        assert sum(map(abs, value))*128 < 32768
        self.reg[dst] = value
        self.emit(f"{'VSUB' if neg else 'VADD'} V{y}.H4,V{x}.H4,V{dst}.H4")

    def twice(self, i):
        self.reg[i] = tuple(2*a for a in self.reg[i])
        self.emit(f"VSHL $1,V{i}.H4,V{i}.H4")

    def store(self, src, addresses):
        for i in addresses:
            assert 0 <= i < 4096 and self.pending.pop(i) == self.reg[src]
            self.emit(f"FMOVD F{src},{8*i}(R0)")

    def start(self, positive, negative=()):
        # Four short chains into V22. Preserve V0..V21 for subsequent differences.
        assert len(positive) >= 8
        for i in range(4):
            self.binary(22+i, positive[i], positive[4+i])
        for i, x in enumerate(positive[8:]):
            self.binary(22+i%4, 22+i%4, x)
        for i, x in enumerate(negative):
            self.binary(22+i%4, 22+i%4, x, True)
        self.binary(22, 22, 23)
        self.binary(24, 24, 25)
        self.binary(22, 22, 24)

    def grouped(self, groups):
        self.start(range(22))
        for i in range(22):
            self.twice(i)
        previous = None
        for (i, j), uses in groups:
            if previous != i:
                self.binary(23, 22, i, True)
                previous = i
            self.binary(24, 23, j, True)
            for k, addresses in uses:
                self.binary(25, 24, k, True)
                self.store(25, addresses)

    def tree(self, use_star):
        if use_star:
            self.start([k for k in range(2, 22) if k not in (3, 8)], (3, 8))
            seed = (1,)
            seq, depth = star.plan()
            assert depth == 5
        else:
            seed = (7, 11, 16)
            self.start([k for k in range(22) if k not in seed and k+1 not in seed])
            seq, depth = center.plan()
            assert depth == 29
        for i in range(1, 22):
            reg = i if use_star else i-1
            self.binary(reg, i, 0 if use_star else i-1, True)
            if i in seed:
                self.binary(22, 22, reg)
            self.twice(reg)
        for dst, src, edge, _, addresses in seq:
            if src is None:
                assert not edge and not dst
            else:
                self.binary(22+dst, 22+src, abs(edge)-int(not use_star), edge < 0)
            self.store(22+dst, addresses)

    def complete(self):
        assert not self.pending
        self.emit("RET")
        print(self.name, "stores", self.count, "instructions", len(self.lines)-1,
              "add/sub", sum(line.startswith(("\tVSUB", "\tVADD")) for line in self.lines))
        return "\n".join(self.lines)+"\n\n"


def generate():
    header = """// Code generated by tools/row_emit_code.py. DO NOT EDIT.
//go:build !armprobe && !purego

#include "textflag.h"

"""
    routines = [("emitFixed", fixed()), ("emitLookup", recipes("holes_lookup_layout.go", "lookupRecipes")),
                ("emitSmall", recipes("holes_join_layout.go", "joined18"))]
    shared = recipes("holes_join_layout.go", "joinedShared")
    for name, table in routines:
        program = Code(name, table)
        program.grouped(greedy(table))
        header += program.complete()
    for name in ("emitPairs", "emitChain", "emitStar"):
        program = Code(name, shared)
        if name == "emitPairs":
            program.grouped(pairs.plan())
        else:
            program.tree(name == "emitStar")
        header += program.complete()
    return header.rstrip()+"\n"


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    path = INDEX/"holes_emit_arm64.s"
    text = generate()
    if args.check:
        if path.read_text() != text:
            raise ValueError("generated triple schedules differ")
    else:
        path.write_text(text)
