"""Paired totals with one left conversion at a fixed number of right operands."""
from collections import Counter, defaultdict
from statistics import median

from analyze import append_series, fmt, med, paired
from build_probe import require

REPETITIONS = (1,2,4,8,16,32,64,128)
# Includes re-encoding raw rows from a frozen recipe. Recipe selection is
# a separate host task and does not appear in these board-only totals.
GUARDCOL_TOTALS = tuple("pick/dense sample/dense guard/dense guard/pick guard/census census/pick sample/pick guard/sample guard/one guard/raw guard/fewopt".split())
ONECOL_TOTALS = ("pick/dense","pick/raw","pick/one","pick/fewopt","sample/pick","sample/dense",
                 "raw/padraw","one/padfive","fewopt/few","batchraw/pick","batchfive/pick")
CIRCUIT_TOTALS = ("both/stagger","lead4/both","ring/both","ring/stagger","ring/tuned","both/index","ring/index","pipe/ring","pipe/both","pipe/stagger")
SHIFT48_TOTALS = tuple(("shift48/lane2 shift48/lane4 shift48/lane1 chain48/shift48 "
                        "chain48/lane2 chain48/lane4 chain48/lane1 shift48/tri21 "
                        "chain48/tri21 go48/shift48 lane4/lane2 lane2/lane1").split())
TRIFOLD_TOTALS = tuple(("tri21/lane2 tri21/lane4 tri21/lane1 tri21/mirror16 tri21/full16 "
                        "tri21/rawpass tri21/signs44 lane4/lane2 lane2/lane1 lane4/lane1").split())
REFLECTED_TOTALS = tuple(("mirror16/full16 mirror16/fit16 mirror16/lane4 mirror16/pair16 mirror16/rawpass "
                          "mirror16/signs44 fit16/pair16 lane4/rawpass fit16/lane4 fit16/full16").split())
BYTE_TOTALS = tuple(("tail16/lane4 front17/lane4 tail16/front17 full16/lane4 tail16/full16 "
                     "split16/tail16 front17/full16 pair16/tail16 tail16/rawpass "
                     "front17/rawpass lane4/rawpass lane4/join4 tail16/join4 front17/join4").split())
LANES_TOTALS = tuple(("lane2/rawpass lane4/join4 lane1/signs44 lane2/lane1 lane4/lane2 "
                      "lane4/lane1 lane4/laneturn lane4/steppass lane4/planes4 lane2/go2 "
                      "lane4/go4 rawpass/signs44 join4/rawpass").split())
SEAMS_TOTALS = tuple(("join4/rawpass join4/turn2 join4/steppass join4/planes4 join4/signs44 "
                      "join4/p256 join4/join2 join2/turn2 join/flat turn2/rawpass").split())
PASSES_TOTALS = tuple("rawpass/signs44 rawpass/planes4 rawpass/p256 rawpass/rawrow steppass/rawpass steppass/signs44 steppass/planes4 steppass/steprow".split())
SIGNBANDS_TOTALS = ("planes2/rows2","planes4/rows4","r256s/rows2","p256s/signs42","p256/p256s","p256/planes4","r256/rows4","p256/signs44","r256/signs44","p256/r256")
BIPOLAR_TOTALS = ("signs42/signs44","signs672/signs674","signs672/signs42","signs674/signs44",
                  "signs42/walk2","signs44/walk4","signs672/walk2","signs674/walk4",
                  "signs42/mask2","signs44/mask4","signs672/mask2","signs674/mask4",
                  "signs42/five2","signs44/five4","signs672/five2","signs674/five4",
                  "signs42/tile2","signs44/tile4","signs672/tile2","signs674/tile4",
                  "signs42/byte2","signs44/byte4","signs672/byte2","signs674/byte4",
                  "signs42/ref2","signs44/ref4","signs672/ref2","signs674/ref4",
                  "signs42/raw","signs44/raw","signs672/raw","signs674/raw",
                  "signs42/dense","signs44/dense","signs672/dense","signs674/dense")
NARROW_TOTALS = ("byte2/tile2","byte4/tile4","bytedual2/tdual2","bytedual4/tdual4",
                 "byte2/byte4","bytedual2/bytedual4","bytedual2/byte2","bytedual4/byte4",
                 "byte2/skip2","byte4/skip4","byte2/walk2","byte4/walk4","byte2/raw","byte4/raw",
                 "escape/raw","escaperef/raw","escaperef/escape","escaperef/ref2","escaperef/ref4",
                 "escape/skip2","escaperef/skip2","escape/skip4","escaperef/skip4",
                 "escaperef/mix2","escaperef/mix4","escaperef/byte2","escaperef/byte4",
                 "five2/five4","five2/walk2","five4/walk4","five2/delta2","five4/delta4",
                 "five2/tri2","five4/tri4","five2/byte2","five4/byte4",
                 "five2/tile2","five4/tile4","five2/escaperef","five4/escaperef")
