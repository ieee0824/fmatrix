"""Audit the on-board experiment against the fixed schedule and publish paired ratios."""
import argparse
from collections import defaultdict
import csv
import gzip
from itertools import zip_longest, combinations
import json
from math import ceil, floor, sqrt
from statistics import median

from build_probe import INTEGRATED, LANE_TRIALS, event0, inventory, require, NAMES, suite_for
from schedule import BASE, header, PASSES, PAIRS, paths, schedule
from row_order import output

SETUP_FAMILIES = ("stage23","census","pairtrap","suffixes","votes","peel","grid","found","mend","panel32","pairvote","splitvote","jump","affine","shorten","regscan","slots","relay","bundle","nine","gap","shade","varied","ledge",
                  "margin","anchor","duo","tags","paths","hot","a32","octets","alternating","turns","arbor","overlap","shifts","bias","tiles","quads","sprout","ribbon","thread","pairs512","gate","position","compact512","reclaim","unfold","emit","transfer","trit","splice","book","hold","gray","narrow","bipolar","onecol","guardcol","signbands","circuit","passes","seams","lanes","lanebatch","bytepasses","reflected","reflectbatch","trifold","shift48")

FOCUS = {
    "shift48": ("shift48/lane2 shift48/lane4 shift48/lane1 chain48/shift48 chain48/lane2 "
                "chain48/lane4 chain48/lane1 shift48/tri21 chain48/tri21 copychain/chain48 "
                "go48/shift48 tri21/lane4 lane4/lane2 lane2/lane1 lane4/lane1"),
    "trifold": ("tri21/lane2 tri21/lane4 tri21/lane1 tri21/mirror16 tri21/full16 "
                "tri21/rawpass tri21/signs44 copy21/tri21 lane1/signs44 lane2/rawpass "
                "lane4/lane2 lane2/lane1 lane4/lane1 lane4/mirror16 lane4/full16"),
    "reflected": ("mirror16/full16 mirror16/fit16 mirror16/lane4 mirror16/pair16 mirror16/rawpass "
                  "mirror16/signs44 copy16/mirror16 fit16/pair16 lane4/rawpass fit16/lane4 "
                  "fit16/full16 pair16/full16 lane4/signs44 full16/lane4"),
    "bytepasses": ("tail16/lane4 front17/lane4 tail16/front17 full16/lane4 tail16/full16 "
                   "split16/tail16 split16/full16 front17/full16 pair16/tail16 "
                   "pair16/full16 tail16/rawpass front17/rawpass lane4/rawpass lane4/join4 "
                   "go4/join4 join4/signs44 rawpass/signs44 tail16/join4 front17/join4 "
                   "full16/join4 tail16/signs44 front17/signs44"),
    "lanes": ("lane2/rawpass lane4/join4 lane1/signs44 laneturn/turn2 lane2/lane1 "
              "lane4/lane2 lane4/lane1 lane4/laneturn lane4/steppass lane4/planes4 "
              "lane1/go1 lane2/go2 laneturn/goturn lane4/go4 go1/signs44 go2/rawpass "
              "goturn/turn2 go4/join4 rawpass/signs44 join4/rawpass join4/turn2"),
    "seams": ("join4/rawpass join4/turn2 join4/steppass join4/planes4 join4/signs44 "
              "join4/p256 join4/join2 join4/flat join2/join join2/turn2 join2/flat2 "
              "join/flat flat2/flat turn2/flat2 flat/rawpass turn2/rawpass rawpass/signs44 "
              "steppass/planes4"),
    "passes": ("planes4/signs44 planes4/rows4 p256/signs44 rawpass/signs44 rawpass/planes4 "
               "rawpass/p256 rawpass/rawrow rawrow/signs44 steppass/rawpass steppass/steprow "
               "steppass/signs44 steppass/planes4 steppass/p256 steprow/rawrow rawpass/signs42 "
               "steppass/signs42"),
    "circuit": ("last/stagger tail/stagger both/stagger both/last both/tail lead4/both lead4/stagger "
                "ring/chain ring/both ring/stagger ring/tuned both/tuned both/index both/direct-or-csr "
                "both/dense ring/index ring/direct-or-csr ring/dense pipe/ring pipe/both pipe/stagger "
                "pipe/tuned pipe/index pipe/direct-or-csr pipe/dense"),
    "signbands": ("signs674/signs44 signs672/signs42 rows2/signs672 rows4/signs674 planes2/rows2 planes4/rows4 "
                  "p256s/r256s r256s/rows2 p256s/planes2 p256s/signs42 p256s/signs44 r256s/signs42 "
                  "p256/p256s planes4/signs44 p128/r128 p128/planes4 r128/rows4 p128/signs44 "
                  "r128/signs44 p256/r256 p256/planes4 r256/rows4 p256/signs44 r256/signs44 "
                  "p384/r384 p384/planes4 r384/rows4 p384/signs44 r384/signs44 p512/r512 "
                  "p512/planes4 r512/rows4 p512/signs44 r512/signs44 p768/r768 p768/planes4 "
                  "r768/rows4 p768/signs44 r768/signs44 p256/p128 r256/r128 p256/p384 "
                  "r256/r384 p256/p512 r256/r512 p256/p768 r256/r768"),
    "guardcol": ("one/dense raw/dense fewopt/dense pick/dense sample/dense guard/dense guard/pick "
                 "guard/census census/pick sample/pick guard/sample guard/one guard/raw guard/fewopt sample/one"),
    "onecol": ("raw/dense one/dense few/dense fewopt/dense pick/dense sample/dense "
               "fewopt/few fewopt/one pick/one sample/one pick/fewopt sample/pick "
               "pick/raw raw/padraw one/padfive pick/padraw pick/padfive "
               "batchraw/raw batchfive/one batchraw/pick batchfive/pick"),
    "bipolar": ("signs42/signs44 signs672/signs674 signs672/signs42 signs674/signs44 "
                "signs42/walk2 signs44/walk4 signs672/walk2 signs674/walk4 "
                "signs42/mask2 signs44/mask4 signs672/mask2 signs674/mask4 "
                "signs42/five2 signs44/five4 signs672/five2 signs674/five4 "
                "signs42/tile2 signs44/tile4 signs672/tile2 signs674/tile4 "
                "signs42/byte2 signs44/byte4 signs672/byte2 signs674/byte4 "
                "signs42/ref2 signs44/ref4 signs672/ref2 signs674/ref4 "
                "signs42/raw signs44/raw signs672/raw signs674/raw "
                "signs42/dense signs44/dense signs672/dense signs674/dense "
                "walk4/five4 walk2/five2 tile2/byte2 tile4/byte4"),
    "narrow": ("byte2/tile2 byte4/tile4 bytedual2/tdual2 bytedual4/tdual4 "
               "byte2/byte4 bytedual2/bytedual4 bytedual2/byte2 bytedual4/byte4 "
               "byte2/skip2 byte4/skip4 byte2/walk2 byte4/walk4 byte2/raw byte4/raw "
               "escape/raw escaperef/raw escaperef/escape escaperef/ref2 escaperef/ref4 "
               "escape/skip2 escaperef/skip2 escape/skip4 escaperef/skip4 "
               "escaperef/mix2 escaperef/mix4 escaperef/byte2 escaperef/byte4 "
               "five2/five4 five2/walk2 five4/walk4 five2/delta2 five4/delta4 "
               "five2/tri2 five4/tri4 five2/byte2 five4/byte4 "
               "five2/tile2 five4/tile4 five2/escaperef five4/escaperef "
               "five2/raw five4/raw byte4/dense byte4/csr escaperef/dense escaperef/csr five4/dense five4/csr "
               "walk2/walk4 skip2/skip4 tile2/ref2 tile4/ref4 tile2/raw tile4/raw"),
    "gray": ("mask2/mask4 skip2/mask2 skip4/mask4 skip2/skip4 walk2/mask2 walk4/mask4 "
             "walk2/walk4 walk20/walk4 delta2/tri2 delta4/tri4 delta2/mask2 delta4/mask4 "
             "tri2/mask2 tri4/mask4 walk2/delta2 walk4/delta4 delta2/delta4 tri2/tri4 "
             "mask2/raw mask4/raw mask2/tile2 mask4/tile4 mask4/csr mask4/dense "
             "skip2/raw skip4/raw skip2/tile2 skip4/tile4 skip4/csr skip4/dense "
             "walk2/raw walk4/raw walk2/tile2 walk4/tile4 walk4/csr walk4/dense "
             "delta2/raw delta4/raw delta2/tile2 delta4/tile4 delta4/csr delta4/dense "
             "tri2/raw tri4/raw tri2/tile2 tri4/tile4 tri4/csr tri4/dense "
             "walk20/tile4 walk20/raw skip4/walk4 skip2/walk2 tile4/ref4 tile4/mix4"),
    "book": ("plain2/split plain4/plain2 pdual2/half pdual4/pdual2 pdual4/plain2 "
             "lut2/split lut4/lut2 lut4dual/lut2 lut2/plain2 lut4/plain4 lut4dual/pdual4 "
             "plain2/half plain4/half pdual4/half lut2/half lut4/half lut4dual/half "
             "plain2/ref2 plain4/ref4 pdual4/ref4 lut2/ref2 lut4/ref4 lut4dual/ref4 "
             "plain2/mix2 plain4/mix4 lut2/mix2 lut4/mix4 tile2/plain2 tile4/plain4 "
             "tdual2/pdual2 tdual4/pdual4 plain2/csr plain4/csr lut2/csr lut4/csr "
             "plain2/dense plain4/dense lut2/dense lut4/dense plain2/raw lut2/raw"),
    "splice": ("path2/step2 path4/step4 join2/path2 join4/path4 fold2/join2 fold4/join4 "
               "fwd2/join2 fwd4/join4 turn2/fwd2 turn4/fwd4 flat2/fwd2 flat4/fwd4 "
               "mix2/turn2 mix4/turn4 flat2/fold2 flat4/fold4 mix2/flat2 mix4/flat4 "
               "mix2/fold2 mix4/fold4 mix2/path2 mix4/path4 mix2/unique mix4/unique "
               "mix4/mix2 mix2/csr mix4/csr mix2/dense mix4/dense unique/straight"),
    "trit": ("raw/dense raw/csr half/raw split/raw half/split wide/half ref-zero/half "
             "prev/ref-zero ref2/ref-zero ref2/prev ref4/ref2 straight/half unique/straight "
             "step2/straight step4/step2 path2/step2 path4/step4 path2/unique path4/unique "
             "path2/ref2 path4/ref4 path4/path2 unique/half path2/half path4/half "
             "path2/dense path4/dense ref2/csr ref4/csr unique/csr"),
    "transfer": ("bridge/sized expand/bridge bank/expand bank/bridge round/round8 pad/pad7 "
                 "round/bank pad/bridge fast-half/bridge fast-top/fast-half global/fast-half "
                 "fixed-a/single-a drop-a/fixed-a advance-a/drop-a drop-c/drop-a advance-c/advance-a "
                 "advance-c/drop-c advance-c/global advance-a/global advance-a/fast-top advance-a/bank "
                 "advance-a/bridge advance-a/index advance-a/word4 advance-a/dense fast-half/index fast-half/word4"),
    "emit": ("single-a/top4 single-c/single-a fixed-a/single-a fixed-c/single-c fixed-c/fixed-a "
             "drop-a/fixed-a drop-c/fixed-c drop-c/drop-a advance-a/drop-a advance-c/drop-c "
             "advance-c/advance-a drop-a/single-a drop-c/single-c global/half global/fast-half "
             "drop-c/global advance-c/global drop-a/global drop-a/fast-top drop-c/fast-half "
             "drop-a/pack-reuse drop-a/expand drop-a/bridge drop-a/sized drop-a/index drop-a/word4"),
    "unfold": ("free/expand one/free bank/free bank/one bank/reed bank/bridge bank/sized "
               "price/free round8/price round/round8 round/free round/expand "
               "pad3/reed pad7/pad3 pad/pad7 pad/reed pad/round pad/bridge "
               "bank/index bank/word4 bank/word-rot bank/choose pad/sized pad/word4"),
    "reclaim": ("reuse4/four reuse3/old3 top3/oldtop top4/old4top old3/four "
                "reuse3/reuse4 old4top/four top4/reuse4 oldtop/old4top top3/top4 "
                "pack-old/four pack-reuse/reuse4 pack-reuse/pack-old pack-reuse/bridge "
                "pack-reuse/sized pack-reuse/index pack-reuse/word4 pack-reuse/fast-half "
                "top4/fast-top top3/triple reuse4/half pack-reuse/dense"),
    "compact512": ("fast-serial/serial fast-half/half fast-top/batch fast-top/top fast-ahead/ahead "
                   "fast-ahead/fast-serial fast-half/fast-serial fast-half/fast-ahead fast-top/fast-half "
                   "fast-half/bridge fast-serial/bridge fast-top/bridge fast-half/sized fast-serial/sized fast-top/sized "
                   "fast-half/choose fast-half/index fast-half/word4 fast-half/word-rot fast-half/dense"),
    "position": ("ahead/serial half/serial half/ahead rotate4/four rotate-old3/oldtop rotate3/top top/oldtop "
                 "top/half join8/top half/bridge ahead/bridge half/sized half/word4 half/dense"),
    "gate": ("prime/early jump/early pair/early prime/jump mean/early mean/prime tail/early tail/prime "
             "tail/mean shadow/prime flags/shadow pull/shadow pull/flags flags/early pull/early flags/index "
             "flags/word4 flags/word-rot flags/dense"),
    "pairs512": ("four/sized old3/four empty3/old3 triple/empty3 triple/old3 oldtop/old3 top/triple top/oldtop "
                 "top/four half/serial half/top join8/top save8/top save8/join8 batch/top top/bridge top/sized "
                 "top/index top/word4 top/word-rot join8/bridge join8/half batch/bridge batch/choose"),
    "thread": ("clasp/cross reed-go/greedy reed/reed-go reed/greedy thread/greedy bridge/thread bridge/reed "
               "bridge/greedy gap/bridge protect/thread pair/protect pair/greedy pair/cross clasp/sized "
               "reed/sized bridge/sized gap/sized pair/sized bridge/choose bridge/index bridge/word4 bridge/word-rot"),
    "ribbon": ("plain/sized single/plain lines/single repeat/plain together/lines together/repeat "
               "cross/together expand/cross greedy/cross greedy/sized cross/sized expand/sized "
               "cross/early cross/index cross/word4 cross/word-rot cross/choose"),
    "sprout": ("block/jump sized/block twice/block stripe/scalar block/stripe sweep/block scalar/jump "
               "sized/early sized/index sized/word4 sized/word-rot sized/choose sized/tile-jump sized/dense "
               "block/early block/choose block/word-rot"),
    "quads": ("pair/early plain/pair hide/plain hide/early jump/hide prime/jump jump/early prime/early "
              "jump/index jump/word4 jump/word-rot jump/dense tile-jump/choose tile-jump/jump"),
    "tiles": ("sample/fixed choose/sample exact/choose choose/scalar paired/choose ahead/paired "
              "offsets/ahead choose/early choose/index choose/word4 choose/word-rot fixed/index "
              "fixed/word4 ahead/early ahead/index ahead/word4 ahead/word-rot ahead/dense"),
    "bias": ("early/control control/center early/center early/index early/word4 early/word-rot early/positive"),
    "shifts": ("single/aligned batch/aligned local/aligned local/tuned local/single local/batch "
               "cached/book cached/local local/signed local/stagger local/index local/dense "
               "bypass/aligned path/tuned single/bypass batch/bypass local/bypass local/path"),
    "overlap": ("aligned/signed tuned/aligned book/tuned window/order window/signed window/aligned "
                "window/tuned window/book stagger/window stagger/tuned stagger/book endpoint/stagger "
                "endpoint/flip stagger/shared stagger/index stagger/word4 stagger/word-rot "
                "stagger/direct-or-csr stagger/dense"),
    "arbor": ("tree/signed positive/index center/positive hybrid/tree hybrid/signed hybrid/positive "
              "hybrid/center narrow/hybrid lengths/hybrid lengths/narrow narrow/positive narrow/center "
              "narrow/index narrow/shared narrow/word4 narrow/word-rot narrow/direct-or-csr narrow/dense "
              "center/index center/word4"),
    "braid": ("fold32/sparse issue32/fold32 carry32/issue32 issue32/stream4 issue32/borrow "
              "issue32/word4 flat4/stream4 pipe4/flat4 pipe4/stream4 pipe4/borrow pipe65/pipe4 "
              "pipe64/pipe65 pipe67/pipe65 pipe74/pipe67 pipe67/stream8 pipe67/borrow "
              "issue32/pipe4 issue32/pipe65"),
    "turns": ("signed/split order/signed order/shared flip/plain plain/shared flip/shared flip/signed "
              "signed/shared signed/index signed/word4 signed/word-rot flip/index flip/word4 "
              "flip/word-rot signed/dense"),
    "opening": ("word4/dense word4/borrow word4/direct-or-csr stream4/word4 keep4/word4 "
                "keep4/stream4 stream8/stream4 stream4/borrow keep4/borrow sparse/borrow "
                "sparse/stream4 sparse/index sparse/direct-or-csr stream8/word8 stream8/word-rot"),
    "alternating": ("shared/split shared/separate shared/runs shared/single single/index "
                    "index/direct-or-csr shared/index shared/direct-or-csr shared/word4 "
                    "shared/word-rot shared/dense"),
    "octets": ("go4/fast4 word4/go4 word4/fast4 word8/fast8 word-rot/rot8 "
               "word4/dense word4/direct-or-csr word8/word4 word-rot/word4 word-rot/dense"),
    "a32": ("sign-one/once sign-all/proof sign-all/price ham-all/once sign-all/ham-all "
            "sign-all/sign-one clean/price sign-all/direct-or-csr"),
    "hot": ("once/price four/price once/both4 proof/price proof/once four/once "
            "proof/four both4/price once/live once/direct-or-csr once/rot8 once/fast4"),
    "paths": ("one-early/tag-early one-early/zero-early seven-early/one-early safe/select "
              "seven-early/seven seven/tag zero-early/tag-early seven-early/tag-early "
              "seven-early/live-early safe/live-early seven-early/direct-or-csr safe/direct-or-csr"),
    "tags": ("tag/dense select/live-early tag/fixed8 tag/live tag-issue/tag tag-early/tag "
             "tag-early/tag-issue live-issue/live live-early/live live-early/live-issue "
             "tag-issue/live-issue tag-early/live-early select/tag-early select/live"),
    "duo": ("issue2/serial2 issue4/serial4 early2/word2 early4/word4 "
            "serial2/base2 issue2/base2 pad2/issue2 word2/pad2 early2/pad2 early2/base2 "
            "serial4/base4 issue4/base4 pad4/issue4 word4/pad4 early4/pad4 early4/base4 "
            "base2/base4 serial2/serial4 issue2/issue4 pad2/pad4 word2/word4 early2/early4"),
    "anchor": ("full/fixed8 dense/fixed8 dense/full fixed8/peel0 dense/peel0 dense/prefix0 "
               "dense/live dense/rot8 dense/direct-or-csr"),
    "ledge": ("top2/profit top2/rank rank/profit raw2/profit "
             "cycle/profit top1/rank top3/rank top4/rank "
             "gt8/profit gt10/profit gt12/profit gt14/profit "
             "gt16/profit gt12/top2 gt12/gt8 gt12/gt10 "
             "gt12/gt14 gt12/gt16 copy2/top2 top2/raw2 "
             "top2/cycle top2/keep profit/keep top2/wide "
             "profit/wide keep/wide top2/word top2/track "
             "top2/word-rot top2/direct-or-csr wide/word-rot wide/direct-or-csr"),
    "varied": ("top2/rank top2/profit rank/profit raw2/profit "
             "cycle/profit rank-cycle/rank top1/rank top3/rank "
             "top4/rank twice/top2 copy2/top2 limit3/top2 "
             "limit4/top2 limit3/profit limit4/profit limit3/limit4 "
             "top2/raw2 top2/cycle top2/top1 top2/top3 "
             "top2/top4 top2/keep profit/keep top2/wide "
             "profit/wide keep/wide top2/word top2/track "
             "top2/word-rot top2/direct-or-csr wide/word-rot wide/direct-or-csr"),
    "shade": ("top2/rank top2/auto rank/auto raw2/auto "
             "cycle/auto rank-cycle/rank top1/rank top3/rank "
             "top4/rank twice/top2 copy2/top2 top2/raw2 "
             "top2/cycle top2/rank-cycle top2/top1 top2/top3 "
             "top2/top4 top2/profit top2/wide-dag top2/direct-or-csr "
             "auto/wide-dag auto/front middle/front rank/wide-dag"),
    "gap": ("middle/front back/front middle/back auto/front "
             "ranked/front middle-rank/ranked middle-rank/middle copyauto/auto "
             "front/pipe auto/pipe auto/profit auto/wide-dag "
             "middle/wide-dag middle-rank/wide-dag auto/zero auto/word "
             "auto/track auto/word-rot auto/direct-or-csr pipe/wide-dag "
             "wide-dag/wide"),
    "nine": ("pipe/wide-dag pipe/profit pipe/row9 pipe/double "
             "double/triple pipe/triple row9/profit copypipe/pipe "
             "seed/mirror zero/seed zero/pipe zero/profit "
             "seed/pipe seed/row9 pipe-bundle/pipe zero-bundle/zero "
             "pipe-bundle/bundle zero-bundle/bundle wide-dag/wide profit/wide-dag "
             "pipe/word pipe/track pipe/word-rot pipe/direct-or-csr"),
    "bundle": ("bundle/profit bundle/events bundle/paid bundle/fill "
             "bundle/trim bundle/cover copybundle/bundle paid/profit "
             "trim/profit fill/profit profit/events cover/events "
             "bundle/keep bundle/word bundle/wide bundle/sign-all "
             "bundle/track bundle/live bundle/word4 bundle/word8 "
             "bundle/word-rot bundle/direct-or-csr paid/cover trim/cover"),
    "relay": ("profit/events events/keep profit/keep cover/profit "
             "space/profit rewrite/profit copyprofit/profit keep/word "
             "keep/track keep/live keep/wide keep/sign-all "
             "profit/sign-all profit/word profit/wide profit/track "
             "profit/live profit/word4 profit/word8 profit/word-rot "
             "profit/direct-or-csr cover/keep space/keep rewrite/keep"),
    "slots": ("word-dag/word-src word-sum/word-src word-dag/word-sum word-src/word "
             "turn-dag/turn-src turn-sum/turn-src turn-dag/turn-sum turn-src/turn "
             "wide-dag/wide-src wide-sum/wide-src wide-dag/wide-sum wide-src/wide "
             "copydag/word-dag turn-dag/word-dag wide-dag/turn-dag wide-dag/word-dag "
             "word-dag/track turn-dag/track wide-dag/track word-dag/word-rot "
             "turn-dag/word-rot wide-dag/word-rot word-dag/direct-or-csr wide-dag/direct-or-csr"),
    "regscan": ("turn/word wide/turn word/pad pad/bytes "
             "bytes/original copyturn/turn original/track word/track "
             "turn/original turn/track turn/prefix16 turn/live "
             "turn/peel16 turn/word4 turn/word8 turn/word-rot "
             "turn/direct-or-csr wide/original wide/track wide/prefix16 "
             "wide/live wide/word4 wide/word8 wide/word-rot "
             "wide/direct-or-csr wide/peel16 word/original wide/word"),
    "shorten": ("stream/flat flat/batched stream/batched codes/plain "
             "track/codes track/plain track/prefix16 copytrack/track "
             "track/stream track/batched track/word4 track/word8 "
             "track/word-rot track/peel16 track/direct-or-csr prefix16/peel16"),
    "affine": ("offset/near translated/offset rapid/translated rapid/stationary "
             "rapid/scalar copyrapid/rapid rapid/near rapid/small "
             "rapid/peel16 rapid/batched rapid/word4 rapid/word8 "
             "rapid/word-rot rapid/direct-or-csr stationary/offset batched/small"),
    "jump": ("batched/small writer/small meet/small blocks/meet "
             "gaps/meet jump/blocks batched/blocks batched/writer "
             "fused/batched copyfused/fused small/peel16 batched/peel16 "
             "batched/word4 batched/word8 batched/word-rot batched/direct-or-csr"),
    "splitvote": ("near/vote73 near/packed near/small near/peel16 near/word4 "
                  "near/word8 near/word-rot near/direct-or-csr near/window window/learn "
                  "near/learn copynear/near vote73/packed packed/small small/peel16"),
    "pairvote": ("vote73/packed vote73/small vote73/peel16 vote73/vote1 vote73/vote7 "
                 "vote73/word4 vote73/word8 vote73/word-rot vote73/direct-or-csr retry/vote73 "
                 "retry/packed copyvote/vote73 vote7/vote1 packed/small small/peel16"),
    "panel32": ("panel/mend folded/panel prefix/folded packed/prefix packed/mend copypacked/packed "
                "small/peel16 packed/small packed/peel16 packed/direct-or-csr packed/word4 "
                "packed/word8 packed/word-rot word4/fast4 word-rot/rot8"),
    "mend": ("mend/peel16 mend/found mend/scalar mend/fast4 mend/rot8 mend/direct-or-csr "
             "copymend/mend scalar/peel16 found/peel16 peel16/rot8"),
    "found": ("found/peel16 found/matched found/scalar found/raw4 found/known2 "
              "found/walsh2 copyfound/found scalar/matched matched/peel16 peel16/known2 walsh2/raw4"),
    "margin": ("peel16/raw4 known2/raw4 walsh2/raw4 walsh2/known2 peel16/known2"),
    "grid": ("peel0/prefix0 peel16/prefix16 peel16/peel0 prefix0/long peel16/live peel16/raw4 "
             "known2/raw4 peel16/known2 walsh2/known2 walsh2/raw4 peel16/rot8 peel16/fast4 peel16/direct-or-csr"),
    "peel": ("peel0/prefix0 peel16/prefix16 peel16/peel0 prefix0/long peel0/long peel0/live "
             "peel16/live peel0/guard peel0/rot8 peel0/fast4 peel0/direct-or-csr"),
    "votes": ("price/live right4/single right4/flat4 both4/right4 both4/left4 both4/price both4/live "
              "both4/guard both4/active3 both4/rot8 both4/fast4 both4/direct-or-csr lower/both4 upper/both4"),
    "suffixes": ("edge1/edge8 live/edge1 live/long live/active3 live/gain live/guard "
                 "live/rot8 live/fast4 live/direct-or-csr edge8/active3"),
    "bases": ("apart/fast-pair offset/apart lane256/apart lanefit/lane256 lanefit/offset "
              "lanefit/fast-pair offset/fast-pair lanefit/join offset/join lanefit/direct-or-csr"),
    "pairtrap": ("guard/gain guard/graph graph/gain guard/active3 gain/active3 guard/direct-or-csr "
                  "guard/fast4 guard/rot8 gain/direct-or-csr active3/direct-or-csr"),
    "corpus128": ("active3/active1 active3/active2 active3/ops active3/direct-or-csr active3/fast4 "
                   "active3/rot8 active1/solo active1/direct-or-csr active2/match ops/match ops/direct-or-csr "
                   "space/ops match/greedy match/fast-pair fit/fast-tight join/fast-pair rot8/fast8 "
                   "active3/dense"),
    "hinge": ("fit/fast-tight fit/rot8 fit/byte fit/fixed fixed/room fit/room fit/fast8 fit/fast4 "
               "fit/direct-or-csr join/fit join/fast-pair join/match join/rot8 join/direct-or-csr"),
    "rotor": ("rot6/pos6 rot6/pair6 rot6/addr6 rot6/fast8 bulk6/rot6 ten6/rot6 tight6/rot6 tight6/pair6 "
               "rot7/pos7 rot7/pair7 rot7/addr7 rot7/fast8 bulk7/rot7 ten7/rot7 tight7/rot7 tight7/pair7 "
               "rot8/pos8 rot8/addr8 rot8/fast8 bulk8/rot8 ten8/rot8"),
    "hop": ("hop6/step6 pair6/lead6 pair6/hop6 lead6/step6 addr6/step6 "
            "hop4/step4 pair4/lead4 pair4/hop4 lead4/step4 addr4/step4 "
            "hop7/step7 pair7/lead7 pair7/hop7 lead7/step7 addr7/step7 "
            "lead8/step8 addr8/step8 step8/fast8 addr8/fast8 "
            "pair4/fast4 pair4/fast8 pair6/fast4 pair6/fast8 pair7/fast4 pair7/fast8"),
    "census": "gate/hash rules/hash bits/hash fan/bits gate/fan gate/bits unique/gate unique/hash",
    "stage23": ("chunk-one/one word-one/chunk-one reg-one/word-one reg-one/one "
                "chunk-dp/dp128 word-dp/chunk-dp reg-dp/word-dp reg-dp/dp128 "
                "reg-pred/pred24 reg-one/reg-pred reg-dp/reg-pred"),
    "switch23": ("one/block4 one/pred24 dp128/one dp128/block4 dp128/pred24 dp128/ell "
                 "dp128/direct-or-csr dp32/dp128 dp512/dp128"),
    "trios": ("third/pair ops/pair-ops ops/third space/ops safe/ops ops/solo ops/fast4 "
              "ops/fast8 ops/direct-or-csr"),
    "twins": ("fast4/lut4 fast8/lut8 fast-tight/tight fast-pair/pair match/fast-pair match/greedy "
              "match/bound rent/match match/fast-tight match/fast4 match/fast8 match/direct-or-csr"),
    "pascal": ("p8/half p8/broom p8/long p8/over8 p8/over10 p8/over12 p8/direct p8/mask8 "
               "p2/p8 p4/p8 p16/p8 p8-go/half-go"),
    "streams23": ("swap/rowlen branch/rowlen inline4/rowlen byte4/inline4 split4/byte4 "
                  "split4/swap swap/raw24 swap/ell swap/direct-or-csr inline4/block4 "
                  "go-fold4/go-raw go-fold8/go-raw go-fold4/go-orbit go-fold8/go-fold4"),
    "radii": ("code/zero code/step fit/code fit/step fit/zero vote/fit box/fit "
              "fit/lut8 fit/lut4 fit/tight"),
    "rows23": ("raw24/direct-or-csr raw24/ell pred24/raw24 block4/raw24 split4/raw24 "
               "orbit19/raw24 block4/pred24 split4/pred24 orbit19/split4"),
    "paint": ("paint16/plus16 paint12/plus12 pocket/pick16 paint12/paint16 "
              "paint16/pick16 paint12/pocket pick16/pick24"),
    "colex": "half/broom half/lookup half/short long/half half/tree half/star broom/path",
    "boundary": ("half/broom long/half half-turn/broom-turn long-turn/half-turn "
                 "broom-turn/broom half-turn/half long-turn/long"),
    "strips": ("peak/room tight/peak tight/room weave/tight pair/tight tight/lut8 "
               "tight/sign-code tight/lut4 pair/lut8 pair/direct-or-csr"),
    "routes": "both/fence both8/both both/front4 both/carry both8/probe8 both8/price2",
    "biaxis": "dual-i/left-r dual-i-work/left-work dual/ragged dual-work/ragged-work dual-i/quick-r",
    "layout": ("p32/p0 p64/p0 p128/p0 p0-shift/p0 p32-shift/p0-shift "
               "xor-code/xor-zero xor-code/xor-common xor-code/xor-step xor-alt/xor-code "
               "sign-code/sign-zero sign-code/lut8 xor-code/p32"),
    "fast": ("arm-pick24/pick24 arm-pick16/pick16 arm-paint16/paint16 arm-paint12/paint12 "
             "arm-pick24/direct-or-csr arm-pick16/direct-or-csr arm-paint16/direct-or-csr "
             "arm-paint12/direct-or-csr arm-paint16/arm-pick24 arm-paint16/arm-pick16 "
             "arm-paint12/arm-paint16 arm-pick16/arm-pick24"),
}
FOCUS["hold"] = FOCUS["book"]
FOCUS["reflectbatch"] = FOCUS["reflected"]
for _family in LANE_TRIALS:
    FOCUS[_family] = FOCUS["lanes"]

