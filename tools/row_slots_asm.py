"""Emit matched ARMv6 loops for three orderings of exactly the same operations."""
from argparse import ArgumentParser
from pathlib import Path

import row_regscan_asm as ref
from row_slots_order import operations, optimize

OUT = Path(__file__).resolve().parents[1]/"internal/indexpanel/slots_arm.s"
HEADER = ref.HEADER.replace("row_regscan_asm.py","row_slots_asm.py").replace(
    "regscanprobe && !purego","regscanprobe && slotsprobe && !purego")
WORDS = (3,5,6,7,8,9,10)
TURNS = tuple(ref.TURN)
MODES = ("source","sum","chain")


def sequence(source,label,branch):
    lines = list(source)
    pos = lines.index(label+":")+1
    end = next(i for i in range(pos,len(lines)) if lines[i].endswith(branch+" "+label.strip()))
    body = lines[pos:end]
    if "; " in lines[end]:
        body.append(lines[end].split("; ")[0])
    return operations(body)


def sources():
    for g in WORDS:
        yield "Word",g,sequence(ref.ordinary(True),f"wordloop{g}","BNE")
    for g in TURNS:
        yield "Turn",g,sequence(ref.turn(),f"\nturn{g}","BNE")
    yield "Wide",10,sequence(ref.wide(),"widepair","BPL")


def schedules(ops):
    yield "source",tuple(range(len(ops))),0,0
    for tag in MODES[1:]:
        yield tag,*optimize(ops,tag=="chain")


def loops(kind,g,ops):
    prefix = kind.lower()+str(g)
    if kind=="Wide":
        yield "widepair:"
        yield "MOVW variant+20(FP),R12"
    else:
        yield prefix+":"
        if kind=="Word" and g==3:
            yield "ADD R2,R3; MOVW pitchB+16(FP),R4; ADD R3,R4"
        yield "MOVW variant+24(FP),R12"
    yield f"CMP $1,R12; BLT {prefix}source; BEQ {prefix}sum; B {prefix}chain"
    for which,order,_,_ in schedules(ops):
        label = prefix+which
        yield label+":"
        line = []
        for i in order:
            line.append(ops[i].code)
            if ops[i].code=="STORE" or len(line)==3:
                yield "; ".join(line)
                line = []
        if line:
            yield "; ".join(line)
        yield ("BPL " if kind=="Wide" else "BNE ")+label
        yield "RET"
        if which!=MODES[-1]:
            # Unreachable after RET. Keep corresponding loops congruent
            # modulo 32 bytes in machine code. Audit after linking.
            count = (-sum(x.length for x in ops)-2)%8
            if count:
                yield "; ".join(["WORD $0xe1a00000"]*count)


def prelude(kind):
    if kind=="Wide":
        for line in ref.wide():
            if line=="widepair:":
                break
            yield line.replace("·regWideARM","·slotWideARM").replace("$4-20","$4-24")
    else:
        variants = WORDS if kind=="Word" else TURNS
        for line in ref.head(kind,variants,4 if kind=="Word" else 8):
            yield line.replace("·reg","·slot").replace("-24","-28")


def generate():
    lines = [HEADER]
    section = None
    for kind,g,ops in sources():
        if kind!=section:
            lines.extend(prelude(kind))
            section = kind
        lines.append("")
        lines.extend(loops(kind,g,ops))
    lines.extend(["widedone:","RET"])
    return "\n".join(line if not line or line.endswith(":") or line.startswith(("\n","/")) else "\t"+line
                     for line in lines)+"\n"


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    if cli.parse_args().check:
        if OUT.read_text()!=generate():
            raise SystemExit(f"stale {OUT}")
    else:
        OUT.write_text(generate())
