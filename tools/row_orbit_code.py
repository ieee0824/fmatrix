"""Emit paired subset updates from an involution preserving the legal masks."""
from argparse import ArgumentParser
from collections import defaultdict
from pathlib import Path
import subprocess
import sys

ROOT = Path(__file__).resolve().parents[1]
INDEX = ROOT/"internal/indexpanel"
sys.path.insert(0, str(ROOT/"tools/exploration/rivals/sixteenth/table"))
# compare.py also accepts an explicit path to its partner via argv.
argv = sys.argv
sys.argv = argv[:1]
import orbits
sys.argv = argv
TYPES = [(32, 0), (32, 1), (36, 0), (36, 1), (40, 0), (40, 2)]


class Code:
    """One template. A signed 16-bit lane carries a result modulo 65536."""
    def __init__(self, n, part):
        w, self.pi, z = orbits.parameters(n, part, True)
        self.n, self.part, self.w, self.anchor = n, part, w, z
        self.oracle = orbits.rect.table_masks(n, part)
        self.cols = max(self.oracle).bit_length()
        self.masks = defaultdict(set)
        for m in self.oracle:
            self.masks[m % (1 << w)].add(m >> w)
        for x, zs in self.masks.items():
            assert z in zs and zs == self.masks[self.partner(x)]
        self.root, self.children, self.orbits = orbits.root_tree(self.masks, self.pi)
        self.groups, self.offset, self.xy, self.all = [], {}, [], []
        self.lines, self.regs = [], {}
        self.schedule()
        self.emit_header()
        self.emit_base()
        self.emit_tails()
        self.emit("RET")

    def partner(self, m):
        return orbits.permute(m, self.pi)

    def schedule(self):
        groups = defaultdict(list)

        def walk(m):
            groups[tuple(sorted(self.masks[m]))].append(m)
            for u, _ in self.children[m]:
                walk(u)
        walk(self.root)
        for zs, rows in sorted(groups.items()):
            start = len(self.xy)
            for m in sorted(rows, key=lambda m: self.partner(m) == m):
                assert m not in self.offset
                self.offset[m] = len(self.xy)
                self.xy.append(m)
                if m != self.partner(m):
                    self.xy.append(self.partner(m))
                    assert self.offset[m] % 2 == 0
            count = len(self.xy)-start
            assert count % 2 == 0
            self.groups.append((start, count, orbits.tail_tree(set(zs), self.anchor)))
        self.all = [m | self.anchor << self.w for m in self.xy]
        for first, count, arcs in self.groups:
            for _, z in arcs:
                self.all.extend(m | z << self.w for m in self.xy[first:first+count])
        assert set(self.all) == self.oracle and len(self.all) == len(self.oracle)
        if (self.n, self.part) in ((32, 1), (36, 1), (40, 0)):
            assert self.oracle == orbits.rect.table_masks(self.n, self.part+1)

    def emit(self, inst):
        self.lines.append(("" if inst.endswith(":") or inst.startswith("TEXT ") else "\t")+inst)

    def emit_header(self):
        self.emit(f"TEXT ·orbit{self.n}_{self.part}(SB),NOSPLIT,$0-40")
        self.emit("MOVD out+0(FP),R0")
        self.emit("MOVD b+8(FP),R1")
        self.emit("MOVD cols+16(FP),R2")
        self.emit("MOVD pivot+24(FP),R3")
        self.emit("VLD1R (R3),[V31.S4]")
        self.emit("VSXTL V31.B8,V31.H8")
        # Pair the deltas for j and pi(j) in the two 64-bit halves.
        # The suffix fields do not move and remain broadcast.
        assert self.cols <= 13
        for j in range(self.cols):
            self.emit(f"MOVBU {j}(R2),R4")
            self.emit("ADD R4<<2,R1,R4")
            self.emit(f"VLD1R (R4),[V{j}.S4]")
            self.emit(f"VSXTL V{j}.B8,V{j}.H8")
            self.emit(f"VSUB V31.H8,V{j}.H8,V{j}.H8")
        for j, k in enumerate(self.pi):
            if k > j:
                self.emit(f"VZIP1 V{k}.D2,V{j}.D2,V{j}.D2")
                self.emit(f"VEXT $8,V{j}.B16,V{j}.B16,V{k}.B16")

    def emit_base(self):
        terms = [j for j in range(self.cols) if (self.root | self.anchor << self.w) >> j & 1]
        assert len(terms) >= 2
        self.emit(f"VADD V{terms[0]}.H8,V{terms[1]}.H8,V16.H8")
        for j in terms[2:]:
            self.emit(f"VADD V{j}.H8,V16.H8,V16.H8")
        if self.part == 0:
            if self.n == 40:
                self.emit("MOVD bias+32(FP),R4")
                self.emit("CBZ R4,base")
            self.emit("VSHL $4,V31.H8,V31.H8")
            self.emit("VADD V31.H8,V16.H8,V16.H8")
            if self.n == 40:
                self.emit("base:")
        self.regs[16] = (self.root, self.partner(self.root))

        def walk(m, r):
            assert self.regs[r] == (m, self.partner(m)) and r <= 22
            off = 8*self.offset[m]
            single = m == self.partner(m)
            assert self.xy[off//8] == m
            if not single:
                assert not off % 16 and self.xy[off//8+1] == self.partner(m)
            self.emit(f"FMOV{'D' if single else 'Q'} F{r},{off}(R0)")
            for i, (t, bit) in enumerate(self.children[m]):
                nxt = r+int(i+1 < len(self.children[m]))
                assert self.regs[r][0] == m
                self.regs[nxt] = tuple(v ^ (1 << j) for v, j in zip(self.regs[r], (bit, self.pi[bit])))
                inst = "VSUB" if m >> bit & 1 else "VADD"
                self.emit(f"{inst} V{bit}.H8,V{r}.H8,V{nxt}.H8")
                walk(t, nxt)
        walk(self.root, 16)

    def emit_tails(self):
        out = len(self.xy)
        if any((2, 1) in arcs for _, _, arcs in self.groups):
            self.emit(f"VSUB V{self.w+1}.H8,V{self.w}.H8,V13.H8")
        for i, (start, count, arcs) in enumerate(self.groups):
            if not arcs:
                continue
            # Read each base vector once, then update it along the
            # suffix tree. Each arc writes an entire contiguous stripe.
            self.emit(f"ADD ${8*start},R0,R4")
            for j, (_, z) in enumerate(arcs):
                self.emit(f"ADD ${8*out},R0,R{5+j}")
                assert self.all[out:out+count] == [m | z << self.w for m in self.xy[start:start+count]]
                out += count

            def batch(width):
                assert width in (1, 2)
                regs = {self.anchor: 16}
                self.emit("VLD1.P 32(R4),[V16.H8,V17.H8]" if width == 2 else "VLD1.P 16(R4),[V16.H8]")
                for j, (a, b) in enumerate(arcs):
                    t = regs[b] = 16+(j+1)*width
                    source = regs[a]
                    assert t+width <= 32
                    v = a ^ b
                    reg = self.w+v.bit_length()-1
                    inst = "VADD" if b & v else "VSUB"
                    if v.bit_count() != 1:
                        assert (a, b) == (2, 1)
                        reg, inst = 13, "VADD"
                    for k in range(width):
                        self.emit(f"{inst} V{reg}.H8,V{source+k}.H8,V{t+k}.H8")
                    vs = ",".join(f"V{t+k}.H8" for k in range(width))
                    self.emit(f"VST1.P [{vs}],{16*width}(R{5+j})")

            if count >= 4:
                self.emit(f"MOVD ${count//4},R12")
                self.emit(f"tail{i}:")
                batch(2)
                self.emit("SUBS $1,R12")
                self.emit(f"BNE tail{i}")
            if count % 4:
                batch(1)
        assert out == len(self.all)

    def metadata(self):
        rows = []
        for i in range(0, len(self.xy), 16):
            rows.append(",".join(str(x) for x in self.xy[i:i+16])+",")
        bands = [f"{{{first},{count},{z}}}," for first, count, arcs in self.groups for _, z in arcs]
        return (f"{{width:{self.w},cols:{self.cols},anchor:{self.anchor},entries:{len(self.all)},"
                "xy: []uint16{\n"+"\n".join(rows)+"\n}, spans: []orbitSpan{"+''.join(bands)+"}},")


def generated():
    codes = [Code(*key) for key in TYPES]
    head = "// Code generated by tools/row_orbit_code.py. DO NOT EDIT.\n"
    arm = head+"//go:build !armprobe && !purego\n\n#include \"textflag.h\"\n\n"
    arm += "\n\n".join("\n".join(code.lines) for code in codes)+"\n"
    go = head+"//go:build !armprobe\n\npackage indexpanel\n\nvar orbitPrograms = [...]orbitProgram{\n"
    go += "\n".join(code.metadata() for code in codes)+"\n}\n"
    return {"subsets_orbit_arm64.s": arm, "subsets_orbit_programs.go":
            subprocess.run(["gofmt"], input=go, capture_output=True, text=True, check=True).stdout}


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    for filename, text in generated().items():
        path = INDEX/filename
        if args.check:
            assert path.read_text() == text, filename
        else:
            path.write_text(text)
        print(filename, len(text), "source bytes")
