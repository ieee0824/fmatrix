"""Prepare only column/layout hints for the no-route ternary interval tables."""
from argparse import ArgumentParser
from collections import Counter
from pathlib import Path
from struct import iter_unpack, pack, unpack_from

from trit_codec import neighbors
from trit_joint_codec import layers, optimize, right, wire
from trit_pilot import cases, make, require

ROOT = Path(__file__).resolve().parents[1]
NAMES = ("lut2","lut4","lut4dual")
HASH = 0x9e3779b1


def hints(p, order, words, stats=None):
    """Compile block-local keys from the final symbolic values, never from B."""
    require(sum(p.widths) == len(order) == 128 and all(1 <= w <= 8 for w in p.widths),
            "interval widths")
    # A fallback with no interval grouping may have been emitted in the
    # natural singleton order. If both orders agree, either gives the same IDs.
    if len(p.widths) == 128 and all(all(abs(x) < abs(y) for x,y in zip(r,r[1:]))
                                    for r in p.ids):
        order = tuple(range(128))
    symbols = right(((0,0,0,0),)*128, words, p.slots, False)
    owner, blocks, starts = {}, [], []
    first = domain = 0
    for i,w in enumerate(p.widths):
        block = order[first:first+w]
        blocks.append(block)
        starts.append(domain)
        owner.update((j,i) for j in block)
        first += w
        domain += (3**w-1)//2
    keys = {}
    for slot in sorted({abs(v)-1 for row in p.ids for v in row}):
        pos,neg,scale,*_ = symbols[slot]
        mask = pos|neg
        b = owner[(mask & -mask).bit_length()-1]
        q = 0
        for j in blocks[b]:
            q = 3*q + ((pos>>j)&1) - ((neg>>j)&1)
            mask &= ~(1 << j)
        require(scale == 1 and not mask and q > 0 and (b,q) not in keys, "canonical root")
        keys[b,q] = slot+1
    # At most half full in the linear-probing form. A small direct table
    # is faster and avoids the need to store the key in either form.
    capacity = 1 << max(1,(2*len(keys)-1).bit_length())
    if domain <= max(256,capacity):
        capacity,shift = domain,0
    else:
        shift = 32-(capacity.bit_length()-1)
    require(1 <= capacity <= 1024, "directory cells")
    entries = [0]*capacity
    visits = {}
    for (b,q),slot in sorted(keys.items()):
        index = starts[b]+q-1
        probes = 1
        if shift:
            index = (((b<<12 | q)*HASH)&0xffffffff) >> shift
            while entries[index]:
                index = (index+1) & (capacity-1)
                probes += 1
        require(not entries[index], "directory collision")
        entries[index] = slot
        visits[slot] = probes
    if stats is not None:
        stats.update(visits)
    head = pack("<BBH",len(blocks),shift,capacity)+bytes(order)+bytes(p.widths)
    return head + bytes(len(head)&1) + pack(f"<{capacity}H", *entries)


def _plans(c, lookups):
    """Physical little-endian program, shared column layout and oracle body."""
    require(c.k == 128 and 1 <= c.m <= 4096, "LUT dimensions")
    panel = layers(c,tuple(((i,),0) for i in range(c.m)))
    order = neighbors(tuple(zip(*panel.rows,strict=True)))
    small,large = optimize(panel)
    result = {}
    for name,p in zip(NAMES[:2],(small,large),strict=True):
        data = wire(p,False,False)
        cut = 4*len(p.commands)
        layout = hints(p,order,data[:cut],lookups[name])
        require(len(layout) <= 2308, "bounded hint length")
        result[name] = (False,p.slots,data[:cut],layout,data[cut:])
    data = wire(small,False,True)
    cut = 4*len(small.commands)
    result[NAMES[2]] = (True,small.slots,data[:cut],result["lut2"][3],data[cut:])
    lookups[NAMES[2]] = lookups["lut2"]
    return result


def plans(c):
    """Return the three R15 original-order LUT plans, with no row hints."""
    return _plans(c, {name: {} for name in NAMES})


def tiny():
    yield make("zero","unit",[(0,)*128],103)
    yield make("edge","unit",[(1,)*128,(-1,)*128, (0,)*128,
                               tuple((-1,0,1)[j%3] for j in range(128))],104)
    yield make("sign","unit",[tuple(-1 if i & (1 << (j%6)) else 1 for j in range(128))
                               for i in range(64)],105)


def validate(samples, output):
    totals = {name:Counter() for name in NAMES}
    n = 0
    for c in samples:
        left = bytes(x&255 for row in c.rows for x in row)
        lookups = {name: {} for name in NAMES}
        for name,(dual,slots,program,layout,body) in _plans(c,lookups).items():
            s = totals[name]
            require(len(program)%4 == 0 and len(program) <= 16384, "word count")
            require(128 <= slots <= 512//(1+dual), "physical slots")
            for i in range(0,len(program),4):
                word, = unpack_from("<I",program,i)
                x,y,f,z = word&511, (word>>9)&511, (word>>19)&1, word>>23
                require(max(x,y,z) < slots*(1+dual) and not word&0x740000, "physical word")
                require(not dual or not (f | ((x|z)&1)), "dual orientation")
            s.update(program=len(program),body=len(body),hints=len(layout),
                     hashed=int(layout[1] != 0),direct=int(layout[1] == 0))
            s["max_hint"] = max(s["max_hint"],len(layout))
            # The first matching cell is reached after as many probes as
            # insertion used, since no entry is subsequently moved or deleted.
            data = body[:len(body)-(2-dual)*c.m]
            freq = Counter(offset//(8*(1+dual))+1 for offset, in iter_unpack("<H", data))
            require(freq.keys() == lookups[name].keys(), "root set")
            s.update(terms=len(data)//2,visits=sum(f*lookups[name][j] for j,f in freq.items()))
            s["max_visits"] = max(s["max_visits"],max(lookups[name].values(),default=0))
            if output is not None:
                output.write(pack("<6I",c.m,slots,dual,len(program),len(layout),len(body)))
                for data in (left,program,layout,body):
                    output.write(data)
        n += 1
    print("panels",n)
    for name,s in totals.items():
        print(name,dict(s))
    return n,totals


def main():
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--fixtures",action="store_true",help="run the 26 development panels")
    cli.add_argument("--go",action="store_true",help="also compare every body with the Go builder")
    args = cli.parse_args()
    samples = cases() if args.fixtures else tiny()
    if args.go:
        import os
        from subprocess import run
        from tempfile import TemporaryDirectory, TemporaryFile

        with TemporaryDirectory() as directory, TemporaryFile() as records:
            binary = str(Path(directory)/"lut.test")
            run(["go","test","-c","-o",binary,"./internal/indexpanel/trit_book_lut.go",
                 "./internal/indexpanel/trit_book_lut_test.go"],cwd=ROOT,check=True)
            n,totals = validate(samples,records)
            records.seek(0)
            run([binary,"-test.run","^TestTritBookLUTPlans$","-test.v"], stdin=records,
                env=dict(os.environ,FMATRIX_LUT_CASES=str(3*n)),check=True)
    else:
        n,totals = validate(samples,None)
    if args.fixtures:
        require(n == 26, "development panel count")
        for name,expected in zip(NAMES,(2204292,1689664,2169554),strict=True):
            require(totals[name]["program"]+totals[name]["body"] == expected, "retained left")


if __name__ == "__main__":
    main()
