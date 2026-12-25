"""Audit the actual ARM64 guest-independent register scheduling experiment."""
import argparse
from collections import Counter
import hashlib
import subprocess


def audit(program, extended=False):
    runs = {}
    symbols = subprocess.check_output(["go","tool","nm",str(program)],text=True)
    promoted = "blockdot.dotSerial4.abi0" in symbols
    names = ("Serial" if promoted else "Stream", "Renamed", "Staged", "Paired", "Ahead")
    if extended:
        names += ("Stride", "Scaled", "Split", "Extract")
    for name in names+(("Stream",) if promoted and extended else ()):
        output = subprocess.check_output(
            ["go", "tool", "objdump", "-s", "blockdot.dot"+name+"4.abi0", str(program)], text=True)
        body = [line.split() for line in output.splitlines()[1:] if line.strip()]
        if not body or int(body[0][1], 16) % 64:
            raise ValueError("missing or unaligned function "+name)
        start = next(i+1 for i, ins in enumerate(body) if ins[3] == "BLT")
        end = next(i for i, ins in enumerate(body) if ins[3] == "ADDS")
        if int(body[start][1], 16) % 64 != 36:
            raise ValueError("loop alignment "+name)
        runs[name] = [x[2] for x in body[start:end]]
    if promoted and extended and runs.pop("Stream") != runs["Extract"]:
        raise ValueError("production inner loop differs from the tested extract variant")
    _, renamed, staged, paired, ahead = list(runs.values())[:5]
    sizes = [len(x) for x in runs.values()]
    if sizes != [38, 38, 38, 36, 72]+([38, 32, 21, 23] if extended else []):
        raise ValueError(f"unexpected group sizes {sizes}")
    if extended and runs["Stride"][4:] != staged[4:]:
        raise ValueError("the stride variant changed more than the four loads")
    if Counter(renamed) != Counter(staged) or renamed == staged:
        raise ValueError("schedule is not a pure permutation")
    if paired[2:-1] != staged[4:-1]:
        raise ValueError("the paired variant changed more than the loads and branch distance")
    # In Ahead the first four instructions load/check the first group,
    # the final 32 drain it. Together they replace one ordinary iteration.
    # The prologue exits on LT and the inner loop repeats on GE.
    if (ahead[:3] != paired[:2]+paired[34:35] or ahead[40:] != paired[2:34]
            or Counter(ahead[4:40]) != Counter(paired)):
        raise ValueError("lookahead changed the payload")
    for name, ops in runs.items():
        digest = hashlib.sha256(bytes.fromhex("".join(sorted(ops)))).hexdigest()
        print(f"{name:8}  {len(ops):2} words  sorted_opcodes_sha256={digest}")


def branch_target(row):
    op = int(row[2],16)
    if op&0xff000010 != 0x54000000:
        raise ValueError("expected an AArch64 conditional branch")
    offset = ((op>>5)&0x7ffff)
    if offset & 0x40000:
        offset -= 0x80000
    return int(row[1],16)+4*offset


def row_loops(body):
    """Find full groups, the scalar tail and the dense loop by their back edges."""
    pc = {int(r[1],16):i for i,r in enumerate(body)}
    groups = next(i for i,r in enumerate(body) if r[3]=="BGE")
    tail = next(i for i,r in enumerate(body) if i>groups and r[3]=="BNE")
    dense = next(i for i,r in enumerate(body) if i>tail and r[3]=="BGT")
    return tuple(i+1-pc[branch_target(body[i])] for i in (groups,tail,dense))


