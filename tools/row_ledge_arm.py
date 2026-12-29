"""Sweep the span of the active dictionaries without changing the compact reader."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
import row_corpus128_arm as corpus
import row_jump_arm as jump
import row_peel_arm as peel
import row_shade_arm as shade
import row_varied_arm as varied


ROOT = varied.ROOT.parent/"ledge"
NAMES = tuple("direct-or-csr word-rot track word wide keep profit rank top1 top2 top3 top4 raw2 cycle gt8 gt10 gt12 gt14 gt16 copy2".split())
ORDERED = NAMES[6:]
IMAGES = {f"ledge-{ds}-{width}": (ds, width) for ds in ("mnist", "fashion", "kmnist")
          for width in range(48, 129, 8)}
KINDS = ("clash", "inverse", "uniform")
SYNTH = {f"ledge-{kind}-{g}": (kind, g) for kind in KINDS for g in range(4, 10)}
SMOKE = {"ledge-mnist-48", "ledge-fashion-80", "ledge-kmnist-128", "ledge-inverse-6",
         "ledge-uniform-8", "ledge-clash-9"}
LIMITS = (8, 10, 12, 14, 16)


def band(c):
    return (IMAGES | SYNTH)[c][0]


def artificial(kind, g, rhs):
    m = 4096
    rng = Random(202612297800+11*KINDS.index(kind)+g)
    cols = [bytes(m) for _ in range(16)]
    for j in range(g):
        v = list(range(256))+[j & 1]
        first = 224 if kind == "inverse" and j >= (g+1)//2 else 0
        for _ in range(m-257):
            cold = rng.randrange(16)
            k = rng.randrange(256)
            v.append(k if kind == "uniform" or cold == 0 else first+k%4)
        cols[j+2] = bytes(x ^ (27*j+1) for x in v)
    cols[g+2] = bytes(int(i < 31) for i in range(m))
    return bytes(corpus.trio.frame_for(cols, rhs))


def fixtures(args):
    rng = Random(2026122978)
    rhs = array("b", [-128, 127]+[rng.randrange(-128, 128) for _ in range(510)])
    saved = {r["case"]: r for r in read(varied.ROOT/"cases.csv")}
    for c, (ds, width) in IMAGES.items():
        if args.smoke and c not in SMOKE:
            continue
        src = ("corpus-" if ds == "mnist" else "varied-")+ds+"-3"
        data = (FIXTURES/(src+".pmm1")).read_bytes()
        peel.sf.raw_words(saved[src], data)
        left = b"".join(data[i:i+width].ljust(128, b"\0") for i in range(64, 64+1280000, 128))
        require(len(left) == 1280000, "tile size "+c)
        yield c, 10000, bytes(corpus.ref.binary_frame(10000, left, rhs))
    for c, (kind, g) in SYNTH.items():
        if not args.smoke or c in SMOKE:
            yield c, 4096, artificial(kind, g, rhs)


def inputs(args):
    if args.offline or args.saved:
        for r in read(ROOT/"cases.csv"):
            yield r, None
        return
    for c, m, data in fixtures(args):
        path = FIXTURES/(c+".pmm1")
        if not path.exists():
            path.write_bytes(data)
        require(path.read_bytes() == data, "changed fixture "+c)
        t = corpus.trio.measure_case(c, band(c), data, m, 128)
        r = dict({k: t[k] for k in jump.KEYS}, band=band(c))
        yield r, peel.sf.raw_words(r, data)


def jobs_for(args):
    frozen, prior = {}, {}
    if args.offline or args.saved:
        frozen = {(p["case"], p["method"]): p for p in read(ROOT/"plans.csv")}
        prior = {(p["case"], p["method"]): p for p in read(ROOT/"assign.csv")}
    jobs, plans, assignments, spans = {}, [], [], []
    for r, words in inputs(args):
        c, m = r["case"], int(r["m"])
        require(r["band"] == band(c), "band "+c)
        plan, tasks, a = varied.prepare(r, words, frozen, prior, assignments)
        plans.append(plan)
        profit, d = tasks["profit"], int(a["drop"])
        sizes = list(map(int, plan["sizes"].split()))
        size = 8*(profit["words"]-(sizes[d] if d >= 0 else 0))
        if c in SYNTH:
            g = SYNTH[c][1]
            require(m == 4096 and sizes == [256]*g+[2] and d == g and
                    int(a["events"]) == 31 and size == 2048*g, "controlled shape "+c)
        else:
            require(m == 10000, "height "+c)
        cuts = {"gt"+str(k): int(size > k*1024) for k in LIMITS}
        spans.append(dict(case=c, groups=profit["groups"], span_B=size, pitch=profit["pitch"], **cuts))
        tasks.update({label: dict(profit, method=label) for label in ORDERED[1:]})
        jobs[c] = None, r, tasks
        print(c, profit["groups"], "tables", size, "bytes", flush=True)
    expected = SMOKE if args.smoke else set(SYNTH) | set(IMAGES)
    require(set(jobs) == expected and len(plans) == len(expected), "width roster")
    return varied.emit(args, ROOT, jobs, plans, assignments, spans)


if __name__ == "__main__":
    opts = peel.options(__doc__, "ledge", NAMES)
    shade.test(opts, "ledge", ROOT, jobs_for(opts), NAMES, ORDERED)
