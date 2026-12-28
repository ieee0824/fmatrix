"""Finite full-support comparisons. All matrices are synthetic."""
from argparse import ArgumentParser
from random import Random

from row_book_plan import FIXTURES, ROOT as BOOK, digest, read, output
from row_hold_plan import material
from trit_pilot import generated, make, require, summary

ROOT = BOOK.parent/"bipolar"
SIZES = (1,8,31,63,127,257,1021,4096)
KINDS = ("independent","eight","changes")


def signs(kind,m,seed):
    rng = Random(seed)
    def toss():
        return 1 if rng.getrandbits(1) else -1
    index = [j%8 for j in range(128)]
    rng.shuffle(index)
    direction = [toss() for _ in range(128)]
    prev = [toss() for _ in range(128)]
    for i in range(m):
        if kind=="independent":
            yield tuple(toss() for _ in range(128))
        elif kind=="eight":
            latent = [toss() for _ in range(8)]
            yield tuple(latent[j]*d*(-1 if rng.randrange(32)==0 else 1)
                        for j,d in zip(index,direction,strict=True))
        else:
            require(kind=="changes","generator")
            if i:
                prev = [(-x if rng.randrange(64)==0 else x) for x in prev]
            yield tuple(prev)


def cases():
    development = {int(r["m"]):r for r in read(BOOK/"cases.csv") if r["band"]=="sign"}
    for m in (509,4093):
        c = make("bipolar-sign-"+str(m),"sign",generated("sign",m,78000+7*m+3),82400+7*m+3)
        require(all(summary(c)[k]==development[m][k] for k in ("inputs","answer")),"development")
        yield c
    for m in SIZES:
        for k,kind in enumerate(KINDS):
            s = 10*m+k
            yield make(f"bipolar-{kind}-{m}",kind,signs(kind,m,281100+s),329700+s)


def main(check,frames):
    panels,plans = [],[]
    for c in cases():
        require(all(set(row)<={-1,1} for row in c.rows),"zero")
        data,r,rows = material(c,family="bipolar")
        if frames:
            f = FIXTURES/(c.name+".pmm1")
            f.parent.mkdir(parents=True,exist_ok=True)
            if not f.exists():
                with f.open("xb") as out:
                    out.write(data)
            require(digest(f.read_bytes())==r["frame"],"changed frame")
        panels.append(r)
        plans.extend(rows)
        print(c.name,r["frame_B"],flush=True)
    require(len(panels)==26 and len(plans)==520,"roster")
    output(ROOT/"cases.csv",panels,check)
    output(ROOT/"book.csv",plans,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--frames",action="store_true")
    main(**vars(cli.parse_args()))
