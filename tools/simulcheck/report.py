"""Validate packed products with the two-series rules and report clock discrepancies."""
import argparse
import product_studies
from collections import defaultdict
from pathlib import Path
from statistics import median
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]))
from starbench.study_report import Study, pairs


class Simultaneous(Study):
    def roster(self, cases, phase):
        pairs.require(phase == "product", phase)
        return {(c, int(v["dense"]["n"])): set(v) | {"duplicate"} for c, v in cases.items()}


def clocks(base, seeds):
    """All observations, including those excluded by the stability checks."""
    samples = defaultdict(list)
    for seed in seeds:
        for r in pairs.table(base / "raw" / f"product-{seed}.csv.gz"):
            key = (r["case"], r["m"], r["k"], r["n"], r["method"])
            samples[key].append(tuple(int(r[t + "_ns"]) for t in ("wall", "cpu", "thread")))
    rows = []
    for (case, m, k, n, method), values in sorted(samples.items()):
        pairs.require(len(values) == len(seeds) * 24, (case, method))
        row = dict(case=case, m=m, k=k, n=n, method=method, samples=len(values))
        for j, col in ((1, "process"), (2, "thread")):
            row[col + "_per_wall"] = median(v[j] / v[0] for v in values)
            row[col + "_low"] = sum(100*v[j] < 95*v[0] for v in values)
            row[col + "_high"] = sum(100*v[j] > 105*v[0] for v in values)
        rows.append(row)
    return rows


