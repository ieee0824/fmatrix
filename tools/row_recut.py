"""A second, bitset-based planner checks the substitution lengths and admission."""
from argparse import ArgumentParser
from collections import Counter
from struct import unpack_from

from armprobe.report import require
from exploration.rivals.seventeenth.codec import check_cut_pairs as oracle
import factor_inputs
import row_coltree
import row_compact
import row_match
from row_order import output
import row_recovery
import row_states

ROOT = row_coltree.ROOT.parent/"recut"
NAMES = ("dense", "ones-or-csr", "direct", "panel-byte", "lut4", "lut8", "unit-many", "unit-two",
         "raw", "once", "many", "low3", "page", "go2", "pair2", "pair3")
PAIRS = [(a, b) for i, a in enumerate(NAMES) for b in NAMES[:i]]
PRIMARY = """unit-two/unit-many raw/panel-byte once/raw many/once many/raw many/unit-many low3/many
page/many page/panel-byte pair2/page pair2/go2 pair2/raw pair2/many pair2/unit-two pair3/pair2
pair3/page pair3/unit-two pair3/many pair3/raw""" + " " + " ".join(
    f"{a}/{b}" for a in ("many", "pair2", "pair3", "unit-two")
    for b in NAMES[:6])
FIXED = {"go2": 2, "pair2": 2, "pair3": 3, "unit-two": 2}


def corpus(write=False):
    # Use the original dimensions (28, 120, 128). The older padded
    # 512-row subset remains an independent exact-payload cross-check.
    refs = row_states.archive(write)
    synthetic = [r for r in row_coltree.archive().values() if int(r["m"]) == 4099]
    if write:
        for r in synthetic:
            path = row_match.FIXTURES/(r["case"]+".pmm1")
            if not path.exists():
                buf = row_coltree.fixture(r["case"], 4099, r["suite"], int(r["seed"]))[0]
                path.write_bytes(buf)
    for r in [*refs.values(), *synthetic]:
        public = int(r["m"]) != 4099
        degree = int(r["nnz"])//int(r["m"]) if public else int(r["degree"])
        meta = {k: r[k] for k in ("case", "suite", "m", "k", "n", "nnz", "panels", "slots", "inputs", "answer")}
        meta.update(group="public" if public else "synthetic", degree=str(degree),
                    minimum=str(degree) if public else r["minimum"])
        if write:
            factor_inputs.check((row_match.FIXTURES/(r["case"]+".pmm1")).read_bytes(), meta)
        yield meta


def column_tree(raw, m, k):
    # Rebuild the Prim tree from arbitrary-size Python bit vectors.
    require(unpack_from("<3I", raw, 36) == (m, k, 4), "wire shape")
    a = raw[64:64+m*k]
    cols = [int.from_bytes(a[j::k], "little") for j in range(k)]
    live = {i: (m+1, 0, 0) for i in range(1, k)}
    tree = [(0, 0, 0)]
    while live:
        u, _, flip = tree[-1]
        for v in live:
            mismatch = (cols[u] ^ cols[v]).bit_count()
            cost = min(mismatch, m-mismatch)
            if cost < live[v][0]:
                live[v] = (cost, len(tree)-1, flip ^ int(2*mismatch > m))
        v = min(live, key=lambda x: (live[x][0], x))
        _, parent, sign = live.pop(v)
        tree.append((v, parent, sign))
    return tree


def encode(raw, m, k):
    a = raw[64:64+m*k]
    tree = column_tree(raw, m, k)
    signed, units = [], []
    for i in range(m):
        row = a[i*k:(i+1)*k]
        y = [row[c] ^ q for c, _, q in tree]
        ids = tuple(j + 128*y[p] for j, (_, p, _) in enumerate(tree) if y[j] != y[p])
        signed.append((y[0], ids))
        units.append((0, tuple(j+1+(j == 127) for j, x in enumerate(row) if x)))
    return signed, units