EXTRA = {"paint":"lut8/pick16 lut8/lut4 paint12/pick16"}
GATE = 1.05


def fmt(x):
    return "" if x is None else f"{x:.6f}"


def percentile95(a):
    return sorted(a)[ceil(len(a)*.95)-1]


def fold(x):
    return max(x,1/x)


def setup_copies(family, m):
    if family not in ("lanebatch","reflectbatch","trifold","shift48"):
        return 1
    require((65 if family=="lanebatch" else 32) <= m <= 4096, "batched rows")
    reps = 1
    while reps < 64 and reps*m < 2048:
        reps *= 2
    return reps


def normalize_setup(v, family, m):
    # Raw USB counters span the batch. All estimates and effects
    # downstream use the cost of one preparation, even for m=65.
    if family in ("lanebatch","reflectbatch","trifold","shift48"):
        count = setup_copies(family, m)
        v["setup_copies"] = count
        v["setup_us"] /= count
        v["setup_cycles"] /= count


def read_run(folder, cases, num):
    raw, info = paths(folder,num)
    meta = json.loads(info.read_text())
    require(meta["series"] == num and meta["family"] == folder.name and
            meta["checked"] == sum(len(c["methods"]) for c in cases) and
            meta["began"] < meta["ended"], "series identity")
    values = {}
    with gzip.open(raw,"rt",encoding="ascii") as f:
        reader = csv.reader(f)
        columns = header(folder.name)
        require(next(reader)==columns, "unknown columns")
        for row, job in zip_longest(reader, schedule(cases,num)):
            require(row is not None and job is not None and len(row)==len(columns), "incomplete table")
            pre,c,m = job
            require(row[:8]==list(map(str,pre)), "jumbled order")
            _,rnd,_,case,pair,flip,_,name = pre
            v = list(map(int,row[8:]))
            require(all(0<=x<2**32 for x in v) and
                    v[:8]==[c["tag"],m["id"],m["reps"],1,m["left"],m["work"],m["allocated"],c["m"]*4],
                    "unexpected layout")
            require(v[13:15]==v[20:22] and v[13]&0xff00fff0==0x4100b760 and v[14]!=0,
                    "unidentified ARM1176")
            require((v[12]|v[19])&~0x700==0,"unexpected PMU state")
            key = case,name,rnd,pair,flip
            require(key not in values,"duplicate measurement")
            values[key] = dict(zip(columns[8:],v))
            normalize_setup(values[key], folder.name, c["m"])
    require(meta["rows"] == len(values) == meta["checked"]*PASSES*PAIRS*2, "measurement count")
    return meta,values


