"""Verify compiled loop permutations, their dataflow, and modeled idle slots."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from math import gcd
from pathlib import Path
import re
from subprocess import check_output

from armprobe.report import require
from row_duo_loops import memory, digest
from row_order import output
from row_regscan_asm import ORDINARY
from row_slots_asm import MODES, WORDS, TURNS, sources, schedules

ROOT = Path(__file__).resolve().parents[1]/"results/row-order/slots/arm"


def decode(elf):
    text = check_output(["go","tool","objdump","-s",
                         "indexpanel[.](reg|slot)(Word|Turn|Wide)ARM$",elf],text=True)
    loops = defaultdict(list)
    label = None
    for line in text.splitlines():
        if line.startswith("TEXT "):
            label = re.search(r"[.](reg|slot)(Word|Turn|Wide)ARM\(",line).groups()
            words = {}
            continue
        fields = line.split()
        if not fields:
            continue
        require(label is not None and len(fields)>=3 and re.fullmatch("[0-9a-f]{8}",fields[2]),
                "unknown objdump output")
        pc,v = (int(x,16) for x in fields[1:3])
        words[pc] = v
        if v>>24 not in (0x1a,0x5a) or not v&0x800000:
            continue  # only a backward BNE or BPL
        start = pc+8+4*((v&0xffffff)-(1<<24))
        codes = [words[j] for j in range(start,pc+4,4)]
        require(all((x>>25)&7!=5 for x in codes[:-1]),"branch inside the loop")
        loops[label].append((start,codes))
    widths = {"Word":WORDS,"Turn":TURNS,"Wide":(10,)}
    result = {}
    for kind,groups in widths.items():
        old = ORDINARY if kind=="Word" else groups
        ref = dict(zip(old,loops["reg",kind],strict=True))
        new = loops["slot",kind]
        require(len(new)==3*len(groups),"compiled loop count")
        for i,g in enumerate(groups):
            result[kind,g] = ref[g][1],new[3*i:3*i+3]
    return result


def trace(ops,order,whole):
    # Simulate producer availability in forward order without the search
    # graph or pending masks. Keep original node IDs to check provenance.
    last,ready = {},{}
    uses = {}
    pos = wait = 0
    require(sorted(order)==list(range(len(ops))),"not a permutation")
    for i in order:
        op = ops[i]
        issue = pos
        for r in op.reads:
            uses[i,r] = last.get(r)
            if r in ready:
                issue = max(issue,ready[r]+int(whole and r in op.early))
        wait += issue-pos
        pos = issue+op.length
        for r in op.writes:
            last[r] = i
            ready[r] = pos+2*int(r in op.loaded and (whole or op.pair))
    return (uses,last),wait


def audit(elf):
    loops = decode(elf)
    for kind,g,ops in sources():
        original,ordered = loops[kind,g]
        require(len({start%32 for start,_ in ordered})==1,"different alignment")
        require(original==ordered[0][1],"source differs from the previous register loop")
        fixed = list(memory(original))
        rows = (4//gcd(4,g) if kind=="Word" else (4 if g%2 else 2))
        require(sum(v&0xfff00ff0==0xe18000d0 for v in fixed)==g*rows,"wrong lookup count")
        require(original.count(0xe6188f16)==original.count(0xe6199f17)==(g-1)*rows,"wrong sum count")
        require(original.count(0xe8a003c0)==rows,"wrong store count")
        blocks,pc = [],0
        for op in ops:
            blocks.append(original[pc:pc+op.length])
            pc += op.length
        require(pc==len(original)-1,"instruction span")
        reference = trace(ops,range(len(ops)),True)[0]
        for (name,order,cost,states),(start,words) in zip(schedules(ops),ordered,strict=True):
            require(Counter(words)==Counter(original),"changed instruction multiset")
            require(list(memory(words))==fixed,"changed memory order")
            require([w for i in order for w in blocks[i]]==words[:-1],"linked schedule changed")
            semantics,full = trace(ops,order,True)
            narrow = trace(ops,order,False)[1]
            require(semantics==reference,"address, data or final register changed")
            if name!=MODES[0]:
                require(cost==(full if name=="chain" else narrow),"score mismatch")
            yield dict(kernel=kind.lower(),groups=g,order=name,rows=rows,insns=len(words),
                       memory_ops=len(fixed),load_wait=narrow,chain_wait=full,states=states,
                       ordered=digest(words),multiset=digest(sorted(words)),memory=digest(fixed))


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("guest",type=Path)
    cli.add_argument("--check",action="store_true")
    args = cli.parse_args()
    report = list(audit(args.guest))
    require(len(report)==42,"loop roster")
    output(ROOT/"loops.csv",report,args.check)
    print("verified 14 sets of three schedules, their register dependencies and memory order")