def profile(meta):
    m, k = int(meta["m"]), int(meta["k"])
    signed, units = encode((row_match.FIXTURES/(meta["case"]+".pmm1")).read_bytes(), m, k)
    length = lambda xs: sum(len(x) for _, x in xs)
    base = length(signed)
    require(length(units) == int(meta["nnz"]), "number of ones")
    r = dict(meta, cuts=base, peak=max(len(x) for _, x in signed))
    memo = {}
    for method in NAMES[6:]:
        unit = method.startswith("unit-")
        keys = units if unit else signed
        width = FIXED.get(method, 0)
        mode = {"go2": "pair2", "page": "many"}.get(method, method)
        if mode not in memo:
            if length(keys) > (63 if unit else 15)*m or any(len(x)>127 for _, x in keys):
                memo[mode] = None
            else:
                _, _, script, rows = oracle.plan(keys, recursive=method!="once", floor=3 if method=="low3" else None,
                                                 limit=0 if method=="raw" else None, width=width)
                memo[mode] = (script, rows) if not width or max(map(len, rows)) <= width else None
        rules = -1
        terms = reads = blocks = 0
        left = 1 + m*((k+7)//8)
        if memo[mode] is not None:
            script, rows = memo[mode]
            rules = len(script)
            terms = sum(map(len, rows))
            reads = width*m if width else terms
            if method == "page":
                blocks = sum(len({(keys[j][0], len(rows[j])) for j in range(i, min(i+256, m))})
                             for i in range(0, m, 256))
            left = 2 + (0 if unit else 2*k) + bool(width) + 3*rules + reads + (0 if width else m) + 2*blocks
            require(not width or 0 <= terms <= reads, "fixed capacity")
        r.update({method+"_"+name: x for name, x in dict(rules=rules, terms=terms, reads=reads, left=left).items()})
    return r


def archive(write=False):
    data = row_compact.read(ROOT/"profiles.csv")
    require(len(data)==60 and len({r["inputs"] for r in data})==60, "recut roster")
    for r, source in zip(data, corpus(write), strict=True):
        require(all(r[k]==v for k, v in source.items()), "changed source")
    return {r["case"]:r for r in data}


def costs(r):
    m,k,z,lo,hi,g,s = (int(r[x]) for x in ("m","k","nnz","minimum","degree","panels","slots"))
    sparse = (2*z+4*m,0)
    direct = (1+hi*m,1032 if hi else 0) if k==128 and hi<=5 else (z,0) if lo==hi else sparse
    stride = (k+15)&~15
    bits = m*((k+7)//8)
    out = {"dense": (m*stride,4*stride), "ones-or-csr": sparse, "direct": direct,
           "panel-byte": (2*g+32*((m+31)//32)*s,64*g),
           "lut4": (bits,128*((k+3)//4)), "lut8": (bits,2048*((k+7)//8))}
    for method in NAMES[6:]:
        work = out["lut8"][1] if int(r[method+"_rules"]) < 0 else 2064
        out[method] = int(r[method+"_left"]), work
    return out


def cap(method,r):
    name = method.removeprefix("setup-")
    m,k = int(r["m"]),int(r["k"])
    if name == "dense" and k % 16 == 0:
        return 2048
    estimate = 8*m*k+(64<<10) if name in NAMES[:4] else m*128+((128 if name in NAMES[4:6] else 640)<<10)
    return max(1,min(2048,(24<<20)//estimate))


def check_plans(refs,actual,setup=False):
    require(refs.keys()==actual.keys() and len(actual)==60,"recut plans")
    for name,r in refs.items():
        expected = costs(r)
        if setup:
            expected = {"setup-"+k:v for k,v in expected.items()}
        require(actual[name]==expected,f"{name}: {actual[name]} != {expected}")


class Pack:
    NAMES=tuple("setup-"+m for m in NAMES)
    PAIRS=[("setup-"+a,"setup-"+b) for a,b in PAIRS]

    @staticmethod
    def check_plans(refs,actual):
        check_plans(refs,actual,True)


if __name__=="__main__":
    ap=ArgumentParser(description=__doc__)
    ap.add_argument("--prepare",action="store_true")
    ap.add_argument("--check",action="store_true")
    a=ap.parse_args()
    if a.prepare:
        data=[profile(r) for r in corpus(True)]
        output(ROOT/"profiles.csv",data,a.check)
        require(len(archive())==60,"roster")
        for name in NAMES[6:]:
            print(name,Counter(r["group"] for r in data if r[name+"_rules"]>=0))
    else:
        output(ROOT/"recovery.csv",row_recovery.recovery("row-recut","row-recut-pack",archive(),PAIRS),a.check)