def audit(num, values):
    rows = list(values.values())
    ids = {(v["product_midr"],v["product_cachetype"]) for v in rows}
    require(len(ids)==1,"mixed devices")
    cpu,cache = ids.pop()
    for v in rows:
        us = v["product_us"]
        v["short"] = us<2000
        v["overflow"] = v["product_flags"]!=0
        require(us>0 and (v["overflow"] or v["product_cycles"]>0), "empty timed call")
        v["mhz"] = v["product_cycles"]/us
        v["ns"] = 1000*us/v["reps"]
        v["cycles"] = v["product_cycles"]/v["reps"]
    clocks = [v["mhz"] for v in rows if not v["short"] and not v["overflow"]]
    require(clocks, "no usable frequency reference")
    freq = median(clocks)
    for v in rows:
        v["drift"] = abs(v["mhz"]/freq-1)>.02
        v["bad"] = v["short"] or v["overflow"] or v["drift"]
    problems = {k:sum(v[k] for v in rows) for k in ("short","overflow","drift","bad")}
    return dict(series=num, n=len(rows), midr=hex(cpu),cache=hex(cache),
                low_MHz=fmt(min(clocks)),median_MHz=fmt(freq),high_MHz=fmt(max(clocks)),
                **problems,setup_overflow=sum(bool(v["setup_flags"]) for v in rows))