GRAY_TOTALS = ("mask2/mask4","skip2/mask2","skip4/mask4","skip2/skip4","walk2/mask2","walk4/mask4",
               "walk2/walk4","walk20/walk4","delta2/tri2","delta4/tri4","delta2/mask2","delta4/mask4",
               "walk2/delta2","walk4/delta4","tri2/mask2","tri4/mask4",
               "mask2/raw","mask4/raw","mask2/tile2","mask4/tile4",
               "skip2/raw","skip4/raw","skip2/tile2","skip4/tile4",
               "walk2/raw","walk4/raw","walk2/tile2","walk4/tile4",
               "delta2/raw","delta4/raw","delta2/tile2","delta4/tile4",
               "tri2/raw","tri4/raw","tri2/tile2","tri4/tile4",
               "walk20/tile4","walk20/raw")
BOOK_TOTALS = ("plain2/split","plain4/plain2","pdual4/plain2","lut2/split","lut4/lut2","lut4dual/lut2",
               "lut2/plain2","lut4/plain4","lut4dual/pdual4","tile2/plain2","tile4/plain4",
               "tdual2/pdual2","tdual4/pdual4","plain2/ref2","plain4/ref4","lut2/ref2","lut4/ref4",
               "tile2/ref2","tile4/ref4","tile2/csr","tile4/csr","lut2/csr","lut4/csr",
               "tile2/dense","tile4/dense","lut2/dense","lut4/dense")
SPLICE_TOTALS = ("join2/path2","join4/path4","fold2/join2","fold4/join4","fwd2/join2","fwd4/join4",
                 "turn2/fwd2","turn4/fwd4","flat2/fwd2","flat4/fwd4","mix2/turn2","mix4/turn4",
                 "mix2/flat2","mix4/flat4","mix2/path2","mix4/path4","mix2/unique","mix4/unique",
                 "mix4/mix2","mix2/csr","mix4/csr","unique/straight")
TRIT_TOTALS = ("raw/dense","raw/csr","half/raw","split/raw","half/split","wide/half","ref-zero/half",
               "prev/ref-zero","ref2/prev","ref4/ref2","straight/half","unique/straight","step2/straight",
               "path2/step2","path4/step4","path2/unique","path4/unique","path2/ref2","path4/ref4",
               "unique/half","path2/half","path4/half")
TRANSFER_TOTALS = ("bridge/sized","expand/bridge","bank/expand","bank/bridge","round/round8","pad/pad7",
                   "fast-half/bridge","fast-top/fast-half","global/fast-half","fixed-a/single-a","drop-a/fixed-a",
                   "advance-a/drop-a","advance-c/global","advance-a/fast-top","advance-a/bridge","fast-half/index")
EMIT_TOTALS = ("single-a/top4","fixed-a/single-a","fixed-c/single-c","drop-a/fixed-a","drop-c/fixed-c",
               "drop-c/drop-a","advance-a/drop-a","advance-c/drop-c","global/half","global/fast-half",
               "drop-c/global","advance-c/global","drop-a/global","drop-a/pack-reuse","drop-a/bridge","drop-a/expand")
UNFOLD_TOTALS = ("free/expand","one/free","bank/free","bank/one","bank/reed","bank/bridge","bank/sized",
                 "price/free","round8/price","round/round8","round/expand","pad/reed","pad/round","pad/bridge",
                 "bank/index","bank/word4","bank/word-rot","bank/choose","pad/sized","pad/word4")
RECLAIM_TOTALS = ("reuse4/four","top4/old4top","top4/reuse4","top3/top4","pack-old/four",
                  "pack-reuse/reuse4","pack-reuse/pack-old","pack-reuse/bridge","pack-reuse/sized",
                  "pack-reuse/index","pack-reuse/word4","pack-reuse/fast-half","top4/fast-top","top3/triple")
COMPACT512_TOTALS = ("fast-serial/serial","fast-half/half","fast-top/batch","fast-top/top","fast-ahead/ahead",
                     "fast-ahead/fast-serial","fast-half/fast-serial","fast-half/fast-ahead","fast-top/fast-half",
                     "fast-half/bridge","fast-serial/bridge","fast-top/bridge","fast-half/sized","fast-serial/sized","fast-top/sized",
                     "fast-half/choose","fast-half/index","fast-half/word4","fast-half/word-rot","fast-half/dense")
POSITION_TOTALS = ("ahead/serial","half/serial","half/ahead","rotate4/four","rotate-old3/oldtop","rotate3/top",
                   "top/half","join8/top","half/bridge","ahead/bridge","half/sized","half/word4")
GATE_TOTALS = ("prime/early","mean/early","mean/prime","tail/early","tail/prime","tail/mean","flags/early",
               "pull/early","flags/index","flags/word4","flags/word-rot")
PAIRS512_TOTALS = ("four/sized","triple/old3","top/oldtop","top/four","half/serial","half/top","join8/top","save8/top",
                   "batch/top","batch/bridge","batch/sized","batch/choose","batch/index","batch/word4","batch/word-rot")
