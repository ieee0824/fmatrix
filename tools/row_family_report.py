"""Break down paired runs without reranking cases or counting fallback as a separate input."""
from argparse import ArgumentParser
from collections import Counter, defaultdict
from decimal import Decimal
from statistics import median

from armprobe.report import require
from row_compact import read
from row_order import output
from row_emit_stability import describe as stability
import row_mobility
import row_spans
import row_states
import row_lineage
import row_joint
import row_code16
import row_suffix
import row_blockfix
import row_coltree
import row_recut
import row_livecut
import row_cartesian
import row_colex
import row_mirror
import row_shelf
import row_overlay
import row_translate
import row_priced
import row_fence
import row_paint
import row_routes
import row_partial
import row_digits
import row_axis
import row_radix
import row_inside
import row_biaxis
import row_tail
import row_ragged
import scan_common

STUDIES = {
    "translate": (row_translate, row_translate.PRIMARY),
    "priced": (row_priced, row_priced.PRIMARY),
    "fence": (row_fence, row_fence.PRIMARY),
    "paint": (row_paint, row_paint.PRIMARY),
    "routes": (row_routes, row_routes.PRIMARY),
    "partial": (row_partial, row_partial.PRIMARY),
    "colex": (row_colex, row_colex.PRIMARY),
    "mirror": (row_mirror, row_mirror.PRIMARY),
    "shelf": (row_shelf, row_shelf.PRIMARY),
    "overlay": (row_overlay, row_overlay.PRIMARY),
    "ragged": (row_ragged, row_ragged.PRIMARY),
    "tail": (row_tail, row_tail.PRIMARY),
    "biaxis": (row_biaxis, row_biaxis.PRIMARY),
    "inside": (row_inside, row_inside.PRIMARY),
    "radix": (row_radix, row_radix.PRIMARY),
    "axis": (row_axis, row_axis.PRIMARY),
    "digits": (row_digits, row_digits.PRIMARY),
    "cartesian": (row_cartesian, row_cartesian.PRIMARY),
    "livecut": (row_livecut, " ".join(row_livecut.PRIMARY)),
    "recut": (row_recut, row_recut.PRIMARY),
    "coltree": (row_coltree, row_coltree.PRIMARY),
    "blockfix": (row_blockfix, row_blockfix.PRIMARY),
    "suffix": (row_suffix, row_suffix.PRIMARY),
    "code16": (row_code16, row_code16.PRIMARY),
    "mobility": (row_mobility, """transfer/nomove trimmed/transfer trimmed/grouped grouped/observed
        trimmed/vecbits trimmed/degree3 trimmed/degree4 observed/degree3 trimmed/dense
        grouped/degree3 grouped/degree4 grouped/degree5 trimmed/slimdense"""),
    "spans": (row_spans, """orbit/ordorbit orbit/transfer runs/ordruns runs/transfer orbit/runs
        seenruns/observed groupruns/grouped trimruns/trimmed orbit/degree3 orbit/degree4
        orbit/degree5 orbit/vecbits orbit/slimdense orbit/trimmed orbit/grouped orbit/dense"""),
    "joint": (row_joint, """joint/separate holes/twobias holes/joint twobias/separate holes/natural
        ring/holes scalar/holes full/holes limited/holes joint/direct16 holes/direct16 ring/direct16
        holes/quota5 holes/quota6 holes/local6 holes/circle holes/match-one holes/dense
        joint/natural separate/natural ring/circle ring/match-one"""),
    "lineage": (row_lineage, """short3/go3 go3/sparse3 short3/sparse3 short3/three prefix3/sparse3
        parents3/prefix3 sweeps3/parents3 sweeps3/prefix3 small3/prefix3 small3/sparse3
        smallfew/sparsefew shortfew/few bytesmall/bytes3 fastfew/bytesfew fastfew/panel-byte
        bytesmall/panel-four fastfew/dense small3/three shortfew/sparsefew fastfew/bytes3
        bytes3/panel-byte bytes3/sparse3 sparse3/three prune3/sweeps3 tight3/small3
        tight3/prefix3 tight3/sparse3 tightfew/smallfew bytetight/bytes3 bytetight/bytesmall
        bytetight/panel-byte tightfew/sparsefew"""),
    "states": (row_states, """sparse3/three sparse3/panel-four sparse3/panel-byte sparse3/dense
        sparse3/direct8 sparse3/ones-or-csr sparse3/csr sparse3/naturalappend three/natural3
        sparsefew/few sparsefew/sparse3 bytes3/sparse3 bytes3/panel-byte bytes3/dense bytesfew/sparsefew
        few/three few/panel-four three/panel-four"""),
}