def med(a):
    return median(a) if a else None


def individual(values, case, m, counter="access"):
    samples = [values[case,m["method"],i,j,o]
               for i in range(1,PASSES+1) for j in range(1,PAIRS+1) for o in (0,1)]
    good = [v for v in samples if not v["bad"]]
    return dict(ns=median(v["ns"] for v in samples),
                stable_ns=med([v["ns"] for v in good]),
                cycles=med([v["cycles"] for v in good]),
                **{counter:med([v["product_"+counter]/v["reps"] for v in good])},
                miss=med([v["product_miss"]/v["reps"] for v in good]),
                setup_us=med([v["setup_us"] for v in samples if not v["setup_flags"]]),
                valid=len(good))


def decide(ratios):
    if not ratios:
        return "held"
    if min(ratios)>GATE:
        return "faster"
    if max(ratios)<1/GATE:
        return "slower"
    return "held"


def paired(values, case, a, b):
    all_times, good_times, cycles = [], [], []
    by_round = [[] for _ in range(PASSES)]
    by_order = [[],[]]
    for i in range(1,PASSES+1):
        for j in range(1,PAIRS+1):
            va,vb = ([values[case,label,i,j,o] for o in (0,1)] for label in (a,b))
            ratio = [y["ns"]/x["ns"] for x,y in zip(va,vb)]
            both = sqrt(ratio[0]*ratio[1])
            all_times.append(both)
            if any(v["bad"] for v in va+vb):
                continue
            good_times.append(both)
            by_round[i-1].append(both)
            for o in (0,1):
                by_order[o].append(ratio[o])
            cycles.append(sqrt((vb[0]["cycles"]/va[0]["cycles"])*(vb[1]["cycles"]/va[1]["cycles"])))
    supported = len(good_times)>=6 and all(by_round)
    sub = [median(r) for r in by_round+by_order if r]
    state = decide([median(all_times),median(good_times),median(cycles)]) if supported else "held"
    if (state=="faster" and min(sub)<=1) or (state=="slower" and max(sub)>=1):
        state = "held"
    return dict(speed=median(all_times), stable=med(good_times), cycles=med(cycles),
                valid=len(good_times),rounds=sum(bool(v) for v in by_round),
                submin=min(sub,default=None),submax=max(sub,default=None),decision=state)

