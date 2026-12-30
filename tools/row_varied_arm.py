"""Test every public 128-column panel at its original row count using compact IDs."""
from array import array
from random import Random

from armprobe.report import require
from row_compact import read
from row_match import FIXTURES
from row_order import output
import row_corpus128_arm as corpus
import row_jump_arm as jump
import row_peel_arm as peel
import row_regscan_arm as scan
import row_relay_arm as relay
import row_shade_arm as shade
import row_shade_inputs as screen


ROOT = shade.ROOT.parent/"varied"
NAMES = tuple("direct-or-csr word-rot track word wide keep profit rank top1 top2 top3 top4 raw2 cycle rank-cycle twice limit3 limit4 copy2".split())
ORDERED = NAMES[6:]
IMAGES = {f"varied-{name}-{j}": name for name in screen.SOURCES for j in range(7)}
SMOKE = {"corpus-uci-tic", "corpus-uci-balance", "corpus-mnist-2", "corpus-mnist-6",
         "varied-fashion-2", "varied-fashion-6", "varied-kmnist-0", "varied-kmnist-3"}


def band(c):
    return c.split("-")[1]


def inputs(args):
    if args.offline or args.saved:
        for r in read(ROOT/"cases.csv"):
            yield r, None
        return
    for r in read(corpus.ROOT/"cases.csv"):
        c = r["case"]
        if not args.smoke or c in SMOKE:
            frame = (FIXTURES/(c+".pmm1")).read_bytes()
            case = dict({k: r[k] for k in jump.KEYS}, band=band(c))
            yield case, peel.sf.raw_words(case, frame)
    rng = Random(2026122821)
    rhs = array("b", [-128, 127]+[rng.randrange(-128, 128) for _ in range(510)])
    for name, j, left in screen.tiles():
        c = f"varied-{name}-{j}"
        if args.smoke and c not in SMOKE:
            continue
        frame = bytes(corpus.ref.binary_frame(10000, left, rhs))
        path = FIXTURES/(c+".pmm1")
        if not path.exists():
            path.write_bytes(frame)
        require(path.read_bytes() == frame, "image panel "+c)
        r = corpus.trio.measure_case(c, name, frame, 10000, 128)
        case = dict({k: r[k] for k in jump.KEYS}, band=name)
        yield case, peel.sf.raw_words(case, frame)


def prepare(r, words, frozen, prior, assignments):
    c, m = r["case"], int(r["m"])
    plan, short = peel.prepare(r, "prefix16", words, frozen)
    tasks = {"word-rot": scan.fixed(r, "word-rot"), "track": dict(short, method="track")}
    base = short["left_B"]
    size = base+(m*short["groups"]-base)%4
    tasks["word"] = dict(short, method="word", left_B=size)
    tasks["wide"] = dict(short, method="wide", left_B=size+(2*m if short["groups"] == 10 else 0))
    for t in tasks.values():
        t.update(positive=0, negative=0)
    if words is not None:
        tables = relay.classify(words, plan)
    for mode in ("keep", "profit"):
        a = (prior[c, mode] if words is None else relay.assign(c, words, *tables, mode))
        assignments.append(a)
        tasks[mode] = relay.work(r, plan, a)
    return plan, tasks, a


def emit(args, root, jobs, plans, assignments, spans):
    if not args.smoke:
        for file, rows in (("cases", (r for _, r, _ in jobs.values())), ("plans", plans), ("assign", assignments),
                           ("spans", spans), ("arm/work", (p for _, _, w in jobs.values() for p in w.values()))):
            output(root/(file+".csv"), rows, args.check)
    return jobs


def jobs_for(args):
    frozen, prior = {}, {}
    if args.offline or args.saved:
        frozen = {(p["case"], p["method"]): p for p in read(ROOT/"plans.csv")}
        prior = {(p["case"], p["method"]): p for p in read(ROOT/"assign.csv")}
    screened = {(r["source"], int(r["tile"])): r for r in read(screen.DEST) if r["m"] == "10000"}
    jobs, plans, assignments, spans = {}, [], [], []
    for r, words in inputs(args):
        c, m = r["case"], int(r["m"])
        require(r["band"] == band(c), "group "+c)
        plan, tasks, a = prepare(r, words, frozen, prior, assignments)
        plans.append(plan)
        profit = tasks["profit"]
        if c in IMAGES:
            tile = screened[IMAGES[c], int(c.split("-")[2])]
            require(m == 10000 and int(tile["hosts"]) == profit["groups"] and
                    plan["sizes"] == tile["sizes"] and int(tile["drop"]) == int(a["drop"]), "tile drift")
        d = int(a["drop"])
        end = profit["words"]-(int(plan["sizes"].split()[d]) if d >= 0 else 0)
        spans.append(dict(case=c, groups=profit["groups"], span_B=8*end, pitch=profit["pitch"],
                          limit3=int(end > 1536), limit4=int(end > 2048)))
        tasks.update({label: dict(profit, method=label) for label in ORDERED[1:]})
        jobs[c] = None, r, tasks
        print(c, profit["groups"], "tables", flush=True)
    expected = SMOKE if args.smoke else set(corpus.ROSTER) | set(IMAGES)
    require(set(jobs) == expected and len(plans) == len(expected), "public roster")
    return emit(args, ROOT, jobs, plans, assignments, spans)


if __name__ == "__main__":
    opts = peel.options(__doc__, "varied", NAMES)
    shade.test(opts, "varied", ROOT, jobs_for(opts), NAMES, ORDERED)
