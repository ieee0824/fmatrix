"""Frozen signed validation rows, separate from the development and binary panels."""
from argparse import ArgumentParser
from collections import Counter
from decimal import Decimal
from random import Random

from armprobe.report import require
from row_compact import read
from row_order import output
from transfer_data import ROOT as BINARY, SOURCES, archive, lines
from trit_pilot import ROOT as TRIT, make, summary

ROOT = TRIT.parent/"hold"
BANDS = dict(multiple=4, spoken=10, letters=4, width=6, latent=3, copies=3)
SIZES = (257,1021,4096)
N = sum(BANDS.values())


def panels(name,band,rows):
    n = len(rows[0])
    require(1<=len(rows)<=4096 and all(len(row)==n for row in rows), "rectangular")
    for j in range(0,n,128):
        yield name+"-"+str(j//128),band,[tuple(r[j:j+128])+(0,)*max(0,j+128-n) for r in rows]


def paired(rows):
    """Sign of the difference. Use each source row precisely once."""
    require(len(rows)%2==0,"unpaired")
    return [tuple((x>y)-(x<y) for x,y in zip(a,b,strict=True))
            for a,b in zip(rows[::2],rows[1::2],strict=True)]


def halves(rows):
    cut = len(rows)//2
    return (rows[:cut], rows[cut:])


def public():
    for name,n in (("fac",216),("pix",240)):
        source = lines("mfeat","mfeat-"+name)
        values = [tuple(map(int,r.split())) for r in source[1::2]]
        require(len(source)==2000 and all(len(r)==n for r in values),"mfeat")
        yield from panels(name,"multiple",paired(values))
    high,low = Decimal(".25"),Decimal("-.25")
    source = lines("isolet","isolet1+2+3+4.data.Z")
    rows = []
    for line in source:
        values = line.split(b",")
        require(len(values)==618,"speech width")
        rows.append(tuple((v>=high)-(v<=low) for v in map(Decimal,line.decode("ascii").split(",")[:-1])))
    require(4096<len(rows)<=8192,"speech length")
    for j,part in enumerate(halves(rows)):
        yield from panels("spoken-"+str(j),"spoken",part)
    source = lines("letters","letter-recognition.data")
    rows = []
    for line in source[8192:]:
        ids = tuple(map(int,line.split(b",")[1:]))
        require(len(ids)==16 and all(0<=v<16 for v in ids),"letter width")
        rows.append(bytes(v==i for v in ids for i in range(16)))
    require(len(source)==20000 and len(rows)==11808,"letter length")
    for j,part in enumerate(halves(paired(rows))):
        yield from panels("letters-"+str(j),"letters",part)


def generated(m,j):
    rng = Random(553000+7*m+j)
    sign = lambda: rng.choice((-1,1))
    fresh = lambda: rng.randrange(-1,2)
    noise = lambda v: v if rng.randrange(8) else fresh()
    if j<2:
        width = 42+j
        for _ in range(m):
            row = [0]*128
            for k in rng.sample(range(128),width):
                row[k] = sign()
            yield tuple(row)
    elif j==2:
        sources = list(range(16))*8
        rng.shuffle(sources)
        signs = [sign() for _ in sources]
        for _ in range(m):
            h = [fresh() for _ in range(16)]
            yield tuple(noise(h[k]*s) for k,s in zip(sources,signs,strict=True))
    else:
        require(j==3,"generator index")
        prototypes = [tuple(fresh() for _ in range(128)) for _ in range(32)]
        for _ in range(m):
            yield tuple(noise(v) for v in rng.choice(prototypes))


def artificial():
    for m in SIZES:
        for j,name in enumerate(("width42","width43","latent","copies")):
            yield name+"-"+str(m),"width" if j<2 else name,generated(m,j)


def cases():
    from itertools import chain
    for i,(name,band,rows) in enumerate(chain(public(),artificial())):
        yield make("hold-"+name,band,rows,902700+i)


def main(check,fetch):
    for key in SOURCES:
        archive(key,fetch)
    records = [summary(c) for c in cases()]
    require(Counter(r["band"] for r in records)==BANDS,"bands")
    require(len({r["case"] for r in records})==N,"unique cases")
    hashes = {r["inputs"] for r in records}
    old = {r["inputs"] for d in (TRIT,BINARY) for r in read(d/"cases.csv")}
    require(len(hashes)==N and hashes.isdisjoint(old),"full operand collision")
    output(ROOT/"pilot.csv",records,check)
    print(N,"panels",sum(r["m"] for r in records),"rows")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--fetch",action="store_true")
    main(**vars(cli.parse_args()))
