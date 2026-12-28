"""Generate portable column recipes twice, without giving the Go planner B or C."""
from argparse import ArgumentParser
from array import array
from collections import Counter
from hashlib import sha256
from random import Random
from struct import pack, pack_into
import subprocess

from armprobe.report import require
from row_compact import read
from row_order import output
from row_match import FIXTURES
from row_anchor_arm import materialize
import row_alternating_arm as alt
import turns_rival_basis as independent

ROOT = alt.ROOT.parent/"arbor"
METHODS = ("tree","positive","center","hybrid","narrow","lengths")
BANDS = dict(alt.BANDS,few=3,cloud=3,iid=3)
SIZE = 272
HOST = independent.ROOT/"build/arborplan"


def fresh(m):
    rng = Random(202612290700+m)
    def draw(d):
        return sum(1<<j for j in rng.sample(range(128),d))
    few = [draw(8) for _ in range(m)]
    prototypes = [rng.getrandbits(128) for _ in range(16)]
    cloud = [prototypes[rng.randrange(16)]^draw(2) for _ in range(m)]
    iid = [rng.getrandbits(128) for _ in range(m)]
    rng = Random(202612290800+m)
    b = array("b",[-128,127]+[rng.randrange(-128,128) for _ in range(510)])
    for band,words in (("few",few),("cloud",cloud),("iid",iid)):
        yield alt.describe(materialize(f"held-{band}-{m}",band,words,b),words)


def solve(row):
    words,rhs,answers = independent.read_fixture(row)
    m = len(words)
    cols = independent.columns(words,128)
    tree,_ = independent.spanning(cols)
    tree,_,_,_ = independent.exchange(tree,cols)
    _,states = independent.evaluate([tree],cols)
    pure = independent.encode([tree],states,128)
    _,_,forest = independent.prune(tree,states,m//40)
    cut = independent.encode(forest,states,128)
    hybrid = independent.fill(*cut,128)
    flip = sum(1<<j for j,(a,b) in enumerate(cols) if a.bit_count()>b.bit_count())
    routes = [(pure,len(pure[1]),None)]
    for mask in (None,flip):
        uses = [(b if (mask or 0)>>j&1 else a,0) for j,(a,b) in enumerate(cols)]
        routes.append((independent.fill(uses,[],128,False),0,mask))
    routes.append((hybrid,len(cut[1]),None))
    recipes = bytearray()
    plans = []
    for name,((uses,pairs),trees,mask) in zip(METHODS[:4],routes,strict=True):
        record = bytes([len(pairs),trees])+(mask or 0).to_bytes(16,"little")+bytes(x for p in pairs for x in p)
        require(len(record)<=SIZE,"budget")
        recipes.extend(record.ljust(SIZE,b"\0"))
        signed = name in ("tree","hybrid")
        raw = independent.serialize(m,128,uses,pairs,signed,mask,False)
        count = independent.decode(raw,words,rhs,answers,signed,mask is not None,False)
        body = dict(case="arbor-"+row["case"],method=name,terms=count.terms,negative=count.negative,
                    pairs=count.nodes,trees=trees,differences=count.diff,left_B=count.left,
                    work_B=count.work,kinds=count.distinct)
        plans.append(body)
        if name=="hybrid":
            plans.append(dict(body,method="narrow",left_B=count.compact))
            saved = m-2*count.distinct-1 if count.distinct<=256 else -1
            plans.append(dict(body,method="lengths",left_B=count.left-saved))
    return bytes(recipes),plans


def generate(row,recipes):
    data = bytearray((FIXTURES/(row["case"]+".pmm1")).read_bytes())
    m = int(row["m"])
    require(len(recipes)==4*SIZE and m>=SIZE,"auxiliary capacity")
    left = data[64:64+m*128]
    # No right or reference values cross this pipe.
    result = subprocess.run([HOST],input=pack("<II",m,128)+left,stdout=subprocess.PIPE,check=True)
    other = result.stdout
    require(other==recipes,f"recipe mismatch {row['case']} at "+
            str(next((i for i,(a,b) in enumerate(zip(other,recipes)) if a!=b),None)))
    data.extend(recipes.ljust((4*m+31)&~31,b"\0"))
    pack_into("<I",data,4,len(data))
    pack_into("<I",data,32,len(data)-32)
    pack_into("<I",data,48,len(recipes))
    name = "arbor-"+row["case"]
    path = FIXTURES/(name+".pmm1")
    if not path.exists():
        path.write_bytes(data)
    require(path.read_bytes()==data,"changed input")
    signed = sum(independent.reference(x) for x in independent.read_fixture(row)[0])
    return dict(row,case=name,source=row["case"],recipe_sha=sha256(recipes).hexdigest(),signed=signed)


def main(check=False,saved=False):
    subprocess.run(["go","build","-o",HOST,"./cmd/arborplan"],cwd=independent.ROOT,check=True)
    base = list(read(alt.ROOT/"cases.csv"))
    base.extend(row for m in alt.SIZES for row in fresh(m))
    require(Counter(r["band"] for r in base)==BANDS,"input inventory")
    book = {r["case"]:r for r in read(ROOT/"recipes.csv")} if saved else {}
    rows,plans,records = [],[],[]
    for row in base:
        if saved:
            recipes = bytes.fromhex(book["arbor-"+row["case"]]["hex"])
        else:
            recipes,extra = solve(row)
            plans.extend(extra)
        item = generate(row,recipes)
        rows.append(item)
        records.append(dict(case=item["case"],hex=recipes.hex()))
        print(item["case"],item["recipe_sha"][:10],flush=True)
    output(ROOT/"cases.csv",rows,check)
    output(ROOT/"recipes.csv",records,check)
    if not saved:
        output(ROOT/"plans.csv",plans,check)


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    cli.add_argument("--saved",action="store_true")
    args = cli.parse_args()
    require(not args.saved or args.check,"use saved recipes for validation only")
    main(args.check,args.saved)