def audit_zip(program,long_words=False):
    """Count full iterations, the scalar tail and dense blocks independently."""
    original = subprocess.check_output(
        ["go","tool","objdump","-s","blockdot.dotStream4.abi0",str(program)],text=True)
    before = row_loops([s.split() for s in original.splitlines()[1:] if s.strip()])
    alignment = {4:set(),8:set()}
    methods = [("Words",4,18),("Four",4,15),("Eight",8,28)]
    if long_words:
        methods.append(("Long",8,32))
    for name, n, expected in methods:
        output = subprocess.check_output(
            ["go","tool","objdump","-s","blockdot.dotZip"+name+"4.abi0",str(program)],text=True)
        body = [line.split() for line in output.splitlines()[1:] if line.strip()]
        if not body or int(body[0][1],16)%64:
            raise ValueError("missing or unaligned zip function")
        end = next(i for i,r in enumerate(body) if r[3]=="BGE")
        start = max(i for i,r in enumerate(body[:end]) if r[3]=="BLT")+1
        main = body[start:end+1]
        if int(main[0][1],16) != branch_target(main[-1]):
            raise ValueError("wrong zip loop target")
        ops = [r[2] for r in main]
        dot = ["4f90e300","4fb0e321","4f91e342","4fb1e363"][:n//2]
        if name=="Long":
            dot[2:] = ["4f90eb42","4fb0eb63"]
        # FMOVD (X8)(Xm<<3), Dd  ==  LDR Dd, [X8, Xm, LSL #3].
        loads = sum((int(op,16)&0xffe0ffe0)==0xfc607900 for op in ops)
        if len(ops)!=expected or ops[-2-len(dot):-2]!=dot or loads!=n:
            raise ValueError(f"wrong zip loop {name} {len(ops)} ops, {loads} indexed reads")
        alignment[n].add(int(main[0][1],16)%64)
        if name=="Four":
            after = row_loops(body)
            if tuple(y-x for x,y in zip(before,after))!=(-8,-2,4):
                raise ValueError(f"unexpected changes: {before} -> {after}")
            print(f"Group, tail, dense block: {before} -> {after}")
        print(f"Zip{name} {len(ops)} words, {loads} 8-byte table reads, {len(dot)} SDOT")
    if any(len(offsets)!=1 for offsets in alignment.values()):
        raise ValueError("misaligned loops with the same group width")


def audit_octets(program):
    """Check the access widths and all bit positions in both layouts."""
    suffixes = set()
    alignment = set()
    for bits in (16,12):
        output = subprocess.check_output(
            ["go","tool","objdump","-s",f"blockdot.dotZipIndex{bits}x4.abi0",str(program)],text=True)
        body = [line.split() for line in output.splitlines()[1:] if line.strip()]
        if not body or int(body[0][1],16)%64:
            raise ValueError("missing octet kernel")
        end = next(i for i,r in enumerate(body) if r[3]=="BGE")
        address = branch_target(body[end])
        start = next(i for i,r in enumerate(body) if int(r[1],16)==address)
        alignment.add(address%64)
        words = [int(r[2],16) for r in body[start:end+1]]
        # LDR X21 at +16, LDUR X22 at +20 or LDR X22 at +24,
        # followed by LDR Q16 with 28- or 32-byte post-increment.
        prefix = [0xf9400875,0xf8414076 if bits==12 else 0xf9400c76,
                  0x3cc00470+((16+bits)<<12)]
        for i,dst in enumerate((12,13,14,15,16,17,19,20)):
            shift = bits*i-(8*bits-64) if i>=4 else bits*i
            src = 21+int(i>=4)
            prefix.append(0xd3400000+(shift<<16)+((shift+bits-1)<<10)+(src<<5)+dst)
        if len(words)!=29 or words[:11]!=prefix:
            raise ValueError(f"wrong {bits}-bit loads or fields: {[hex(w) for w in words[:11]]}")
        if sum((op&0xffe0ffe0)==0xfc607900 for op in words)!=8 or words[-6:-2]!=[
                0x4f90e300,0x4fb0e321,0x4f90eb42,0x4fb0eb63]:
            raise ValueError("right lookup or arithmetic")
        suffixes.add(tuple(words[11:]))
        print(f"Index{bits}: 29 instructions, 8 indexed reads, 4 SDOT")
    if len(alignment)!=1 or len(suffixes)!=1:
        raise ValueError("unmatched octet inner loops")


def audit_frames(program):
    """The 12-byte group must stop on its last weight and read four table rows."""
    for suffix in ("Four","Eight"):
        output = subprocess.check_output(
            ["go","tool","objdump","-s",f"blockdot.dotZipFrame{suffix}.abi0",str(program)],text=True)
        body = [s.split() for s in output.splitlines()[1:] if s.strip()]
        if not body or int(body[0][1],16)%64:
            raise ValueError("missing or misaligned frame kernel")
        ops = [int(r[2],16) for r in body]
        for width in ((4,8) if suffix=="Eight" else (4,)):
            # A byte index load at 1(R3), two more, then LDUR D16 at +4.
            expected = [0x3940046d,0x3940086e,0x39400c6f,0xfc404070]
            if width==8:
                expected += [0x39403070,0x39403471,0x39403873,0x39403c74,0xfd400871]
            expected.append(0x3840046c+((3*width)<<12))
            offsets = (12,13,14,15,16,17,19,20)[:width]
            regs = (24,25,26,27,4,5,6,7)[:width]
            expected += [0xfc607800+(ix<<16)+(21<<5)+reg for ix,reg in zip(offsets,regs)]
            # ZIP1.16B, not the halfword interleave of the original order.
            expected += [0x4e003800+((reg+1)<<16)+(reg<<5)+24+i for i,reg in enumerate(regs[::2])]
            expected += [0x4f90e300,0x4fb0e321,0x4f91e342,0x4fb1e363][:width//2]
            start = [i for i,v in enumerate(ops) if v==expected[0] and
                     ops[i:i+len(expected)]==expected]
            if len(start)!=1:
                observed = [list(map(hex,ops[i:i+len(expected)])) for i,v in enumerate(ops) if v==expected[0]]
                raise ValueError(f"incorrect {suffix} frame {width}: {observed}")
            print(f"Frame{suffix}: {3*width} bytes, {len(expected)} instructions before loop control, "
                  f"{width} table rows, {width//2} SDOT")


def audit_base8(program):
    """Require the same aligned 29 instructions, including 4 matching dots."""
    def field(dst,src,lo,width):
        return 0xd3400000+(lo<<16)+((lo+width-1)<<10)+(src<<5)+dst
    destinations = (12,13,14,15,16,17,19,20)
    lanes = (24,25,26,27,4,5,6,7)
    indices = [0xf9400875,0xf8414076,0x3cc1c470]
    indices += [field(d,21+(i>=4),12*i-32*(i>=4),12) for i,d in enumerate(destinations)]
    compact = [0xf9400875,0x3cc18470,field(12,21,0,12),0x8b0c0d16]
    compact += [field(d,21,s,w) for d,s,w in
                zip(destinations[1:],(26,19,12,32,40,48,56),(6,7,7,8,8,8,8),strict=True)]
    def loads(reg):
        return [0xfc607800+(ix<<16)+(reg<<5)+lane for ix,lane in zip(destinations,lanes)]
    indices += loads(8)
    compact += [0xfd4002d8]+loads(22)[1:]
    common = [0x4e593b18,0x4e5b3b59,0x4e45389a,0x4e4738db,
              0x4f90e300,0x4fb0e321,0x4f90eb42,0x4fb0eb63,0xf10006f7,0x54fffc81]
    offsets,rest = set(),set()
    for name,expected in (("Split12",indices),("Base8",compact)):
        output = subprocess.check_output(
            ["go","tool","objdump","-s",f"blockdot.dotZip{name}.abi0",str(program)],text=True)
        body = [r.split() for r in output.splitlines()[1:] if r.strip()]
        ops = [int(r[2],16) for r in body]
        if not ops or int(body[0][1],16)%64:
            raise ValueError("missing or misaligned "+name)
        i = ops.index(0xf9400875)
        if ops[i-3:i]!=[0xd350fd77,0x92403d6b,0xb40003d7] or ops[i:i+29]!=expected+common:
            raise ValueError(f"wrong {name} prefix: {list(map(hex,ops[i:i+29]))}")
        offsets.add(int(body[i][1],16)%64)
        # No changes to the descriptor loop or the absolute suffix.
        rest.add(tuple(ops[:i]+ops[i+29:]))
        print(f"{name}: {24 if name=='Base8' else 28} bytes, 29 instructions, 8 table rows, 4 SDOT")
    if len(offsets)!=1 or len(rest)!=1:
        raise ValueError("changed control, residual loop or alignment")


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("program")
    p.add_argument("--extended",action="store_true")
    p.add_argument("--zip",action="store_true")
    p.add_argument("--cells",action="store_true")
    p.add_argument("--octets",action="store_true")
    p.add_argument("--base8",action="store_true")
    p.add_argument("--frames",action="store_true")
    args = p.parse_args()
    audit(args.program,args.extended)
    if args.base8:
        audit_base8(args.program)
    if args.frames:
        audit_frames(args.program)
    if args.octets:
        audit_octets(args.program)
    if args.zip or args.cells:
        audit_zip(args.program,args.cells)
