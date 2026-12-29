"""Order independent ARMv6 operations without changing the memory order.

This is a small compile-time search, not a simulator. It knows two
latencies, early loads of shifted/address operands and a few fixed macros.
No rule depends on a measured time, matrix contents or row count.
"""
from dataclasses import dataclass
from functools import cache
import re

# Slot numbers reserved for dependencies outside R0..R15.
MEM, FLAGS = 16,17


@dataclass(frozen=True)
class Op:
    code: str
    reads: tuple
    writes: tuple
    length: int = 1
    loaded: tuple = ()
    early: tuple = ()
    pair: bool = False


def parse(code):
    """Only accept the exact loop vocabulary emitted by row_regscan_asm."""
    if code=="SUM":
        return Op(code,(6,7,8,9),(8,9),2)
    if code=="STORE":
        # Keep both sign extensions, both shifts and STMIA together.
        return Op(code,(0,8,9,MEM),(0,6,7,8,9,MEM),5)
    if code.startswith("WORD "):
        v = int(code.split("$")[1],16)
        assert v&0xfff00ff0==0xe18000d0
        base,offset,dst = v>>16&15,v&15,v>>12&15
        assert dst in (6,8) and base in (2,3,4,5) and offset in (5,14) and base!=offset
        return Op(code,(base,offset,MEM),(dst,dst+1,MEM),loaded=(dst,dst+1),early=(base,offset),pair=True)
    if code in ("MOVW hop-8(SP),R14","MOVW limit-4(SP),R14"):
        return Op(code,(MEM,),(14,MEM),loaded=(14,))
    op = code.split()[0]
    regs = tuple(map(int,re.findall(r"R(\d+)",code)))
    if op in ("MOVW","MOVW.P"):
        assert regs==(1,12)
        return Op(code,(1,MEM),(12,MEM)+((1,) if op.endswith(".P") else ()),loaded=(12,))
    if op=="AND":
        assert regs[:2]==(12,11) and regs[2] in (5,14)
        return Op(code,regs[:2],regs[2:],early=(12,))
    if op in ("ORR","BIC"):
        assert regs==(11,)
        return Op(code,regs,regs)
    if op=="CMP":
        assert regs in ((12,),(1,14))
        return Op(code,regs,(FLAGS,))
    if op=="SUB.S":
        assert regs==(14,)
        return Op(code,regs,(14,FLAGS))
    if op in ("ADD","SUB"):
        assert len(regs) in (2,3)
        return Op(code,regs[:2],regs[-1:])
    raise ValueError("unmodeled operation "+code)


def operations(lines):
    return tuple(parse(part) for line in lines for part in line.split("; "))


def indices(bits):
    while bits:
        b = bits&-bits
        yield b.bit_length()-1
        bits ^= b


def graph(ops, whole):
    """A memory token preserves memory order. Register names stay fixed.

    req[j] contains edges for last writer, all reads since last write,
    and write after write. cool[i][d-1] gives the consumers that must
    still wait at least d issue slots right after macro i.
    """
    req = [0]*len(ops)
    cool = [[0,0,0] for _ in ops]
    reads = [0]*18
    last = [None]*18
    for j,op in enumerate(ops):
        for reg in op.reads:
            i = last[reg]
            if i is not None:
                req[j] |= 1<<i
                if reg!=MEM:
                    producer = ops[i]
                    late = reg in producer.loaded and (whole or producer.pair)
                    gap = 2*int(late)+int(whole and reg in op.early)
                    for level in range(gap):
                        cool[i][level] |= 1<<j
        for reg in op.writes:
            i = last[reg]
            if i is not None:
                req[j] |= 1<<i
            req[j] |= reads[reg]
            last[reg],reads[reg] = j,0
        for reg in op.reads:
            if reg not in op.writes:
                reads[reg] |= 1<<j
    return req,cool


def issue(cool,op,i,pending):
    """Advance past required idle slots, then the operation itself."""
    wait = sum((bits>>i)&1 for bits in pending)
    skip = wait+op.length
    shifted = pending[skip:]+(0,)*min(skip,3)
    return wait,tuple(a|b for a,b in zip(shifted,cool[i],strict=True))


def optimize(ops,whole):
    """Exact topological search. Ties minimize inversions, then source order."""
    req,cool = graph(ops,whole)
    n = len(ops)

    @cache
    def eligible(todo):
        return tuple(i for i in indices(todo) if not req[i]&todo)

    @cache
    def best(todo,pending):
        if not todo:
            return 0,0,None
        choice = None
        for i in eligible(todo):
            wait,following = issue(cool,ops[i],i,pending)
            rest,inversions,_ = best(todo^(1<<i),following)
            key = wait+rest,inversions+(todo&((1<<i)-1)).bit_count(),i
            if choice is None or key<choice:
                choice = key
        return choice

    todo,pending = (1<<n)-1,(0,0,0)
    result = []
    score = best(todo,pending)
    while todo:
        i = best(todo,pending)[2]
        _,pending = issue(cool,ops[i],i,pending)
        todo ^= 1<<i
        result.append(i)
    states = best.cache_info().currsize
    best.cache_clear()
    eligible.cache_clear()
    return tuple(result),score[0],states