def labels(cases):
    family = cases[0]["family"]
    methods = [a["method"] for a in cases[0]["methods"]]
    seen = set()
    for group,listing in [("focus",FOCUS[family]),("extra",EXTRA.get(family,""))]:
        for pair in listing.split():
            a,b = pair.split("/")
            key = frozenset((a,b))
            require(a in methods and b in methods and len(key)==2 and key not in seen, "pair "+pair)
            seen.add(key)
            yield group,a,b
    if family=="paint":
        for a in methods:
            if a.endswith("-go"):
                yield "control",a[:-3],a
                seen.add(frozenset((a,a[:-3])))
    for b,a in combinations(methods,2):
        if frozenset((a,b)) not in seen:
            yield "other",a,b


def setup_audit(values):
    # The reference comes from the long product samples, independently
    # of whether short conversions are valid. Require positive time for
    # clock checks, but keep a missing measurement as a held comparison.
    freq = median(v["mhz"] for v in values.values() if not v["short"] and not v["overflow"])
    short = drift = bad = 0
    for v in values.values():
        us,cycles = v["setup_us"],v["setup_cycles"]
        brief = us*v.get("setup_copies",1)<200
        moved = us>0 and abs(cycles/us/freq-1)>.02
        short += brief
        drift += moved
        v["setup_bad"] = bool(brief or moved or v["setup_flags"])
        bad += v["setup_bad"]
    return dict(setup_short=short,setup_drift=drift,setup_bad=bad)