def main():
    p = argparse.ArgumentParser()
    p.add_argument("--check", action="store_true")
    mode = p.add_mutually_exclusive_group()
    mode.add_argument("--fp-pairs", action="store_true")
    mode.add_argument("--layout", action="store_true")
    mode.add_argument("--vector", action="store_true")
    mode.add_argument("--raw", action="store_true")
    mode.add_argument("--depth", action="store_true")
    mode.add_argument("--overlap", action="store_true")
    mode.add_argument("--post", action="store_true")
    mode.add_argument("--rows", action="store_true")
    mode.add_argument("--triple", action="store_true")
    mode.add_argument("--storage", action="store_true")
    mode.add_argument("--tile", action="store_true")
    mode.add_argument("--calls", action="store_true")
    mode.add_argument("--sequence", action="store_true")
    mode.add_argument("--cross", action="store_true")
    mode.add_argument("--axis", action="store_true")
    mode.add_argument("--columns", action="store_true")
    mode.add_argument("--range", action="store_true")
    mode.add_argument("--long", action="store_true")
    mode.add_argument("--widths", action="store_true")
    mode.add_argument("--strides", action="store_true")
    mode.add_argument("--scatter", action="store_true")
    mode.add_argument("--confirm", action="store_true")
    mode.add_argument("--word", action="store_true")
    mode.add_argument("--parity", action="store_true")
    mode.add_argument("--energy", action="store_true")
    mode.add_argument("--carry", action="store_true")
    mode.add_argument("--chain", action="store_true")
    mode.add_argument("--stripe", action="store_true")
    mode.add_argument("--peak", action="store_true")
    mode.add_argument("--geometry", action="store_true")
    mode.add_argument("--margin", action="store_true")
    mode.add_argument("--lanes", action="store_true")
    mode.add_argument("--quartet", action="store_true")
    mode.add_argument("--envelope", action="store_true")
    mode.add_argument("--bands", action="store_true")
    mode.add_argument("--middle", action="store_true")
    mode.add_argument("--slab", action="store_true")
    mode.add_argument("--scaled", action="store_true")
    mode.add_argument("--nines", action="store_true")
    mode.add_argument("--adjacent", action="store_true")
    mode.add_argument("--fifth", action="store_true")
    mode.add_argument("--duet", action="store_true")
    mode.add_argument("--powers", action="store_true")
    mode.add_argument("--octets", action="store_true")
    mode.add_argument("--ladders", action="store_true")
    mode.add_argument("--twist", action="store_true")
    mode.add_argument("--couple", action="store_true")
    mode.add_argument("--joined", action="store_true")
    mode.add_argument("--room", action="store_true")
    mode.add_argument("--norms", action="store_true")
    mode.add_argument("--waves", action="store_true")
    product_studies.register(mode)
    args = p.parse_args()
    base = pairs.ROOT / "results" / "simulcheck"
    names = ["dense", "pan", "radix", "bits", "blas32"]
    jobs = [("six-96", "96"), ("six-128", "128")]
    group, anchor, seeds = "ternary", "radix", (55301, 55302)
    primary, controls = {"radix", "pan"}, {"bits", "dense", "blas32"}
    if args.product:
        plan = args.product
        base = base / plan.name
        names = ["dense", *plan.controls, *plan.candidates]
        jobs = plan.jobs()
        group = anchor = plan.name
        seeds = (100*plan.series+1, 100*plan.series+2)
        primary, controls = {plan.name}, set(plan.controls)
    elif args.waves:
        base = base / "waves"
        names = ["dense", "plain5", "cols5", "waves", "aligned", "small", "outside", "single", "resident"]
        jobs = [(f"waves-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (1024, 2047, 2560, 3072)]
        group, anchor, seeds = "waves", "waves", (60401, 60402)
        primary, controls = {"waves"}, {"plain5", "cols5"}
    elif args.norms:
        base = base / "norms"
        names = ["dense", "pair", "screen", "twist", "eager", "norms", "rawsum", "five", "each", "wider", "tiles"]
        jobs = [(f"norms-{k}{tag}", "960") for tag in ("", "-a", "-b") for k in (4096, 5376, 8192)]
        group, anchor, seeds = "norms", "norms", (60301, 60302)
        primary, controls = {"norms"}, {"pair", "screen", "twist", "eager"}
    elif args.room:
        base = base / "room"
        names = ["dense", "plain5", "rows5", "cols5", "room", "uniform", "static", "outside", "single"]
        jobs = [(f"room-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (1024, 1536, 1920, 2047)]
        group, anchor, seeds = "room", "room", (60201, 60202)
        primary, controls = {"room"}, {"plain5", "rows5", "cols5"}
    elif args.joined:
        base = base / "joined"
        names = ["dense", "cols", "powers", "duet", "fifth", "ladders", "couple", "extra", "joined", "short", "split", "square"]
        jobs = [(f"joined-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (512, 640, 768, 1024)]
        group, anchor, seeds = "joined", "joined", (60101, 60102)
        primary, controls = {"joined"}, {"cols", "powers", "duet", "fifth", "ladders", "couple", "extra"}
    elif args.couple:
        base = base / "couple"
        names = ["dense", "cols", "powers", "duet", "fifth", "ladders", "couple", "square", "one", "whole", "extra"]
        jobs = [(f"couple-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (384, 512, 640, 768, 1024)]
        group, anchor, seeds = "couple", "couple", (60001, 60002)
        primary, controls = {"couple"}, {"cols", "powers", "duet", "fifth", "ladders"}
    elif args.twist:
        base = base / "twist"
        names = ["dense", "pair", "screen", "twist", "eager", "plain", "tiles", "direct"]
        jobs = [(f"twist-{k}{tag}", "960") for tag in ("", "-a", "-b") for k in (2560, 4096, 5376, 8192)]
        group, anchor, seeds = "twist", "twist", (59901, 59902)
        primary, controls = {"twist"}, {"pair", "screen"}
    elif args.ladders:
        base = base / "ladders"
        names = ["dense", "power", "wide", "cols", "ladders", "one", "full", "loose", "cube"]
        jobs = [(f"ladders-{k}{tag}", "1120") for tag in ("", "-a", "-b") for k in (1536, 2048, 2560, 2895)]
        group, anchor, seeds = "ladders", "ladders", (59801, 59802)
        primary, controls = {"ladders"}, {"power", "wide", "cols"}
    elif args.octets:
        base = base / "octets"
        names = ["dense", "two", "cols", "powers", "shift", "duet", "octets", "full", "integer"]
        jobs = [(f"octets-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (480, 960, 1440, 1920)]
        group, anchor, seeds = "octets", "octets", (59701, 59702)
        primary, controls = {"octets"}, {"two", "cols", "powers", "shift", "duet"}
    elif args.powers:
        base = base / "powers"
        names = ["dense", "cols", "plain5", "rows5", "cols5", "duet", "prepared", "preshift", "preguard", "preduet", "powers", "shift", "guarded"]
        jobs = [(f"powers-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (384, 496, 511, 640)]
        group, anchor, seeds = "powers", "powers", (59601, 59602)
        primary, controls = {"powers"}, {"plain5", "rows5", "cols5", "duet"}
    elif args.duet:
        base = base / "duet"
        names = ["dense", "cols", "plain5", "rows5", "cols5", "fifth", "prepared", "fixed", "fixedcols", "fixedfifth", "prefifth", "duet", "one"]
        jobs = [(f"duet-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "duet", "duet", (59501, 59502)
        primary, controls = {"duet"}, {"plain5", "rows5", "cols5", "fifth"}
    elif args.fifth:
        base = base / "fifth"
        names = ["dense", "cols", "plain5", "rows5", "cols5", "prepared", "fixed", "fixedcols", "fifth", "one"]
        jobs = [(f"fifth-{k}{tag}", "1440") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "fifth", "fifth", (59401, 59402)
        primary, controls = {"fifth"}, {"plain5", "rows5", "cols5"}
    elif args.adjacent:
        base = base / "adjacent"
        names = ["dense", "two", "cols", "stripe", "bands", "middle", "scaled", "adjacent", "one", "binary", "full"]
        jobs = [(f"adjacent-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "adjacent", "adjacent", (59301, 59302)
        primary, controls = {"adjacent"}, {"two", "cols", "stripe", "bands", "middle", "scaled"}
    elif args.nines:
        base = base / "nines"
        names = ["dense", "two", "cols", "stripe", "bands", "scaled", "middle", "eight", "nines", "tight"]
        jobs = [(f"nines-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (432, 864, 1536, 1728)]
        group, anchor, seeds = "nines", "nines", (59201, 59202)
        primary, controls = {"nines"}, {"middle", "eight"}
    elif args.scaled:
        base = base / "scaled"
        names = ["dense", "two", "cols", "stripe", "bands", "middle", "scaled", "normal", "stress", "full"]
        jobs = [(f"scaled-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "scaled", "scaled", (59101, 59102)
        primary, controls = {"scaled"}, {"two", "cols", "stripe", "bands", "middle"}
    elif args.slab:
        base = base / "slab"
        names = ["dense", "two", "cols", "stripe", "middle", "quartet", "slab", "indexed", "compact", "full", "short56", "short48", "short32"]
        jobs = [(f"slab-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "slab", "slab", (59001, 59002)
        primary, controls = {"slab"}, {"two", "cols", "stripe", "middle", "quartet"}
    elif args.middle:
        base = base / "middle"
        names = ["dense", "two", "cols", "stripe", "broad", "bands", "middle", "direct", "one"]
        jobs = [(f"middle-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "middle", "middle", (58901, 58902)
        primary, controls = {"middle"}, {"two", "cols", "stripe", "broad", "bands"}
    elif args.bands:
        base = base / "bands"
        names = ["dense", "two", "cols", "stripe", "lanes", "broad", "bands", "single", "narrow"]
        jobs = [(f"bands-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "bands", "bands", (58801, 58802)
        primary, controls = {"bands"}, {"two", "cols", "stripe", "lanes", "broad"}
    elif args.envelope:
        base = base / "envelope"
        names = ["dense", "two", "cols", "fit", "margin", "alias", "caps", "whole", "envelope", "marks"]
        jobs = [(f"envelope-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (288, 320, 352, 384, 400, 416)]
        group, anchor, seeds = "envelope", "envelope", (58701, 58702)
        primary, controls = {"envelope"}, {"two", "cols", "fit", "margin"}
    elif args.quartet:
        base = base / "quartet"
        names = ["dense", "two", "cols", "stripe", "lanes", "quartet", "simple", "fixed", "stream"]
        jobs = [(f"quartet-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (640, 768, 1024, 1152)]
        group, anchor, seeds = "quartet", "quartet", (58601, 58602)
        primary, controls = {"quartet"}, {"two", "cols", "stripe", "lanes"}
    elif args.lanes:
        base = base / "lanes"
        names = ["dense", "two", "cols", "stripe", "peak", "witness", "solo", "lanes", "broad"]
        jobs = [(f"lanes-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "lanes", "lanes", (58501, 58502)
        primary, controls = {"lanes"}, {"two", "cols", "stripe", "peak"}
    elif args.margin:
        base = base / "margin"
        names = ["dense", "two", "cols", "fit", "stripe", "aligned", "margin", "balance"]
        jobs = [(f"margin-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (288, 320, 352, 384, 400, 416)]
        group, anchor, seeds = "margin", "margin", (58401, 58402)
        primary, controls = {"margin"}, {"two", "cols", "fit", "stripe", "aligned"}
    elif args.geometry:
        base = base / "geometry"
        names = ["dense", "two", "cols", "peak", "retry", "square", "diamond", "octet", "rebuild"]
        jobs = [(f"geometry-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (384, 768, 1536)]
        group, anchor, seeds = "geometry", "diamond", (58301, 58302)
        primary, controls = {"diamond"}, {"two", "cols", "peak", "square"}
    elif args.peak:
        base = base / "peak"
        names = ["dense", "two", "cols", "spare", "stripe", "room", "peak"]
        jobs = [(f"peak-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (512, 768, 1024, 1152)]
        group, anchor, seeds = "peak", "peak", (58201, 58202)
        primary, controls = {"peak"}, {"two", "cols", "spare", "stripe"}
    elif args.stripe:
        base = base / "stripe"
        names = ["dense", "two", "cols", "fit", "spare", "four", "stripe"]
        jobs = [(f"stripe-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (288, 320, 512, 640, 768, 1024)]
        group, anchor, seeds = "stripe", "stripe", (58101, 58102)
        primary, controls = {"stripe"}, {"two", "cols", "fit", "spare"}
    elif args.chain:
        base = base / "chain"
        names = ["dense", "two", "cols", "fixed", "spare", "chain"]
        jobs = [(f"chain-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (384, 1536)]
        group, anchor, seeds = "chain", "chain", (58001, 58002)
        primary, controls = {"chain"}, {"fixed"}
    elif args.carry:
        base = base / "carry"
        names = ["dense", "two", "cols", "fit", "checkrow", "energy", "carry", "spare", "fresh"]
        jobs = [(f"carry-{k}{tag}", "1536") for tag in ("", "-a", "-b") for k in (288, 320, 512, 640, 768, 1024)]
        group, anchor, seeds = "carry", "carry", (57901, 57902)
        primary, controls = {"carry"}, {"two", "cols"}
    elif args.energy:
        base = base / "energy"
        names = ["dense", "two", "cols", "restart", "energy", "checkrow", "rebuild"]
        jobs = []
        for tag in ("", "-a", "-b"):
            jobs.extend((f"energy-{k}{tag}", "384") for k in (512, 768))
            jobs.extend((f"broad-{k}{tag}", "1536") for k in (512, 640, 768, 1024))
        group, anchor, seeds = "energy", "energy", (57801, 57802)
        primary, controls = {"energy"}, {"two", "cols"}
    elif args.parity:
        base = base / "parity"
        names = ["dense", "two", "cols", "three", "restart", "parity", "fit"]
        jobs = []
        for tag in ("", "-a", "-b"):
            jobs.extend((f"parity-{k}{tag}", "384") for k in (224, 288, 320, 352))
            jobs.extend((f"large-{k}{tag}", "1536") for k in (288, 320))
        group, anchor, seeds = "parity", "fit", (57701, 57702)
        primary, controls = {"fit"}, {"two", "cols", "three"}
    elif args.word:
        base = base / "word"
        names = ["dense", "cols", "unit", "full", "guarded", "staged"]
        jobs = [(f"word-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (384, 1024)]
        group, anchor, seeds = "word", "guarded", (57601, 57602)
        primary, controls = {"guarded"}, {"unit"}
    elif args.scatter:
        base = base / "scatter"
        names = ["dense", "three", "wide", "scatter", "levels"]
        jobs = [(f"scatter-{k}{tag}", "384") for tag in ("", "-a", "-b") for k in (192, 216, 220, 224, 228)]
        jobs += [("fresh-224" + tag, "384") for tag in ("", "-a", "-b")]
        group, anchor, seeds = "scatter", "scatter", (57401, 57402)
        primary, controls = {"scatter"}, {"wide"}
    elif args.strides or args.confirm:
        group, seeds = ("confirm", (57501, 57502)) if args.confirm else ("strides", (57301, 57302))
        base = base / group
        names = ["dense", "split", "rows", "cols", "plain5", "rows5", "cols5"]
        jobs = [(f"{group}-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (768, 1001, 1024)]
        anchor = "cols5"
        primary, controls = {"cols5"}, {"plain5"}
    elif args.widths:
        base = base / "widths"
        names = ["dense", "rows", "cols"]
        jobs = [(f"width-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (32, 64, 72, 80, 96, 128, 192)]
        group, anchor, seeds = "widths", "cols", (57201, 57202)
        primary, controls = {"cols"}, {"rows"}
    elif args.long:
        base = base / "long"
        names = ["dense", "power", "wide"]
        jobs = [(s + tag, "256") for tag in ("", "-a", "-b")
                for s in ("uniform-2047", "uniform-2048", "uniform-2895", "rich-2895")]
        jobs.append(("positive-2895", "256"))
        group, anchor, seeds = "long", "wide", (57101, 57102)
        primary, controls = {"wide"}, {"dense"}
    elif args.range:
        base = base / "range"
        names = ["dense", "two", "three", "wide"]
        jobs = [(f"range-{k}{tag}", "384") for tag in ("", "-a", "-b") for k in (160, 176, 192, 208, 224)]
        group, anchor, seeds = "range", "wide", (57001, 57002)
        primary, controls = {"wide"}, {"three"}
    elif args.columns:
        base = base / "columns"
        names = ["dense", "go", "rows", "cols"]
        jobs = [(f"columns-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (128, 256, 512, 1024)]
        group, anchor, seeds = "columns", "dense", (56901, 56902)
        primary, controls = {"rows"}, {"dense"}
    elif args.axis:
        base = base / "axis"
        names = ["dense", "rows", "cols"]
        jobs = [(f"axis-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (192, 64, 191, 127)]
        group, anchor, seeds = "axis", "cols", (56801, 56802)
        primary, controls = {"cols"}, {"rows"}
    elif args.cross:
        base = base / "cross"
        names = ["dense", "apart", "middle", "one", "five"]
        jobs = [(f"cross-{n}{tag}", str(n)) for tag in ("", "-a", "-b") for n in (32, 128, 512, 1024)]
        group, anchor, seeds = "cross", "one", (56701, 56702)
        primary, controls = {"one"}, {"apart"}
    elif args.sequence:
        base = base / "sequence"
        names = ["dense", "go", "two", "three"]
        jobs = [(f"panel-{k}{tag}", "384") for tag in ("","-a","-b") for k in (176,256,272)]
        group, anchor, seeds = "sequence", "three", (56601, 56602)
        primary, controls = {"three"}, {"dense"}
    elif args.calls:
        base = base / "calls"
        names = ["dense", "four", "loop"]
        jobs = [("small","128"), ("dense384","384"), ("dense512","512"),
                ("packed512","512"), ("panel512","512")]
        group, anchor, seeds = "calls", "loop", (56501, 56502)
        primary, controls = {"loop"}, {"dense"}
    elif args.tile:
        base = base / "tile"
        names = ["dense", "tilebase", "two", "tile", "denseRaw", "twoRaw", "tileRaw"]
        jobs = [(f"tile-{n}", str(n)) for n in (256,384,512,1024)]
        jobs += [(f"tile-{n}-{tag}", str(n)) for tag in ("a","b") for n in (512,1024)]
        group, anchor, seeds = "tile", "tile", (56401, 56402)
        primary, controls = {"tile"}, {"dense"}
    elif args.storage:
        base = base / "storage"
        names = ["dense", "five", "four", "panel", "denseRaw", "twoRaw"]
        jobs = [(f"store-{n}", str(n)) for n in (128,256,512,1024)]
        jobs += [(f"store-{n}-{tag}", str(n)) for tag in ("a","b") for n in (128,256,512)]
        group, anchor, seeds = "storage", "five", (56301, 56302)
        primary, controls = {"five"}, {"dense"}
    elif args.triple:
        base = base / "triple"
        names = ["dense", "two", "fixed3", "three"]
        jobs = [(f"panel-{k}", "384") for k in (128,176,192,256,272,288,320)]
        jobs += [(f"panel-{k}-{tag}", "384") for tag in ("a","b") for k in (176,256,272)]
        group, anchor, seeds = "triple", "three", (56201, 56202)
        primary, controls = {"three"}, {"two"}
    elif args.rows:
        base = base / "rows"
        names = ["dense", "two", "denseRaw", "twoRaw"]
        jobs = [(f"square-{n}", str(n)) for n in (96,128,192,256,384,512,768,1024)]
        jobs += [(f"square-{n}-{tag}", str(n)) for tag in ("a","b") for n in (128,256,512)]
        group, anchor, seeds = "rows", "two", (56101, 56102)
        primary, controls = {"two"}, {"dense"}
    elif args.post:
        base = base / "post"
        names = ["dense", "post"]
        depths = ("176", "184", "192", "200", "208", "184-a", "184-b", "192-a", "192-b")
        jobs = [("depth-" + k, "128") for k in depths]
        group, anchor, seeds = "post", "post", (56001, 56002)
        primary, controls = {"post"}, {"dense"}
    elif args.overlap:
        base = base / "overlap"
        names = ["dense", "inplace", "overlap", "limited"]
        jobs = [("depth-" + k, "128") for k in ("160", "168", "176", "184", "192", "176-a", "176-b")]
        group, anchor, seeds = "overlap", "limited", (55901, 55902)
        primary, controls = {"limited"}, {"dense"}
    elif args.depth:
        base = base / "depth"
        names = ["dense", "separate", "inplace"]
        jobs = [("depth-" + k, "128") for k in ("96", "128", "144", "160", "168", "176", "192", "160-a", "160-b")]
        group, anchor, seeds = "depth", "inplace", (55801, 55802)
        primary, controls = {"inplace"}, {"dense"}
    elif args.fp_pairs:
        base = base / "fp"
        names = ["dense", "paired"]
        jobs += [("cap63-128", "128"), ("full-128", "128")]
        group, anchor, seeds = "fp-pairs", "paired", (55401, 55402)
        primary, controls = {"paired"}, {"dense"}
    elif args.layout or args.vector or args.raw:
        checks = (3, 4) if args.raw else (1, 2)
        jobs += [(f"check{j}-{n}", n) for j in checks for n in ("96", "128")]
        jobs += [("carry-128", "128")]
        if args.layout:
            names = ["dense", "paired", "shift", "native"]
            group, anchor, seeds = "layout", "shift", (55501, 55502)
            primary, controls = {"shift"}, {"dense", "paired"}
        elif args.vector:
            names = ["dense", "shift", "native", "shiftfp"]
            group, anchor, seeds = "vector", "shift", (55601, 55602)
            primary, controls = {"shift"}, {"dense"}
        else:
            names = ["dense", "shift", "fixed", "fixedshift"]
            group, anchor, seeds = "inputs", "shift", (55701, 55702)
            primary, controls = {"shift"}, {"dense"}
        base = base / group
    cases = {}
    audit = pairs.table(base / "audit.csv")
    pairs.require(len(audit) == len(jobs) * len(names), "audit size")
    for j, r in enumerate(audit):
        key, side = jobs[j // len(names)]
        name = names[j % len(names)]
        variable_k = args.product or args.depth or args.overlap or args.post or args.triple or args.sequence or args.range or args.long or args.scatter or args.parity or args.energy or args.carry or args.stripe or args.peak or args.margin or args.lanes or args.quartet or args.envelope or args.bands or args.middle or args.slab or args.scaled or args.nines or args.adjacent or args.fifth or args.duet or args.powers or args.octets or args.ladders or args.twist or args.couple or args.joined or args.room or args.norms or args.waves
        depth = key.split("-")[1] if variable_k else side
        if args.nines:
            depth = "512"
        if args.octets:
            depth = "331"
        height = {"packed512": "256", "panel512": "64"}.get(key, side) if args.calls else side
        if args.product and args.product.height:
            height = str(args.product.height)
        if args.cross:
            height = depth = str(max(512, int(side)))
        if args.axis:
            height, depth = {"192": ("64", "512"), "64": ("192", "512"),
                             "191": ("63", "127"), "127": ("63", "2047")}[side]
        if args.widths:
            height, depth = "64", "512"
        if args.word:
            depth = "224" if side == "384" else "1024"
        if args.chain or args.geometry:
            depth = "1024"
        loop_ref = args.product or args.sequence or args.columns or args.range or args.long or args.strides or args.scatter or args.confirm or args.word or args.parity or args.energy or args.carry or args.chain or args.stripe or args.peak or args.geometry or args.margin or args.lanes or args.quartet or args.envelope or args.bands or args.middle or args.slab or args.scaled or args.nines or args.adjacent or args.fifth or args.duet or args.powers or args.octets or args.ladders or args.twist or args.couple or args.joined or args.room or args.norms or args.waves
        repeated = (args.calls and name == "loop") or (loop_ref and name == "dense")
        batch = "true" if repeated or ((args.strides or args.confirm) and name == "split") else "false"
        pairs.require(r == dict(case=key, group=group, m=height, k=depth, n=side,
                                method=name, batch=batch, cap="0"), r)
        cases.setdefault(key, {})[name] = r
    comparisons = {"primary": (primary, controls)}
    if args.product:
        comparisons.update(args.product.comparisons())
    if args.waves:
        for method in ("waves", "aligned", "small", "outside", "single", "resident"):
            for control in ("dense", "plain5", "cols5"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("aligned", "small", "outside", "single", "resident"):
            comparisons[f"waves_{other}"] = ({"waves"}, {other})
        comparisons["resident_single"] = ({"resident"}, {"single"})
        comparisons["cols5_plain5"] = ({"cols5"}, {"plain5"})
    if args.norms:
        for method in ("norms", "rawsum", "five", "each", "wider", "tiles"):
            for control in ("dense", "pair", "screen", "twist", "eager"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("rawsum", "five", "each", "wider", "tiles"):
            comparisons[f"norms_{other}"] = ({"norms"}, {other})
        for method in ("pair", "screen", "twist", "eager"):
            comparisons[f"{method}_dense"] = ({method}, {"dense"})
    if args.room:
        for method in ("room", "uniform", "static", "outside", "single"):
            for control in ("dense", "plain5", "rows5", "cols5"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("uniform", "static", "outside", "single"):
            comparisons[f"room_{other}"] = ({"room"}, {other})
        for method in ("rows5", "cols5"):
            comparisons[f"{method}_plain5"] = ({method}, {"plain5"})
    if args.joined:
        for method in ("joined", "short", "split", "square"):
            for control in ("dense", "cols", "powers", "duet", "fifth", "ladders", "couple", "extra"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("short", "split", "square"):
            comparisons[f"joined_{other}"] = ({"joined"}, {other})
        for method in ("cols", "powers", "duet", "fifth", "ladders", "couple", "extra"):
            comparisons[f"{method}_dense"] = ({method}, {"dense"})
    if args.couple:
        for method in ("couple", "square", "extra"):
            for control in ("dense", "cols", "powers", "duet", "fifth", "ladders"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("square", "one", "whole", "extra"):
            comparisons[f"couple_{other}"] = ({"couple"}, {other})
        for method in ("cols", "powers", "duet", "fifth", "ladders"):
            comparisons[f"{method}_dense"] = ({method}, {"dense"})
    if args.twist:
        for method in ("twist", "eager", "plain", "tiles", "direct"):
            for control in ("dense", "pair", "screen"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("eager", "plain", "tiles", "direct"):
            comparisons[f"twist_{other}"] = ({"twist"}, {other})
        for method in ("pair", "screen"):
            comparisons[f"{method}_dense"] = ({method}, {"dense"})
        comparisons["screen_pair"] = ({"screen"}, {"pair"})
    if args.ladders:
        for method in ("ladders", "cube", "loose"):
            for control in ("power", "wide", "cols", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for other in ("one", "full", "loose", "cube"):
            comparisons[f"ladders_{other}"] = ({"ladders"}, {other})
        for other in ("power", "wide", "cols"):
            comparisons[f"{other}_dense"] = ({other}, {"dense"})
    if args.octets:
        for method in ("octets", "full", "integer"):
            for control in ("two", "cols", "powers", "shift", "duet", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for method in ("powers", "shift", "duet"):
            for control in ("cols", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["octets_full"] = ({"octets"}, {"full"})
        comparisons["octets_integer"] = ({"octets"}, {"integer"})
        comparisons["full_integer"] = ({"full"}, {"integer"})
        comparisons["powers_shift"] = ({"powers"}, {"shift"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.powers:
        for method in ("powers", "shift", "guarded"):
            for control in ("plain5", "rows5", "cols5", "duet", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for method in ("prepared", "preshift", "preguard", "preduet"):
            for control in ("cols", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        for method in ("shift", "guarded"):
            comparisons[f"powers_{method}"] = ({"powers"}, {method})
        for control in ("preshift", "preguard", "preduet", "powers"):
            comparisons[f"prepared_{control}"] = ({"prepared"}, {control})
        comparisons["preshift_preduet"] = ({"preshift"}, {"preduet"})
        comparisons["duet_cols5"] = ({"duet"}, {"cols5"})
        comparisons["duet_plain5"] = ({"duet"}, {"plain5"})
        comparisons["cols5_plain5"] = ({"cols5"}, {"plain5"})
    if args.duet:
        for method in ("duet", "one"):
            for control in ("plain5", "rows5", "cols5", "fifth", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["duet_one"] = ({"duet"}, {"one"})
        comparisons["cols5_plain5"] = ({"cols5"}, {"plain5"})
        comparisons["rows5_plain5"] = ({"rows5"}, {"plain5"})
        comparisons["prepared_dense"] = ({"prepared"}, {"dense"})
        comparisons["prepared_cols"] = ({"prepared"}, {"cols"})
        comparisons["fixed_fixedcols"] = ({"fixed"}, {"fixedcols"})
        comparisons["fixed_duet"] = ({"fixed"}, {"duet"})
        comparisons["prepared_fixed"] = ({"prepared"}, {"fixed"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
        comparisons["prepared_prefifth"] = ({"prepared"}, {"prefifth"})
        comparisons["fixed_fixedfifth"] = ({"fixed"}, {"fixedfifth"})
        comparisons["fifth_cols5"] = ({"fifth"}, {"cols5"})
        comparisons["fifth_plain5"] = ({"fifth"}, {"plain5"})
    if args.fifth:
        for method in ("fifth", "one"):
            for control in ("plain5", "rows5", "cols5", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["fifth_one"] = ({"fifth"}, {"one"})
        comparisons["cols5_plain5"] = ({"cols5"}, {"plain5"})
        comparisons["rows5_plain5"] = ({"rows5"}, {"plain5"})
        comparisons["prepared_dense"] = ({"prepared"}, {"dense"})
        comparisons["prepared_cols"] = ({"prepared"}, {"cols"})
        comparisons["fixed_fixedcols"] = ({"fixed"}, {"fixedcols"})
        comparisons["fixed_fifth"] = ({"fixed"}, {"fifth"})
        comparisons["prepared_fixed"] = ({"prepared"}, {"fixed"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.adjacent:
        for method in ("adjacent", "one", "binary", "full"):
            for control in ("cols", "stripe", "bands", "middle", "scaled", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["adjacent_one"] = ({"adjacent"}, {"one"})
        comparisons["adjacent_binary"] = ({"adjacent"}, {"binary"})
        comparisons["binary_full"] = ({"binary"}, {"full"})
        comparisons["scaled_stripe"] = ({"scaled"}, {"stripe"})
        comparisons["scaled_middle"] = ({"scaled"}, {"middle"})
        comparisons["scaled_bands"] = ({"scaled"}, {"bands"})
        comparisons["scaled_cols"] = ({"scaled"}, {"cols"})
        comparisons["scaled_dense"] = ({"scaled"}, {"dense"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.nines:
        for method in ("middle", "eight", "nines", "tight"):
            for control in ("two", "cols", "stripe", "bands", "scaled", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["nines_middle"] = ({"nines"}, {"middle"})
        comparisons["nines_eight"] = ({"nines"}, {"eight"})
        comparisons["nines_tight"] = ({"nines"}, {"tight"})
        comparisons["tight_eight"] = ({"tight"}, {"eight"})
        comparisons["middle_eight"] = ({"middle"}, {"eight"})
        comparisons["scaled_cols"] = ({"scaled"}, {"cols"})
        comparisons["scaled_dense"] = ({"scaled"}, {"dense"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.scaled:
        for method in ("scaled", "normal", "stress", "full"):
            for control in ("cols", "stripe", "bands", "middle", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["scaled_normal"] = ({"scaled"}, {"normal"})
        comparisons["stress_full"] = ({"stress"}, {"full"})
        comparisons["scaled_stress"] = ({"scaled"}, {"stress"})
        comparisons["middle_cols"] = ({"middle"}, {"cols"})
        comparisons["middle_stripe"] = ({"middle"}, {"stripe"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.slab:
        for method in ("slab", "indexed", "compact", "full", "short56", "short48", "short32"):
            for control in ("cols", "stripe", "middle", "quartet", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
            if method != "slab":
                comparisons[f"{method}_slab"] = ({method}, {"slab"})
        comparisons["short48_short56"] = ({"short48"}, {"short56"})
        comparisons["middle_cols"] = ({"middle"}, {"cols"})
        comparisons["middle_stripe"] = ({"middle"}, {"stripe"})
        comparisons["middle_dense"] = ({"middle"}, {"dense"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.middle:
        for method in ("middle", "direct", "one"):
            for control in ("cols", "stripe", "bands", "broad", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["middle_direct"] = ({"middle"}, {"direct"})
        comparisons["middle_one"] = ({"middle"}, {"one"})
        comparisons["bands_cols"] = ({"bands"}, {"cols"})
        comparisons["bands_stripe"] = ({"bands"}, {"stripe"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.bands:
        for method in ("bands", "single", "narrow"):
            for control in ("cols", "stripe", "lanes", "broad", "dense"):
                comparisons[f"{method}_{control}"] = ({method}, {control})
        comparisons["bands_single"] = ({"bands"}, {"single"})
        comparisons["bands_narrow"] = ({"bands"}, {"narrow"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.envelope:
        for method in ("envelope", "alias", "caps", "whole", "marks"):
            for control in ("cols", "fit", "margin", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["caps_alias"] = ({"caps"}, {"alias"})
        comparisons["whole_caps"] = ({"whole"}, {"caps"})
        comparisons["envelope_caps"] = ({"envelope"}, {"caps"})
        comparisons["envelope_whole"] = ({"envelope"}, {"whole"})
        comparisons["envelope_alias"] = ({"envelope"}, {"alias"})
        comparisons["marks_envelope"] = ({"marks"}, {"envelope"})
        comparisons["marks_whole"] = ({"marks"}, {"whole"})
        comparisons["marks_caps"] = ({"marks"}, {"caps"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.quartet:
        for method in ("quartet", "simple", "stream", "fixed"):
            for control in ("cols", "stripe", "lanes", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["quartet_simple"] = ({"quartet"}, {"simple"})
        comparisons["quartet_fixed"] = ({"quartet"}, {"fixed"})
        comparisons["stream_quartet"] = ({"stream"}, {"quartet"})
        comparisons["lanes_cols"] = ({"lanes"}, {"cols"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.lanes:
        for method in ("lanes", "broad", "witness", "solo"):
            for control in ("cols", "stripe", "peak", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["lanes_broad"] = ({"lanes"}, {"broad"})
        comparisons["lanes_solo"] = ({"lanes"}, {"solo"})
        comparisons["solo_witness"] = ({"solo"}, {"witness"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.margin:
        for method in ("margin", "balance"):
            for control in ("two", "cols", "fit", "stripe", "aligned", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["balance_margin"] = ({"balance"}, {"margin"})
        comparisons["aligned_stripe"] = ({"aligned"}, {"stripe"})
        comparisons["aligned_cols"] = ({"aligned"}, {"cols"})
        comparisons["fit_cols"] = ({"fit"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.geometry:
        for method in ("square", "diamond", "octet"):
            for control in ("two", "cols", "peak", "dense", "retry"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["diamond_square"] = ({"diamond"}, {"square"})
        comparisons["octet_square"] = ({"octet"}, {"square"})
        comparisons["octet_diamond"] = ({"octet"}, {"diamond"})
        comparisons["rebuild_dense"] = ({"rebuild"}, {"dense"})
        comparisons["diamond_rebuild"] = ({"diamond"}, {"rebuild"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.peak:
        for method in ("peak", "room"):
            for control in ("two", "cols", "spare", "stripe", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["peak_room"] = ({"peak"}, {"room"})
        comparisons["spare_cols"] = ({"spare"}, {"cols"})
        comparisons["stripe_cols"] = ({"stripe"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.stripe:
        for method in ("stripe", "four"):
            for control in ("two", "cols", "fit", "spare", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["stripe_four"] = ({"stripe"}, {"four"})
        comparisons["spare_cols"] = ({"spare"}, {"cols"})
        comparisons["fit_cols"] = ({"fit"}, {"cols"})
        comparisons["cols_dense"] = ({"cols"}, {"dense"})
    if args.chain:
        for method in ("chain", "fixed", "spare"):
            for control in ("two", "cols", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        comparisons["chain_spare"] = ({"chain"}, {"spare"})
        comparisons["spare_fixed"] = ({"spare"}, {"fixed"})
    if args.carry:
        for method in ("carry", "fit", "energy", "spare", "fresh"):
            for control in ("two", "cols", "dense"):
                comparisons[method + "_" + control] = ({method}, {control})
        for control in ("fit", "energy", "checkrow", "fresh"):
            comparisons["carry_" + control] = ({"carry"}, {control})
        comparisons["spare_carry"] = ({"spare"}, {"carry"})
    if args.energy:
        for method in ("energy", "checkrow", "rebuild"):
            for control in ("two", "cols", "dense", "restart" if method == "energy" else "energy"):
                comparisons[method + "_" + control] = ({method}, {control})
    if args.parity:
        for control in ("two", "cols", "three", "dense", "restart"):
            comparisons[control] = ({"parity"}, {control})
        for control in ("two", "cols", "three", "dense", "parity"):
            comparisons["fit_" + control] = ({"fit"}, {control})
    if args.word:
        for control in ("full", "dense", "cols"):
            comparisons[control] = ({"guarded"}, {control})
        for control in ("unit", "full", "guarded", "dense", "cols"):
            comparisons["staged_" + control] = ({"staged"}, {control})
    if args.scatter:
        comparisons["dense"] = ({"scatter"}, {"dense"})
        comparisons["previous"] = ({"scatter"}, {"three"})
        comparisons["restore"] = ({"wide"}, {"three"})
        comparisons["levels"] = ({"levels"}, {"scatter"})
        comparisons["levels_dense"] = ({"levels"}, {"dense"})
        comparisons["levels_previous"] = ({"levels"}, {"three"})
    if args.strides or args.confirm:
        comparisons["stored"] = ({"cols5"}, {"rows5"})
        comparisons["storedrows"] = ({"rows5"}, {"plain5"})
        comparisons["dense"] = ({"cols"}, {"dense"})
        comparisons["split"] = ({"cols"}, {"split"})
        comparisons["two"] = ({"split"}, {"dense"})
        comparisons["direction"] = ({"cols"}, {"rows"})
        comparisons["rows"] = ({"rows"}, {"dense"})
    if args.long:
        comparisons["power"] = ({"wide"}, {"power"})
        comparisons["guard"] = ({"power"}, {"dense"})
    if args.range:
        comparisons["dense"] = ({"wide"}, {"dense"})
        comparisons["two"] = ({"wide"}, {"two"})
        comparisons["previous"] = ({"three"}, {"dense"})
    if args.columns:
        comparisons["cols"] = ({"cols"}, {"dense"})
        comparisons["axis"] = ({"cols"}, {"rows"})
        comparisons["go"] = ({"rows"}, {"go"})
        comparisons["call"] = ({"dense"}, {"go"})
    if args.axis or args.widths:
        comparisons["cols"] = ({"cols"}, {"dense"})
        comparisons["rows"] = ({"rows"}, {"dense"})
    if args.cross:
        comparisons["middle"] = ({"one"}, {"middle"})
        comparisons["half"] = ({"middle"}, {"apart"})
        comparisons["stride"] = ({"five"}, {"one"})
        comparisons["apart"] = ({"five"}, {"apart"})
        comparisons["dense"] = ({"five"}, {"dense"})
        comparisons["rows"] = ({"apart"}, {"dense"})
    if args.sequence:
        comparisons["two"] = ({"two"}, {"dense"})
        comparisons["vs_two"] = ({"three"}, {"two"})
        comparisons["call"] = ({"dense"}, {"go"})
    if args.calls:
        comparisons["four"] = ({"four"}, {"dense"})
    if args.tile:
        comparisons["raw"] = ({"tileRaw"}, {"denseRaw"})
        comparisons["same"] = ({"tile"}, {"tilebase"})
        comparisons["original"] = ({"two"}, {"dense"})
        comparisons["originalraw"] = ({"twoRaw"}, {"denseRaw"})
        comparisons["split"] = ({"tile"}, {"two"})
        comparisons["splitraw"] = ({"tileRaw"}, {"twoRaw"})
    if args.storage:
        comparisons["four"] = ({"five"}, {"four"})
        comparisons["panel"] = ({"panel"}, {"five"})
        comparisons["panelbase"] = ({"panel"}, {"dense"})
        comparisons["uncompressed"] = ({"five"}, {"twoRaw"})
        comparisons["raw"] = ({"five"}, {"denseRaw"})
    if args.rows:
        comparisons["raw"] = ({"twoRaw"}, {"denseRaw"})
    if args.triple:
        comparisons["order"] = ({"three"}, {"fixed3"})
        comparisons["dense"] = ({"three"}, {"dense"})
    if args.vector:
        comparisons["float"] = ({"shiftfp"}, {"native"})
    if args.raw:
        comparisons["fixed"] = ({"fixedshift"}, {"fixed"})
    if args.depth:
        comparisons["storage"] = ({"inplace"}, {"separate"})
    if args.overlap:
        comparisons["full"] = ({"overlap"}, {"dense"})
        comparisons["guard"] = ({"limited"}, {"inplace"})
    study = Simultaneous(base, "simul", seeds, anchor, set(names), comparisons, set())
    for name, rows in study.analyze(cases, "product", False):
        pairs.emit(rows, base / f"product_{name}.csv", args.check)
    if args.product or group in {"rows", "triple", "storage", "tile", "calls", "sequence", "cross", "axis", "columns", "range", "long", "widths", "strides", "scatter", "confirm", "word", "parity", "energy", "carry", "chain", "stripe", "peak", "geometry", "margin", "lanes", "quartet", "envelope", "bands", "middle", "slab", "scaled", "nines", "adjacent", "fifth", "duet", "powers", "octets", "ladders", "twist", "couple", "joined", "room", "norms", "waves"}:
        pairs.emit(clocks(base, seeds), base / "product_clocks.csv", args.check)


if __name__ == "__main__":
    main()
