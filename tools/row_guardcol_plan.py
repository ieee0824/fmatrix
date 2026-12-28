"""Control the one-column decision by moving the same rows across sample positions."""
from argparse import ArgumentParser

import trit_sparse as sparse
import trit_one as one
import trit_few as few
import trit_denseone as dense
from trit_guard_one import occupancy, exact, decision
from row_gray_plan import Case
from row_onecol_plan import (ROOT as ORIGINAL, SOURCE, FIXTURES, case, digest, read, output,
                             require, packet, sample)

ROOT = ORIGINAL.parent / "guardcol"
NAMES = tuple("dense raw one fewopt pick sample guard census".split())
STRESS = ("marked", "shifted", "holes", "moved", "front", "back", "stall", "late")
SIZES = (509, 4096)


def stress(tag, m):
    """Each pair has identical multisets of A rows and exactly the same B."""
    zero, full = (0,)*128, (1,)*128
    marks = [(2*i+1)*m//16 for i in range(8)]
    if tag in ("marked", "shifted"):
        rows = [zero]*m
        for t,r in enumerate(marks):
            j = (r+(tag=="shifted"))%m
            nnz = (128,)*6+(54,67)
            rows[j] = (1,)*nnz[t]+zero[nnz[t]:]
        require([sum(map(len, few.banks(rows[(i+(tag=="shifted"))%m])[0]))
                 for i in marks] == [48]*6+[20,25], "group positions")
    elif tag in ("holes", "moved"):
        rows = [full]*m
        for r in marks:
            rows[(r+(tag=="moved"))%m] = zero
    else:
        require(tag in STRESS[4:], "stress group")
        d = (156*m-2)//173 + (tag in ("front","back"))
        rows = [full]*d+[zero]*(m-d)
        if tag in ("back", "late"):
            rows.reverse()
    # Column 0 has full negative range, 1 full positive, 2 and 3 are mixed.
    right = tuple((-128,127,(113*j+11)%256-128,(43*j+167)%256-128) for j in range(128))
    value = {r:tuple(sum(a*b for a,b in zip(r,col)) for col in zip(*right)) for r in set(rows)}
    return Case(f"{tag}-{m}", tag, m, 128, tuple(rows), right, tuple(value[r] for r in rows))


def records(c, prefix, nnz):
    m = c.m
    book = {}
    def record(n, sha, v):
        book[n] = dict(case=prefix, method=n, reader=n, left_B=v["left"], work_B=v["table"],
                       left_sha=sha, kernel=4*v["total"], calls=4, read=0, write=16*m,
                       table_read=4*v["table_read"], table_write=4*v["table_write"])

    record("dense",digest(bytes(x&255 for x in dense.layout(c.rows))),dense.price(m))
    raw = sparse.encode(c.rows,sparse.BY_NAME["raw"],None)
    require(len(raw)==2*m+nnz, "raw lengths")
    record("raw",digest(raw),dict(left=2*m+nnz,table=0,total=3+12*m+3*nnz,table_read=0,table_write=0))
    signs = nnz == 128*m
    record("one",digest(one.encode(c.rows,signs)),one.price(m,signs))
    data, info = few.encode(c.rows,True)
    record("fewopt",digest(data),info)
    occ = occupancy(c.rows)
    value, size, work, winner = exact(occ)
    chosen, seen, calls = decision(occ)
    require(chosen == winner and
            (value*4,size,work)==tuple(book[winner][f] for f in ("kernel","left_B","work_B")),
            "exact price "+prefix)
    guess = sample(c.rows,winner)
    for n in NAMES[4:]:
        book[n] = dict(book[guess if n=="sample" else chosen],method=n)
    meta = dict(case=prefix, m=m, stop=seen, blocks=calls, census_blocks=(m+127)//128,
                pick=winner, sample=guess, picked=value, sampled=book[guess]["kernel"]//4)
    return book, meta


def panels():
    for r in read(SOURCE/"cases.csv"):
        yield case(r), "source"
    for m in SIZES:
        for tag in STRESS:
            yield stress(tag,m), "stress"


def main(check):
    old = {(p["case"],p["method"]):p for p in read(ORIGINAL/"plans.csv")}
    original = {r["case"]:r for r in read(ORIGINAL/"cases.csv")}
    rows, plans, seen = [], [], []
    for c,kind in panels():
        name = "guardcol-"+c.name
        inputs, answer, blob = packet(c)
        nnz = sum(x!=0 for r in c.rows for x in r)
        book, meta = records(c,name,nnz)
        if kind=="source":
            key = "onecol-"+c.name
            require(digest(blob)==original[key]["frame"],"changed frame "+key)
            for n in NAMES[:6]:
                require(old[key,n]=={k:(key if k=="case" else str(v)) for k,v in book[n].items()},
                        "changed plan "+key+" "+n)
        elif c.band in ("marked","holes"):
            require(meta["pick"]!=meta["sample"],"sample stress")
        path = FIXTURES/(name+".pmm1")
        if check or path.exists():
            require(path.read_bytes()==blob,"packet "+name)
        else:
            path.write_bytes(blob)
        row = dict(case=name,source=c.name,band=kind,m=c.m,k=128,degree=0,nnz=nnz,
                   inputs=digest(inputs),answer=digest(answer),aux_B=0,frame_B=len(blob),frame=digest(blob))
        rows.append(row)
        plans.extend(book.values())
        seen.append(meta)
    require(len(rows)==72 and len(plans)==len(rows)*len(NAMES),"panels")
    output(ROOT/"cases.csv",rows,check)
    output(ROOT/"plans.csv",plans,check)
    output(ROOT/"decisions.csv",seen,check)


if __name__=="__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check",action="store_true")
    main(parser.parse_args().check)
