"""Shared, explicitly in-sample ternary left matrices and exact four-lane answers."""
from argparse import ArgumentParser
from dataclasses import dataclass
from hashlib import sha256
from random import Random
from struct import pack

from armprobe.report import require
from row_match import FIXTURES
from row_order import output
from row_compact import read
from row_emit_plan import ROOT as OLD

ROOT = OLD.parent/"trit"
KINDS = ("light","middle","uniform","sign","group","echo")


@dataclass(frozen=True)
class Case:
    name: str
    band: str
    m: int
    k: int
    rows: tuple       # m tuples of k signed Python ints
    b: tuple          # k tuples of four signed Python ints
    expected: tuple   # m tuples of four signed Python ints


def make(name,band,rows,seed):
    rows = tuple(tuple(row) for row in rows)
    m,k = len(rows),len(rows[0])
    require(0<k<=128 and all(len(r)==k and set(r)<={-1,0,1} for r in rows),"shape")
    rng = Random(seed)
    b = tuple((rng.randrange(-128,128),rng.randrange(-128,128),-128,127 if j&1 else -128)
              for j in range(k))
    columns = list(zip(*b))
    answer = tuple(tuple(sum(x*y for x,y in zip(row,col,strict=True)) for col in columns) for row in rows)
    require(all(abs(v)<=128*k for row in answer for v in row),"range")
    return Case(name,band,m,k,rows,b,answer)


def generated(kind,m,seed):
    rng = Random(seed)
    def spin():
        return rng.randrange(-1,2)
    if kind in KINDS[:4]:
        u,v = ((1,32),(1,3),(2,3),(1,1))[KINDS.index(kind)]
        for _ in range(m):
            yield tuple(rng.choice((-1,1)) if rng.randrange(v)<u else 0 for _ in range(128))
    elif kind=="group":
        slots = [j%8 for j in range(128)]
        rng.shuffle(slots)
        direction = [rng.choice((-1,1)) for _ in slots]
        for _ in range(m):
            hidden = [spin() for _ in range(8)]
            yield tuple(hidden[j]*d if rng.randrange(32) else spin() for j,d in zip(slots,direction))
    else:
        require(kind=="echo","kind")
        bank = [tuple(spin() for _ in range(128)) for _ in range(12)]
        for _ in range(m):
            base = rng.choice(bank)
            yield tuple(v if rng.randrange(32) else spin() for v in base)


def cases():
    """14 public-derived differences and 12 controlled generator checks."""
    prior = [r for r in read(OLD/"cases.csv") if r["band"]=="public"]
    require(len(prior)==14,"pilot sources")
    for i,r in enumerate(prior):
        f = (FIXTURES/(r["case"]+".pmm1")).read_bytes()
        require(sha256(f).hexdigest()==r["frame"],"frame")
        m = int(r["m"])
        require(m>=510,"short public source")
        rows = []
        for j in range(509):
            pos = 64+128*(j*(m-1)//509)
            rows.append(tuple(a-b for a,b in zip(f[pos:pos+128],f[pos+128:pos+256],strict=True)))
        yield make("trit-"+r["source"],"difference",rows,13450+i)
    for m in (509,4093):
        for i,kind in enumerate(KINDS):
            yield make(f"trit-{kind}-{m}",kind,generated(kind,m,78000+7*m+i),82400+7*m+i)


def summary(c):
    a = bytes(x&255 for r in c.rows for x in r)
    b = bytes(x&255 for r in c.b for x in r)
    answer = b"".join(pack("<4i",*r) for r in c.expected)
    return dict(case=c.name,band=c.band,m=c.m,k=c.k,positive=a.count(1),negative=a.count(255),
                unique=len(set(c.rows)),inputs=sha256(a+b).hexdigest(),answer=sha256(answer).hexdigest())


def main(check):
    rows = [summary(c) for c in cases()]
    require(len(rows)==26 and sum(r["m"] for r in rows)==34738,"pilot total")
    output(ROOT/"pilot.csv",rows,check)
    print(len(rows),"panels",sum(4*r["m"] for r in rows),"outputs")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