def strata(key, r):
    yield "all", "all"
    yield "rows", r["m"]
    if key=="paint":
        yield "family", r["suite"]
        yield "source", r["source"]
        yield "rows", r["m"]
        yield "full-set", "yes" if int(r["distinct"])==3840 else "no"
        yield "order", r["layout"]
        yield "colors", "none" if not int(r["colored"]) else "all" if r["colored"]==r["m"] else "some"
        return
    if key=="partial":
        yield "roster", r["suite"]
        yield "source", r["source"]
        yield "order", r["layout"]
        yield "members", "bank" if r["suite"]!="scale" else "new"
        yield "size", "small" if int(r["m"])<1024 else "medium" if int(r["m"])<8192 else "large"
        return
    if key in ("translate","priced","fence","routes"):
        if key=="routes":
            for d in ("fence","front4","carry","both"):
                yield d+"-path", r[d]["path"]
            yield "bank", "old92" if r["suite"] != "route" else "extra"
        if key=="fence":
            yield "route", r["fence"]["path"]
        yield "roster", r["suite"]
        yield "dataset", r["source"]
        if r["suite"]=="public":
            yield "public-order", r["layout"]
            yield "public-unaltered", "yes" if r["layout"]=="original" else "no"
        yield "weight", "regular" if r["minimum"]==r["degree"] else "variable"
        return
    if key in ("colex","mirror","shelf","overlay"):
        yield "columns", r["k"]
        yield "degree", r["degree"]
        yield "targets", "arm-and-host" if int(r["m"]) <= 16384 else "host-only"
        return
    if key == "ragged":
        yield "crop", r["suite"]
        yield "dataset", r["source"]
        yield "prime", r["prime"]
        yield "source", "synthetic" if r["source"] in ("functions", "iid") else "public"
        for method in row_ragged.MODES:
            b = int(r[method+"_span"])
            yield method+"-route", "fallback" if not b else ("tail" if int(r["m"])%b else "complete")
        return
    if key == "tail":
        yield "crop", r["suite"]
        yield "dataset", r["source"]
        yield "prime", r["prime"]
        yield "source", "synthetic" if r["source"] in ("functions", "iid") else "public"
        for method in row_tail.MODES:
            b = int(r[method+"_span"])
            yield method+"-route", "fallback" if not b else ("tail" if int(r["m"])%b else "complete")
        return
    if key == "biaxis":
        yield "dataset", r["source"]
        yield "crop", r["suite"]
        designed=r["suite"]=="designed"
        yield "roster", "designed" if designed else "inherited"
        yield "source", "designed" if designed else "synthetic" if r["source"] in ("functions","iid") else "public"
        if designed:
            yield "size", r["base"]
        for name,old in row_biaxis.SETS.items():
            changed=any(r[name+"_"+tag]!=r[old+"_"+tag] for tag in ("span","left","corrected"))
            yield name+"-route", "fallback" if not int(r[name+"_encoded"]) else "changed" if changed else "same-fields"
            yield name+"-repairs", "less" if int(r[name+"_corrected"])<int(r[old+"_corrected"]) else "more" if int(r[name+"_corrected"])>int(r[old+"_corrected"]) else "same"
        return
    if key == "inside":
        yield "crop", r["suite"]
        yield "dataset", r["source"]
        yield "prime", r["prime"]
        yield "source", "synthetic" if r["source"] in ("functions", "iid") else "public"
        for name,old in (("left-t","tail"),("left-r","ragged")):
            changed = any(r[name+"_"+tag]!=r[old+"_"+tag] for tag in ("span","left","corrected"))
            yield name+"-choice", "changed" if changed else "same-fields"
            yield old+"-route", "encoded" if int(r[old+"_encoded"]) else "fallback"
        yield "choice", ("digits" if int(r["left-any_digits"]) else "rows") if int(r["left-any_encoded"]) else "fallback"
        return
    if key == "radix":
        yield "source", r["suite"]
        yield "dataset", r["source"]
        yield "layout", r["layout"]
        yield "edits", r["edits"]
        for method in row_radix.MODES:
            route = ("fallback" if not int(r[method+"_encoded"]) else
                     "repairs" if int(r[method+"_corrected"]) else "exact")
            yield method+"-route", route
            yield method+"-count", str(r[method+"_radices"].count("x")+1 if route != "fallback" else 0)
        return
    if key == "axis":
        yield "source", r["suite"]
        yield "dataset", r["source"]
        yield "layout", r["layout"]
        yield "edits", r["edits"]
        for method in row_axis.MODES:
            route = ("fallback" if not int(r[method+"_encoded"]) else
                     "repairs" if int(r[method+"_corrected"]) else "exact")
            yield method+"-route", route
        if int(r["axis_encoded"]) and int(r["mix_encoded"]):
            delta = int(r["axis_corrected"])-int(r["mix_corrected"])
            yield "rows", "more" if delta > 0 else "less" if delta < 0 else "same"
        else:
            yield "rows", "fallback"
        return
    if key == "digits":
        yield "source", r["suite"]
        yield "dataset", r["source"]
        yield "layout", r["layout"]
        yield "cartesian", "yes" if int(r["encoded"]) else "no"
        yield "edits", r["edits"]
        yield "price", ("less" if int(r["work_proposal_writes"]) < int(r["mix_proposal_writes"]) else "same")
        for method in row_digits.MODES:
            route = ("fallback" if not int(r[method+"_encoded"]) else
                     "repairs" if int(r[method+"_patches"]) else "exact")
            yield method+"-route", route
        return
    if key == "cartesian":
        route = "encoded" if int(r["encoded"]) else "fallback"
        yield "route", route
        yield "source", r["suite"]
        yield "layout", r["layout"]
        yield "dataset", r["source"]
        yield "population", ("synthetic" if r["source"] == "synth" else "public")+"-"+route
        if r["source"] == "nursery":
            yield "nursery", r["m"]+"-"+route
        return
    if key in ("recut", "livecut"):
        if key == "livecut":
            for name in row_livecut.ORIGINAL:
                route = "fallback" if int(r[name+"_rules"]) < 0 else ("shared" if int(r["live-"+name+"_shared"]) else "two")
                yield name+"-route", r["group"]+"-"+route
        yield "source", r["group"]
        yield "style", r["suite"].split("-")[0]
        if r["group"] == "public":
            yield "columns", r["suite"].split("-")[-1]
        for method in ("unit-many", "unit-two", "many", "pair2", "pair3"):
            how = "admitted" if int(r[method+"_rules"]) >= 0 else "fallback"
            yield method+"-fit", how
            yield method+"-source", r["group"]+"-"+how
        yield "two-common", "both" if min(int(r[n+"_rules"]) for n in ("unit-two", "pair2")) >= 0 else "other"
        return
    if key == "coltree":
        yield "style", r["suite"]
        yield "source", "synthetic" if int(r["seed"]) else "public"
        for method in ("mean2", "mean3", "rescue3", "union3", "blocks3"):
            yield method+"-fit", "admitted" if int(r[method]) else "fallback"
        yield "rescue-route", ("fallback", "mean", "radius", "star")[int(r["rescue3"])]
        return
    if key in ("suffix", "blockfix"):
        yield "style", r["suite"]
        m, p = int(r["m"]), int(r["patches"])
        route = "fallback" if p > m//4 else "patched" if p else "exact"
        yield "route", route
        yield "rows-route", r["m"]+"-"+route
        yield "spacing", "markers" if int(r["markers"]) else "contiguous"
        return
    if key == "code16":
        yield "style", r["suite"]
        m, p, f = int(r["m"]), int(r["patches"]), int(r["fixups"])
        route = "fallback" if p > m//4 else "patched" if p else "exact"
        yield "route", route
        yield "rows-route", r["m"]+"-"+route
        yield "degree", r["degree"]
        if route != "fallback":
            yield "fixups", "none" if not f else "few" if f*16 <= m else "many"
        return
    if key == "joint":
        yield "family", r["family"]
        yield "style", r["style"]
        yield "family-style", r["suite"]
        errors, m = int(r["joint_errors"]), int(r["m"])
        yield "route", "direct" if errors > m//4 else "patched" if errors else "exact"
        yield "support", ("all" if r["family"] != "control" and r["style"] in ("plain", "mixed")
                          and int(r["distinct"]) == row_joint.SIZES[r["family"]] else "other")
        return
    if key in ("states", "lineage"):
        source, layout = r["suite"].split("-")
        yield "columns", layout
        yield "source", source
        yield "source-columns", r["suite"]
        yield "tables", r["few_groups"]
        # Count the backwards writes of the fixed reference interpreter
        # before accounting for a whole-column no-op shortcut in Go.
        writes, m = int(r["three_writes"]), int(r["m"])
        yield "reference-writes-per-row", "below-1" if writes < m else "1-to-4" if writes < 4*m else "4-or-more"
        return
    yield "roster", "new" if r["case"].startswith("transfer-") else "earlier"
    yield "detector", "declined" if r["route"] == "decline" else "accepted"
    yield "route", r["route"]
    yield "noise", r["suite"].split("-")[-1]
    yield "live", r["live"]
    yield "move", ("no-template" if r["route"] == "decline" else
                   "rewrite-fallback" if int(r["transfer_full"]) > int(r["m"])//4 else
                   "stationary" if int(r["live"]) == 40 else "movable")


