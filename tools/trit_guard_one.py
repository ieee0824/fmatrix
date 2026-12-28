"""R24 exact guard for the A32 single-column chooser.

No guest execution or timing. --fixtures reads the 56 onecol panels.
"""
from argparse import ArgumentParser
from collections import Counter
from csv import DictReader
from hashlib import sha256
import os
from pathlib import Path
import re
from struct import iter_unpack
from subprocess import check_output

from armprobe.report import require
from four512_words import target

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT/"internal/tritfew/guard_arm.s"
SYMBOLS = ("guardCountARM",)


def code(elf=None):
    if elf:
        for name in SYMBOLS:
            text = check_output(["go","tool","objdump","-s",f"tritfew[.]{name}$",str(elf)],text=True)
            lines = [r.split() for r in text.splitlines() if r.strip() and not r.startswith("TEXT")]
            addresses = [int(x[1],16) for x in lines]
            require(lines and addresses == list(range(addresses[0],addresses[0]+4*len(lines),4)),
                    "missing, duplicated or discontinuous symbol "+name)
            yield name, tuple(int(x[2],16) for x in lines)
        return
    goroot = Path(check_output(["go","env","GOROOT"],text=True).strip())
    listing = check_output(["go","tool","asm","-p","fmatrix/internal/tritfew","-I",
                            str(goroot/"pkg/include"),"-S","-o",os.devnull,str(SOURCE)],
                           text=True,env=dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6"))
    result = {}
    for line in listing.splitlines():
        match = re.match(r"\S+[.](\w+) STEXT ",line)
        if match:
            name = match[1]
            require(name not in result, "duplicate assembly symbol")
            result[name] = bytearray()
        raw = re.match(r"^\s*0x([0-9a-f]+) ((?:[0-9a-f]{2} ){4,16})",line)
        if raw:
            require(len(result[name]) == int(raw[1],16), "listing gap")
            result[name].extend(bytes.fromhex(raw[2]))
    require(set(result)==set(SYMBOLS), "assembly symbols")
    for name in SYMBOLS:
        yield name, tuple(x for x, in iter_unpack("<I",result[name]))




def audit(words):
    prefix = (0xe28d4004,0xe894000f,0xe3a04001,0xe1844404,0xe1844804,
              0xe3a05008,0xe1855385,0xe1855705,0xe3a0c0ff,0xe1a0c08c)
    pair = (0xe8b00b80,0xe0077004,0xe0088004,0xe0099004,0xe00bb004,
            0xe1877208,0xe189920b,0xe0080597,0xe00b0599,0xe00c8ba8,
            0xe00cbbab,0xe19180b8,0xe191b0bb,0xe0866008,0xe086600b)
    require(words[:-2]==prefix+(0xe3a06000,)+pair*8+(0xe0c260b2,0xe2533001),
            "count loop and arguments")
    require(target(words,len(words)-2,0x1a)==len(prefix) and words[-1]==0xe28ef000,
            "row branch and return")
    require(len(words)-len(prefix)-1==124,"count cost")
    print("guardCountARM",4*len(words),"bytes, 11 + 124n positions")


def occupancy(rows):
    out = []
    for row in rows:
        t = sum(x!=0 for x in row)
        h = sum(any(row[i:i+w]) for j in range(0,128,8)
                for i,w in ((j,3),(j+3,3),(j+6,2)))
        out.append((t,h))
    return out


def terms(t,h):
    # Price, then bytes. Only the direct option works without a table.
    choices = [(183,32)]
    if t<=30:
        choices.append((10+3*t,2+t))
    if h<=28:
        choices.append((48+3*h,4+h))
    return min(choices)


def exact(occupied):
    m = len(occupied)
    prices, sizes = zip(*(terms(*r) for r in occupied))
    table = (878+sum(prices),sum(sizes),2048,"fewopt")
    if all(t<=30 for t,h in occupied):
        n = sum(t for t,h in occupied)
        table = min(table,(8+10*m+3*n,2*m+n,0,"fewopt"))
    binary = all(t==128 for t,h in occupied)
    one = ((953+83*m,24*m) if binary else (876+166*m,32*m))+(2048,"one")
    return min((one,table),key=lambda x:x[:2])


def decision(occupied,step=128,adaptive=True):
    """Return chosen reader, rows counted, and calls needed for those rows."""
    m = len(occupied)
    total = size = 0
    required = False
    calls = 0
    stop = 0
    for i,(t,h) in enumerate(occupied,1):
        if i>stop:
            slack = 166*m-2-total-10*(m-stop)
            stop += min(step,m-stop,(slack//173+1 if adaptive else step))
            calls += 1
        c,b = terms(t,h)
        total += c
        size += b
        required |= t>30
        if i==stop and required and total+10*(m-i)>166*m-2:
            return "one",i,calls
    fixed = required and total==166*m-2 and size==32*m
    return ("one" if fixed else "fewopt"),m,calls


def small():
    def project(field):
        raw = bytes(x&255 for x in field)
        a = int.from_bytes(raw[:4],"little")&0x01010101
        b = int.from_bytes(raw[4:],"little")&0x01010101
        return (((a|b<<4)*0x01020408)>>23)&510

    for v in range(3**8):
        field = tuple((v//3**j)%3-1 for j in range(8))
        mask = sum((x!=0)<<i for i,x in enumerate(field))
        require(project(field)==2*mask,"field offset")
    # The feasible row states form adjacent integer intervals.
    shapes = [(t,h) for h in range(49) for t in range(h,2*h+min(32,h)+1)]
    for t,h in shapes:
        c,b = terms(t,h)
        require(10<=c<=183 and 2<=b<=32,"record limits")
        if t<=30:
            gain = max(0,3*(t-h)-38)
            require(c==10+3*t-gain,"short price")
            require(b==2+t-(t-h-2 if gain else 0),"short bytes")
        else:
            require(c==(48+3*h if h<=28 else 183),"long price")
            require(b==min(32,4+h),"long bytes")
    for m in range(1,4097):
        point = (156*m-2)//173+1
        require(173*(point-1)<=156*m-2<173*point,"sharp prefix")
        require(8+100*m<876+166*m and 953+83*m<878+183*m,"exceptional prices")
    for inp,mode in (([(23,23)]+[(128,48)]*5,"fewopt"),
                     ([(30,30)]*16+[(128,48)]*62,"one")):
        require(decision(inp)[0]==exact(inp)[3]==mode,"tie resolution")
        require(sum(terms(*r)[0] for r in inp)==166*len(inp)-2,"tie price")
    bad = [(0,0)]*4096
    for i in range(8):
        bad[(2*i+1)*256] = (128,48) if i<6 else ((54,20) if i==6 else (67,25))
    require(decision(bad)[0]=="fewopt" and exact(bad)[0]==43087,"sample adversary")
    # At a real 32-row stop, one nonempty row can change the winner.
    m,n = 35,32
    tie = [(128,48)]*31+[(51,19)]+[(0,0)]*3
    require(sum(terms(*r)[0] for r in tie)==166*m-2 and exact(tie)[3]=="fewopt" and
            decision(tie)[0]=="fewopt","equal prefix")
    tie[n] = (128,48)
    require(exact(tie)[3]=="one","completion changes winner")
    first = (156*4096-2)//173+1
    adverse = [(128,48)]*(first-1)+[(0,0)]*(4097-first)
    require(decision(adverse)==("fewopt",4096,431),"many small calls")
    print("6561 fields,",len(shapes),"row states, all 4096 sizes, both ties and sample adversary")


def development():
    root = ROOT/"results/row-order/onecol"
    with (root/"cases.csv").open(newline="") as f:
        items = list(DictReader(f))
    with (root/"plans.csv").open(newline="") as f:
        expected = {x["case"]:x for x in DictReader(f) if x["method"]=="pick"}
    require(len(items)==len(expected)==56,"development names")
    totals = {b:Counter() for b in (1,8,16,32,64,128,256,4096)}
    totals["adaptive"] = Counter()
    for rec in items:
        name,m = rec["case"],int(rec["m"])
        require(Path(name).name==name and name.startswith("onecol-"),"frame")
        data = (ROOT/"build/row-groups-inputs"/(name+".pmm1")).read_bytes()
        require(sha256(data).hexdigest()==rec["frame"],"record hash")
        occupied = occupancy(iter_unpack("<128b",data[64:64+128*m]))
        value,left,work,mode = exact(occupied)
        target_row = expected[name]
        require((4*value,left,work,mode)==(int(target_row["kernel"]),int(target_row["left_B"]),
                int(target_row["work_B"]),target_row["reader"]),"recorded plan")
        for b,stats in totals.items():
            if b=="adaptive":
                chosen,seen,calls = decision(occupied)
                require(seen==decision(occupied,1,False)[1],"earliest stop")
            else:
                chosen,seen,calls = decision(occupied,b,False)
            require(chosen==mode,"guard choice")
            stats.update(rows=m,seen=seen,early=int(seen<m),one=int(chosen=="one"),left=left,
                         calls=calls,positions=11*calls+124*seen)
    require((totals[32]["seen"],totals[32]["early"])==(94709,33),"fixed guard totals")
    require((totals["adaptive"]["seen"],totals["adaptive"]["early"])==(94220,35),"Go guard totals")
    names = "rows seen early calls positions one left".split()
    print("block",*names)
    for k,stats in totals.items():
        print(k,*(stats[x] for x in names))


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("executable",nargs="?",type=Path)
    cli.add_argument("--elf",type=Path)
    cli.add_argument("--fixtures",action="store_true")
    args = cli.parse_args()
    for name,words in code(args.elf or args.executable):
        audit(words)
    small()
    if args.fixtures:
        development()


if __name__=="__main__":
    main()
