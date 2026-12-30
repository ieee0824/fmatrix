"""Count logical row visits and key rebuilds independently of ARM costs.

Each comparison holds the number of input rows and the final byte codes
fixed. The dictionary implementation uses Python keys, not the Go hash.
"""
from argparse import ArgumentParser
from collections import Counter
from functools import reduce
from operator import or_

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
from row_shorten_arm import ROOT
from row_suffixes_arm import raw_words

FIELDS = ("initial windows retry_rows bit_rows undo_rows collisions read_rows rebuild_keys "
          "remap_rows rejected later shorter lost_at_zero").split()


def label(keys):
    ids = {}
    return [ids.setdefault(k,len(ids)) for k in keys]


def rollback(old,letters,keep,width,stats):
    # The first pass has the same 16 probes as the flat control.
    cells = [None]*1024
    children = {}
    for i,(p,b) in enumerate(zip(old,letters,strict=True)):
        key = p*256+b
        pos = ((key*0x9e3779b9)&0xffffffff)>>22
        for _ in range(16):
            if cells[pos] is None or cells[pos]==key:
                cells[pos] = key
                break
            pos = (pos+1)&1023
        else:
            stats["collisions"] += 1
            break
        children.setdefault(key,len(children))
        if len(children)>256:
            break
    else:
        stats["retry_rows"] += len(old)
        return width,[children[p*256+b] for p,b in zip(old,letters,strict=True)]
    stats["retry_rows"] += i+1
    stats["undo_rows"] += i
    for j in range(width):
        if not keep>>j&1:
            continue
        ids = {}
        new = []
        for i,(p,b) in enumerate(zip(old,letters,strict=True)):
            v = ids.setdefault(2*p+((b>>j)&1),len(ids))
            if v==256:
                stats["bit_rows"] += i+1
                stats["undo_rows"] += i
                return j,old
            new.append(v)
        stats["bit_rows"] += len(old)
        old = new
    return width,old


def contract(old,letters,keep,width,stats):
    parents = len(set(old))
    assigned = []
    trie = {}
    seen = set()
    changes = []
    for i,(p,b) in enumerate(zip(old,letters,strict=True)):
        seen.add(p)
        while (p,b&keep) not in trie and len(trie)+parents-len(seen)==256:
            width = keep.bit_length()-1
            keep &= (1<<width)-1
            dest = {}
            renames = []
            for parent,v in trie:
                renames.append(dest.setdefault((parent,v&keep),len(dest)))
            changes.append((i,renames))
            stats["rebuild_keys"] += len(trie)
            trie = dest
        assigned.append(trie.setdefault((p,b&keep),len(trie)))
    stats["read_rows"] += len(old)
    if changes:
        stats["rejected"] += 1
        stats["later"] += changes[-1][0]!=changes[0][0]
        stats["shorter"] += len(changes)
        stats["remap_rows"] += changes[-1][0]
        stats["lost_at_zero"] += width==0
    # Intentionally apply each map separately as a specification.
    for end,mp in changes:
        assigned[:end] = [mp[c] for c in assigned[:end]]
    return width,assigned


def trial(plan,rows):
    stats = Counter()
    mask = reduce(or_,rows)
    extend = plan["method"]=="peel16"
    cores = [int(x,16) for x in plan["cores"].split()]
    sizes = [int(x) for x in plan["sizes"].split()]
    supports = [int(x,16) for x in plan["supports"].split()]
    for core,size,support in zip(cores,sizes,supports,strict=True):
        ids = [0]*len(rows)
        d = 0
        while d<128:
            j = (16+d)%128
            if not mask>>j&1:
                d += 1
                continue
            parents = max(ids)+1
            if parents==256:
                # The prefix version collects all later constant bits in
                # a single representative pass. Exclude this and all ANDs.
                break
            width = min(128-d,8)
            keep = ((mask|(mask<<128))>>j)&((1<<width)-1)
            b = [((x|(x<<128))>>j)&keep for x in rows]
            if parents==1:
                ids = label(b)
                stats["initial"] += len(rows)
                d += width
                continue
            stats["windows"] += 1
            old_d,old_ids = rollback(ids,b,keep,width,stats)
            new_d,ids = contract(ids,b,keep,width,stats)
            require(old_d==new_d and old_ids==ids,"split")
            d += new_d
            if new_d<width:
                break
        require(ids==label(x&core for x in rows) and max(ids)+1==size,"labels")
        terms = [mask]*size
        for v,x in zip(ids,rows,strict=True):
            terms[v] &= x if extend else x&core
        require(reduce(or_,terms)==support,"support")
        if extend:
            rows = [x^terms[v] for x,v in zip(rows,ids,strict=True)]
            mask = reduce(or_,rows)
        else:
            mask &= ~core
    require(mask==0,"remaining columns")
    return dict(case=plan["case"],method=plan["method"],**{k:stats[k] for k in FIELDS})


def main(check):
    plans = {(p["case"],p["method"]):p for p in read(ROOT/"plans.csv")}
    result = []
    for r in read(ROOT/"cases.csv"):
        name = r["case"]
        words = raw_words(r,(FIXTURES/(name+".pmm1")).read_bytes())
        for method in ("peel16","prefix16"):
            result.append(trial(plans[name,method],words))
    require(len(result)==132,"plan count")
    output(ROOT/"refinements.csv",result,check)
    for method in ("peel16","prefix16"):
        public = [v for v in result if v["method"]==method and v["case"].startswith("corpus-")]
        print(method,{k:sum(v[k] for v in public) for k in FIELDS})


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("--check",action="store_true")
    main(cli.parse_args().check)
