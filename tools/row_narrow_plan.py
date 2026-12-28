"""Static prices and independently encoded bodies for the two signed trials."""
from argparse import ArgumentParser

from row_gray_plan import (ROOT as GRAY, FIXTURES, WALKS, case, cost, digest, read, output,
                           require, source)
from trit_bipolar import ROOT as BIPOLAR

ROOT = GRAY.parent/"narrow"
NAMES = tuple("dense csr raw ref2 ref4 mix2 mix4 tile2 tile4 skip2 skip4 walk2 walk4 delta2 delta4 tri2 tri4 tdual2 tdual4 byte2 byte4 bytedual2 bytedual4 escape escaperef five2 five4".split())
SIGNS = tuple("dense raw ref2 ref4 tile2 tile4 byte2 byte4 walk2 walk4 mask2 mask4 five2 five4 signs42 signs44 signs672 signs674".split())
BYTE = dict(byte2="tile2",byte4="tile4",bytedual2="tdual2",bytedual4="tdual4")
LABELS = {"narrow":NAMES,"bipolar":SIGNS}
FOLDERS = {"narrow":ROOT,"bipolar":BIPOLAR}


def materials(family):
    if family=="narrow":
        yield from source()
    else:
        require(family=="bipolar","family")
        book = {(r["case"],r["method"]):r for r in read(BIPOLAR/"book.csv")}
        for r in read(BIPOLAR/"cases.csv"):
            yield r,book


def baseline(row,p):
    n,m = p["method"],int(row["m"])
    t,d,u = (int(p[k]) for k in ("terms","updates","dual"))
    writes = int(p["work_B"]) if n not in BYTE.values() else (1+u)*(1024+8*d)
    reads = dict(dense=1024*m,raw=0,csr=0).get(n,8*t+16*d)
    return dict(left=int(p["left_B"]),table=int(p["work_B"]),terms=t,passes=1,
                refs=int(p["refs"]),total=cost(row,p)["total"],read=16*int(p["refs"])*(n in ("ref2","ref4")),
                write=16*m,table_read=reads,table_write=writes)


def inherited(p,m):
    n = p["method"]
    t,h = int(p["terms"]),int(p["passes"])
    writes = 4096 if n.startswith("skip") else 32*81*8 if n in WALKS else (9+42*27)*8
    return dict(left=int(p["left_B"]),table=int(p["work_B"]),terms=t,passes=h,
                total=int(p["kernel"]),read=8*m*(h-1),write=8*m*(h+1),
                table_read=8*t,table_write=writes)


def sign_controls(c):
    from trit_block_sparse import masks
    from trit_block_basis import full4
    from trit_walk_words import scan_cost
    m = c.m
    for n,p,total in (("mask2",2,1373+306*m),("mask4",1,1349+298*m),
                      ("walk2",11,217*32+scan_cost(m,3)),("walk4",6,217*32+scan_cost(m,6))):
        mask = n.startswith("mask")
        data = b"".join(map(masks,c.rows)) if mask else full4(c,WALKS[n][1])
        t = m*(64 if mask else 32)
        yield n,dict(left=len(data),table=(2048 if mask else 1944)*(1+n.endswith("4")),
                     terms=t,passes=p,total=total,read=8*m*(p-1),write=8*m*(p+1),
                     table_read=8*t,table_write=4096 if mask else 32*81*8),data


def transform(family,c,old,raw):
    import trit_bytebook as byte
    import trit_escape as escape
    from trit_build_words import update_cost
    m = c.m
    b = 64+128*m
    start = b+512+((16*m+31)&~31)
    base = byte.column_sets(raw[64:b])
    for n,original in BYTE.items():
        if n not in LABELS[family]:
            continue
        p = old[c.name,original]
        pos = start+int(p["offset"])
        dual,slots,d = bool(int(p["dual"])),int(p["slots"]),int(p["updates"])
        wide = (1+dual)*slots>256
        program = raw[pos:pos+4*d]
        require(digest(program)==p["program_sha"] and not int(p["hints_B"]),"book metadata")
        data,lengths,hist = byte.encode(base,m,dual,slots,program)
        byte.check_product(data,raw[b:b+512],raw[b+512:b+512+16*m],m,dual,slots,program)
        t = sum(lengths)
        lists = (1+wide)*(2-dual)
        require(len(data)==4*d+lists*m+t and t==int(p["terms"]),"byte count")
        price = byte.scan_cost(m,dual,wide,hist)+(616 if dual else 315)+update_cost(d,dual)
        yield n,dict(left=len(data),table=8*(1+dual)*slots,terms=t,passes=1,total=price,
                     peak=lists+max(lengths),read=0,write=16*m,table_read=16*d+8*t,
                     table_write=8*(128+d)*(1+dual)),data
    if family=="narrow":
        p = old[c.name,"ref2"]
        pos = start+int(p["offset"])
        hints = raw[pos:pos+2*m]
        require(int(p["hints_B"])==2*m and digest(hints)==p["hint_sha"],"candidate distances")
        for n,data,v in escape.evaluate(c,hints):
            yield n,v,data
    else:
        import trit_signs as signs
        yield from sign_controls(c)
        for mode,n in enumerate(signs.NAMES):
            data = signs.encode(c.rows,mode)
            signs.decode(c,data,mode)
            yield n,signs.price(m,mode),data
    yield from fives(c)


def fives(c):
    import trit_five as five
    for n in ("five2","five4"):
        data = five.encode(n,c.rows)
        five.verify(c,n,data)
        v = five.price(n,c.m)
        v.update(table_read=8*26*c.m,table_write=8*(25*243+27))
        yield n,v,data


def record(c,n,v,sha):
    fields = ("terms","passes","read","write","table_read","table_write")
    return dict(case=c,method=n,left_B=v["left"],work_B=v["table"],kernel=v["total"],
                **{k:v[k] for k in fields},refs=v.get("refs",0),peak=v.get("peak",""),
                dense=v.get("dense",0),copies=v.get("copies",0),left_sha=sha)


def plans(family):
    previous = {(r["case"],r["method"]):r for r in read(GRAY/"plans.csv")}
    for row,old in materials(family):
        c = case(row)
        raw = (FIXTURES/(c.name+".pmm1")).read_bytes()
        new = {}
        for n,v,data in transform(family,c,old,raw):
            require(len(data)==v["left"] and n not in new,"retained bytes")
            new[n] = record(c.name,n,v,digest(data))
        for n in LABELS[family]:
            if n in new:
                yield new.pop(n)
            elif (c.name,n) in old:
                p = old[c.name,n]
                yield record(c.name,n,baseline(row,p),p["left_sha"])
            else:
                p = previous[c.name,n]
                yield record(c.name,n,inherited(p,c.m),p["left_sha"])
        require(not new,"unused candidate")
        print(family,c.name,flush=True)


def main(family,check):
    root = FOLDERS[family]
    if family=="narrow":
        output(root/"cases.csv",read(GRAY/"cases.csv"),check)
    output(root/"plans.csv",plans(family),check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("family",choices=LABELS)
    cli.add_argument("--check",action="store_true")
    main(**vars(cli.parse_args()))
