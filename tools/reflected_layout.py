"""Replay a size-153 insertion and verify the original trace from its cache-only delta."""
from argparse import ArgumentParser
from pathlib import Path
from tempfile import TemporaryDirectory
from collections import Counter

from row_reflected_arm import ROOT, NAMES, digest, jobs_for, measure, output, read, require, shape, verify

ORIGINAL = "1cf89b997808403515461a3009a4ad1a7c2b1de08569e9fc449873d415a9d9c5"
CACHE = ("l1_rmiss", "l1_wmiss", "l1_dirty_evictions", "l1_dirty_end", "arena_rmiss", "work_rmiss")
DELTA = ROOT/"arm/before153-delta.csv"


def key(r):
    return r["case"], r["phase"], r["method"]


def offsets(jobs):
    # row_compact_arm.evaluate packs descriptors and payloads after one header.
    out = {}
    pos = 32
    for name, (_, r) in jobs.items():
        out[name] = pos
        pos += int(r["frame_B"])-32
    return out


def check(rows, jobs):
    counts = {key(r): r for r in rows}
    require(len(rows)==len(counts), "duplicate trace")
    verify(jobs, counts)
    return counts


def experiment(replay=False, before=None):
    new = jobs_for(offline=not replay, saved=replay)
    old = {k:v for k,v in new.items() if v[1]["m"]!="153"}
    x, y = offsets(old), offsets(new)
    require(len(old)==60 and min(y[k] for k in new if k not in old)==472736, "insertion")
    require(all(y[k]-x[k]==(67776 if int(v[1]["m"])>153 else 0) for k,v in old.items()), "layout")
    full = check(read(ROOT/"arm/counts.csv"), new)
    if before:
        require(digest(before.read_bytes())==ORIGINAL, "unknown original trace")
        prior = check(read(before), old)
    else:
        patch = {key(r): {h:r[h] for h in CACHE} for r in read(DELTA)}
        prior = check([dict(r, **patch.get(k, {})) for k,r in full.items() if k[0] in old], old)
    with TemporaryDirectory() as d:
        path = Path(d)/"original.csv"
        output(path, prior.values(), False)
        require(digest(path.read_bytes())==ORIGINAL, "original differs from e8e3d5fd")
    fields, delta = Counter(), []
    for k,r in prior.items():
        changed = {h for h in r if r[h]!=full[k][h]}
        if not changed:
            continue
        require(changed.issubset(CACHE) and x[k[0]]!=y[k[0]], "unexpected change "+str(k))
        fields.update(changed)
        delta.append({h:r[h] for h in ("case","phase","method",*CACHE)})
    output(DELTA, delta, not before)
    print(len(prior), "shared rows,", len(delta), "changed,", sum(fields.values()), "fields", sorted(fields.items()))
    if replay:
        for jobs,expected in ((old,prior),(new,full)):
            rows,_,_ = measure(jobs, methods=NAMES, replay=False, experiment="reflected", roster=NAMES, layout=shape)
            verify(jobs,rows)
            require({k:{h:str(v) for h,v in r.items()} for k,r in rows.items()}==expected, "replay mismatch")
            print(len(rows), "trace rows matched in both orders", flush=True)


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--replay", action="store_true", help="also measure both layouts again under QEMU")
    p.add_argument("--before", type=Path, help="regenerate the delta using the frozen 60-input CSV")
    a = p.parse_args()
    experiment(a.replay, a.before)