def setup_pairs(cases,runs,eligible,family="stage23"):
    # One conversion, no division by the product repetition count.
    series = [{key:dict(ns=1000*v["setup_us"],cycles=v["setup_cycles"],bad=v["setup_bad"])
               for key,v in run.items()} for run in runs]
    for item in cases:
        case = item["case"]
        book = {m["method"]:m for m in item["methods"]}
        for pair in FOCUS[family].split():
            a,b = pair.split("/")
            row = dict(case=case,m=item["m"],method=a,reference=b,
                       left_B=book[a]["left"],reference_left_B=book[b]["left"],
                       arena_B=book[a]["allocated"],reference_arena_B=book[b]["allocated"])
            verdicts = set()
            for j,samples in enumerate(series,1):
                data = [[samples[case,label,r,p,o] for r in range(1,PASSES+1)
                         for p in range(1,PAIRS+1) for o in (0,1)] for label in (a,b)]
                if any(not v["ns"] for group in data for v in group):
                    metrics = dict(speed=None,stable=None,cycles=None,valid=0,rounds=0,
                                   submin=None,submax=None,decision="held")
                else:
                    metrics = paired(samples,case,a,b)
                verdicts.add(metrics["decision"])
                for k,group in zip(("us","ref_us"),data):
                    metrics[k] = med([v["ns"]/1000 for v in group if not v["bad"]])
                append_series(row,metrics,j)
            row["result"] = verdicts.pop() if eligible and len(verdicts)==1 else "held"
            yield row