def measure(values):
    return f"{median(values):.6f}" if values else ""


def describe(key):
    module, request = STUDIES[key]
    root = scan_common.folder("row-"+key, True)
    runs = [read(folder/"timings.csv") for folder in (root, root/"repeat")]
    sizes = []
    for data in runs:
        sizes.append({(r["case"], r["method"]): int(r["total_B"]) for r in data})
    require(sizes[0] == sizes[1], "different storage between runs")
    refs = module.archive()
    pairs = {(r["case"], r["method"], r["reference"]): r for r in read(root/"paired.csv")}
    recovery = {(r["case"], r["method"], r["reference"]): r for r in read(module.ROOT/"recovery.csv")}
    groups = defaultdict(list)
    for name, ref in refs.items():
        for bucket in strata(key, ref):
            groups[bucket].append(name)
    for label in request.split():
        a, b = label.split("/")
        for (axis, group), names in sorted(groups.items()):
            entries = [(case, a, b) for case in names]
            d = Counter(pairs[k]["decision"] for k in entries)
            speeds = [measure([Decimal(pairs[k]["speed"+str(i)]) for k in entries]) for i in (1, 2)]
            ratios = [Decimal(sizes[0][name, a])/sizes[0][name, b] for name in names]
            smaller = sum(v < 1 for v in ratios)
            same = sum(v == 1 for v in ratios)
            both = sum(ratio < 1 and pairs[k]["decision"] == "faster" for ratio, k in zip(ratios, entries, strict=True))
            covered = [recovery[k] for k in entries if k in recovery]
            require(len(covered) in (0, len(entries)), "partial recovery")
            winners = [max(int(r["strict_from1"]), int(r["strict_from2"])) for r in covered
                       if r["product"] == "faster" and r["strict_from1"] and r["strict_from2"]]
            require(set(d) <= {"faster", "slower", "unresolved", "reversal"}, "unclassified")
            yield dict(method=a, reference=b, axis=axis, group=group, count=len(names),
                       speed1=speeds[0], speed2=speeds[1], faster=d["faster"], slower=d["slower"],
                       undecided=d["unresolved"], reversal=d["reversal"], size_ratio=measure(ratios),
                       smaller=smaller, equal=same, larger=len(names)-same-smaller, smaller_and_faster=both,
                       reuse_count=len(winners) if covered else "", reuse_median=measure(winners))


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("study", choices=STUDIES)
    parser.add_argument("--check", action="store_true")
    args = parser.parse_args()
    study, keys = STUDIES[args.study]
    output(study.ROOT/"breakdown.csv", describe(args.study), args.check)
    if args.study == "mobility":
        # Check all four windows and both directions, retaining everything in the main results.
        setup = ["setup-"+v.replace("/", "/setup-") for v in keys.split() if v.split("/")[1] in study.SETUP]
        output(study.ROOT/"setup-windows.csv", stability("row-mobility-pack", study.archive(), setup), args.check)