THREAD_TOTALS = ("clasp/cross","reed/greedy","bridge/reed","bridge/greedy","gap/bridge",
                 "pair/greedy","clasp/sized","reed/sized","bridge/sized","gap/sized","pair/sized",
                 "bridge/choose","bridge/index","bridge/word4","bridge/word-rot")
RIBBON_TOTALS = ("cross/together","expand/cross","greedy/cross","greedy/sized","cross/sized",
                 "expand/sized","cross/early","cross/index","cross/word4","cross/word-rot","cross/choose")
SPROUT_TOTALS = ("block/jump","sized/block","twice/block","sweep/block","sized/early","sized/index",
                 "sized/word4","sized/word-rot","sized/choose","sized/tile-jump","block/early",
                 "block/choose","block/word-rot")
QUADS_TOTALS = ("pair/early","hide/early","jump/early","prime/early","jump/index","jump/word4",
                "jump/word-rot","tile-jump/choose","tile-jump/jump")
TILES_TOTALS = ("choose/sample","exact/choose","choose/scalar","paired/choose","ahead/paired",
                "offsets/ahead","choose/early","choose/index","choose/word4","choose/word-rot",
                "fixed/index","fixed/word4","ahead/early","ahead/index","ahead/word4","ahead/word-rot")
BIAS_TOTALS = ("early/index","early/word4","early/word-rot","early/positive")
ARBOR_TOTALS = ("positive/index","center/positive","center/index","center/word4",
                "narrow/positive","narrow/center","narrow/index","narrow/word4",
                "narrow/direct-or-csr","narrow/dense","lengths/narrow")
SHIFTS_TOTALS = ("single/aligned","batch/aligned","local/aligned","local/tuned",
                 "cached/book","local/stagger","local/index","bypass/aligned","path/tuned",
                 "single/bypass","batch/bypass","local/bypass","local/path")
OVERLAP_TOTALS = ("tuned/aligned","book/tuned","window/signed","stagger/tuned","stagger/index",
                  "stagger/word4","endpoint/stagger")
TURNS_TOTALS = ("signed/split","order/signed","flip/shared","signed/index","signed/word4","flip/word4")
ALTERNATING_TOTALS = ("shared/split","shared/index","shared/direct-or-csr",
                      "shared/word4","shared/word-rot")
OCTET_TOTALS = ("word4/dense","word4/direct-or-csr","word8/word4",
                "word-rot/word4","word-rot/dense")


def total(v, repeats, free):
    # ns and cycles already refer to *one* product. The left conversion
    # was measured once per batch, not once per timed product.
    return dict(ns=repeats*v["ns"]+(0 if free else 1000*v["setup_us"]),
                cycles=repeats*v["cycles"]+(0 if free else v["setup_cycles"]),
                bad=v["bad"] or (not free and v["setup_bad"]))


def comparisons(pairs, free):
    require(set(free)<=set(pairs),"unplanned free reference")
    for pair in pairs:
        a,b = pair.split("/")
        for n in REPETITIONS:
            yield a,b,n,False
        if pair in free:
            yield a,b,1,True


def report(cases,runs,pairs,bands,free=()):
    require(len(runs) in (2,4),"incomplete series")
    rows,groups = [],defaultdict(list)
    samples = []
    for run in runs:
        index = defaultdict(dict)
        for key,v in run.items():
            index[key[:2]][key] = v
        samples.append(index)
    for a,b,n,waive in comparisons(pairs,free):
        for item in cases:
            case = item["case"]
            group = bands(item["family"],case,item["m"])
            row = dict(case=case,band=group,method=a,reference=b,uses=n,free_reference=int(waive))
            decisions = set()
            for series,index in enumerate(samples,1):
                subset = {}
                times = {}
                for method,field in ((a,"us"),(b,"ref_us")):
                    vals = {k:total(v,n,waive and method==b) for k,v in index[case,method].items()}
                    subset.update(vals)
                    times[field] = med([v["ns"]/1000 for v in vals.values() if not v["bad"]])
                result = paired(subset,case,a,b)
                decisions.add(result["decision"])
                append_series(row,dict(result,**times),series)
            row["result"] = decisions.pop() if len(decisions)==1 else "held"
            rows.append(row)
            for band in ("all",group):
                groups[a,b,n,waive,band].append(row)
    summary = []
    for (a,b,n,waive,band),sample in groups.items():
        result = Counter(r["result"] for r in sample)
        out = dict(band=band,method=a,reference=b,uses=n,free_reference=int(waive),n=len(sample),
                   faster=result["faster"],slower=result["slower"],held=result["held"])
        for i in range(1,len(runs)+1):
            col = "speed"+str(i)
            out[col] = fmt(median(float(r[col]) for r in sample))
        summary.append(out)
    return {"totals":rows,"reuse":summary}