def checks(family,cases,series,values):
    clock = audit(series,values)
    ratios = []
    if family=="paint":
        for c in cases:
            methods = {m["method"]:m for m in c["methods"]}
            for group,a,b in labels(cases):
                if group=="control":
                    require(methods[b]["insns"]==methods[a]["insns"]+35, "control changed")
                    ratios.append(fold(paired(values,c["case"],a,b)["speed"]))
        require(len(ratios)==126,"negative controls")
    p95 = percentile95(ratios) if ratios else None
    if family in SETUP_FAMILIES:
        clock.update(setup_audit(values))
    flags = max(clock["bad"],clock.get("setup_bad",0))
    return dict(clock, control_n=len(ratios),control_p95=fmt(p95),
                repeat=int(flags*100>=15*clock["n"] or bool(p95 and p95>GATE)))


def append_series(row,d,series):
    for k,v in d.items():
        row[k+str(series)] = fmt(v) if v is None or isinstance(v,float) else v


def analyze(cases, runs, eligible):
    details, comparisons, totals = [], [], []
    by_pair = defaultdict(list)
    speeds = defaultdict(list)
    for case in cases:
        name = case["case"]
        book = {m["method"]:m for m in case["methods"]}
        per = {}
        base = dict(case=name, m=case["m"], k=case["k"])
        for label,m in book.items():
            row = dict(base, method=label, left_B=m["left"], work_B=m["work"],
                       reps=m["reps"], insns=m["insns"])
            if case["family"] in INTEGRATED:
                row["arena_B"] = m["allocated"]
            for i,v in enumerate(runs,1):
                per[label,i] = individual(v,name,m,event0(case["family"]))
                append_series(row,per[label,i],i)
            details.append(row)
        for group,a,b in labels(cases):
            code = group,a,b
            insns = book[b]["insns"]/book[a]["insns"]
            expected = decide([insns])
            row = dict(base, group=group, method=a,reference=b,insn_ratio=fmt(insns),insn_decision=expected)
            states = set()
            for i,v in enumerate(runs,1):
                metrics = paired(v,name,a,b)
                states.add(metrics["decision"])
                speeds[code,i].append(metrics["speed"])
                x,y = per[a,i],per[b,i]
                paid = ""
                if (case["family"] not in INTEGRATED and None not in (x["setup_us"],y["setup_us"]) and y["ns"]>x["ns"] and
                        metrics["decision"]=="faster"):
                    paid = max(1,1+floor(1000*(x["setup_us"]-y["setup_us"])/(y["ns"]-x["ns"])))
                append_series(row,dict(metrics,first_win=paid),i)
            result = states.pop() if eligible and len(states)==1 else "held"
            reverse = {result,expected}=={"faster","slower"}
            row.update(result=result,reversal=int(reverse))
            comparisons.append(row)
            by_pair[code].append(row)
    for key,records in by_pair.items():
        group,a,b = key
        total = dict(group=group,method=a,reference=b,n=len(records),
                     insn_ratio=fmt(median([int(next(r["insns"] for r in c["methods"] if r["method"]==b)) /
                                            int(next(r["insns"] for r in c["methods"] if r["method"]==a))
                                            for c in cases])))
        for i in range(1,len(runs)+1):
            total["speed"+str(i)] = fmt(median(speeds[key,i]))
        for decision in ("faster","slower","held"):
            total[decision] = sum(r["result"]==decision for r in records)
        total["reversals"] = sum(r["reversal"] for r in records)
        totals.append(total)
    return details, comparisons, totals


def run(family, check):
    folder = BASE/family
    cases = [c for c in inventory(offline=True,suite=suite_for(family)) if c["family"]==family]
    count = 4 if any(p.exists() for i in (3,4) for p in paths(folder,i)) else 2
    runs,clocks = [],[]
    identity = set()
    end = ""
    for i in range(1,count+1):
        meta,values = read_run(folder,cases,i)
        require(meta["began"]>=end,"overlapping runs")
        end = meta["ended"]
        runs.append(values)
        stats = checks(family,cases,i,values)
        clocks.append(stats)
        identity.add((meta["sha256"],meta["roster"],stats["midr"],stats["cache"]))
        print(i,stats)
    require(len(identity)==1,"image or board changed")
    needed = any(x["repeat"] for x in clocks[:2])
    eligible = not needed or count==4
    report = analyze(cases,runs,eligible)
    for name,rows in zip(("clock","timings","paired","summary"),(clocks,*report)):
        output(folder/(name+".csv"),rows,check)
    if family in SETUP_FAMILIES:
        output(folder/"setup_pairs.csv",setup_pairs(cases,runs,eligible,family),check)
    require(eligible, "additional pair required, all results withheld")
    return cases,runs


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("family",choices=NAMES)
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    run(args.family,args.check)
