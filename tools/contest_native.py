"""Preflight or time the exact native contest. One process at a time."""
import argparse
import csv
import gzip
import hashlib
import io
import os
from pathlib import Path
import random
import subprocess
import sys

from armprobe.report import require
import chain_native as cn
import contest_common as cm
import factor_inputs
import single
import scan_common as sc
import raw_common as rc
import joint_common as jc
import scale_common as sg
import cut_common as cc
import share_common as sh
import price_common as pr
import offer_common as oc
import bag_common as bg
import mixbag_common as mb
import guard_common as gd
import cursor_common as cu
import row_order
import row_shared
import row_public
import row_groups
import row_compact
import row_match
import row_holdout
import row_bands
import row_fragments
import row_intervals
import row_shapes
import row_triples
import row_triple_grid
import row_windows
import row_rivals
import row_offsets
import row_used
import row_fresh
import row_phases
import row_union
import row_few
import row_pivot
import row_bitstream
import row_gpr
import row_wrap
import row_rounded
import row_projection
import row_holes
import row_verified
import row_coltree
import row_recut
import row_livecut
import row_cartesian
import row_digits
import row_axis
import row_radix
import row_fold
import row_ragged
import row_inside
import row_biaxis
import row_biguard
import row_streams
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
import row_tail
import row_compactcut
import row_blockfix
import row_suffix
import row_code16
import row_joint
import row_lineage
import row_states
import row_spans
import row_mobility
import row_emit
import row_residue
import row_join
import row_repair
import row_width
import row_split
import row_grid
import row_aligned
import row_quota
import row_series
import row_locality
import row_eleven
import row_focus
import row_nested
import row_ten
import row_adjacent
import row_horizon
import row_circle
import row_circle_ten
import row_transfer
import row_four_lookup
import row_lookup

HORIZONS = row_horizon.MODES | {"row-part-series": row_fragments.Series(),
                               "row-circle-pack": row_circle.Pack(), "row-circle-series": row_circle.Series(),
                               "row-circle-ten-pack": row_circle_ten.Pack(),
                               "row-quartet-pack": row_four_lookup.Pack(),
                               "row-lookup-pack": row_lookup.Pack(), "row-lookup-series": row_lookup.Series()}

PROGRAM = cm.ROOT/"build"/"contest"
SEEDS = {"contest": 26214401, "scans": 52428801, "rebase": 104857601, "raw": 209715201,
         "joint": 419430401, "scale": 838860801, "cut": 3355443201, "share": 6710886401,
         "price": 26843545601, "offers": 107374182401, "bag": 214748364801, "mixbag": 214748365001,
         "guard": 214748365201, "cursor": 214748365601}
# SEEDS is also the historical roster used by the joint ARM/native audits.
# The row-order studies use a different guest format and their own clock audit.
TIMED_SEEDS = SEEDS | {"row-order": 214748366001, "row-shared": 214748366401, "row-public": 214748366801,
                       "row-groups": 214748367201, "row-compact": 214748367601, "row-spread": 214748368001,
                       "row-match": 214748368401, "row-quota": 214748368801, "row-series": 214748369201,
                       "row-locality": 214748369601, "row-eleven": 214748370001,
                       "row-pack": 214748370401, "row-24": 214748370801, "row-nested": 214748371201,
                       "row-ten": 214748371601, "row-adjacent": 214748372001,
                       "row-adj-pack": 214748372401, "row-adj-short": 214748372801,
                       "row-adj-long": 214748373201, "row-adj-gap": 214748373601,
                       "row-adj-nine": 214748374001, "row-circle": 214748374401,
                       "row-circle-pack": 214748374801, "row-circle-series": 214748375201,
                       "row-circle-ten": 214748375601, "row-circle-ten-pack": 214748376001,
                       "row-transfer": 214748376401, "row-dual": 214748376801,
                       "row-quartet": 214748377201, "row-quartet-pack": 214748377601,
                       "row-lookup-pack": 214748378001, "row-lookup-series": 214748378401, "row-holdout": 214748378801,
                       "row-bands": 214748379201, "row-bands-pack": 214748379601,
                       "row-band-fast": 214748380001, "row-band-build": 214748380401,
                       "row-fragments": 214748380801, "row-fragments-pack": 214748381201,
                       "row-grid": 214748381601, "row-part-series": 214748382001,
                       "row-aligned": 214748382401, "row-intervals": 214748382801,
                       "row-interval-grid": 214748383201, "row-interval-pack": 214748383601,
                       "row-shapes": 214748384001, "row-shape-grid": 214748384401, "row-shape-pack": 214748384801,
                       "row-triples": 214748385201, "row-triple-pack": 214748385601, "row-triple-parts": 214748386001,
                       "row-triple-grid": 214748386401, "row-windows": 214748386801, "row-window-pack": 214748387201,
                       "row-rivals": 214748387601, "row-rival-pack": 214748388001,
                       "row-split": 214748388401, "row-split-pack": 214748388801,
                       "row-offsets": 214748389201, "row-offset-pack": 214748389601,
                       "row-used": 214748390001, "row-used-pack": 214748390401,
                       "row-fresh": 214748390801, "row-fresh-pack": 214748391201,
                       "row-phases": 214748391601, "row-phase-pack": 214748392001,
                       "row-union": 214748392401, "row-union-pack": 214748392801,
                       "row-few": 214748393201, "row-few-pack": 214748393601,
                       "row-pivot": 214748394001, "row-pivot-pack": 214748394401,
                       "row-bitstream": 214748394801, "row-bitstream-pack": 214748395201,
                       "row-gpr": 214748395601, "row-wrap": 214748396001,
                       "row-rounded": 214748396401, "row-rounded-pack": 214748396801,
                       "row-projection": 214748397201, "row-projection-pack": 214748397601,
                       "row-holes": 214748398001, "row-holes-pack": 214748398401,
                       "row-verified": 214748398801, "row-verified-pack": 214748399201,
                       "row-compactcut-pack": 214748411801, "row-listcut-pack": 214748412201,
                       "row-livecut": 214748412601, "row-livecut-pack": 214748413001,
                       "row-cartesian": 214748413401, "row-cartesian-pack": 214748413801,
                       "row-digits": 214748414201, "row-digits-pack": 214748414601,
                       "row-axis": 214748415001, "row-axis-pack": 214748415401,
                       "row-radix": 214748415801, "row-radix-pack": 214748416201,
                       "row-fold-pack": 214748416601,
                       "row-ragged": 214748417001, "row-ragged-pack": 214748417401,
                       "row-tail": 214748417801, "row-tail-pack": 214748418201,
                       "row-inside": 214748418601, "row-inside-pack": 214748419001,
                       "row-biaxis": 214748419401, "row-biaxis-pack": 214748419801,
                       "row-biguard-pack": 214748420201,
                       "row-streams": 214748420601, "row-streams-pack": 214748421001,
                       "row-colex": 214748421401, "row-colex-pack": 214748421801,
                       "row-mirror": 214748423001, "row-mirror-pack": 214748423401,
                       "row-shelf": 214748424601, "row-shelf-pack": 214748425001,
                       "row-overlay": 214748425401, "row-overlay-pack": 214748425801,
                       "row-translate": 214748422201, "row-translate-pack": 214748422601,
                       "row-priced": 214748423801, "row-priced-pack": 214748424201,
                       "row-fence": 214748426201, "row-fence-pack": 214748426601,
                       "row-paint": 214748428601, "row-paint-pack": 214748429001,
                       "row-routes": 214748427801, "row-routes-pack": 214748428201,
                       "row-partial": 214748427001, "row-partial-pack": 214748427401,
                       "row-recut": 214748411001, "row-recut-pack": 214748411401,
                       "row-coltree": 214748410001, "row-coltree-pack": 214748410401,
                       "row-blockfix": 214748409201, "row-blockfix-pack": 214748409601,
                       "row-suffix": 214748408401, "row-suffix-pack": 214748408801,
                       "row-code16": 214748407601, "row-code16-pack": 214748408001,
                       "row-joint": 214748406801, "row-joint-pack": 214748407201,
                       "row-lineage": 214748406001, "row-lineage-pack": 214748406401,
                       "row-states": 214748405201, "row-states-pack": 214748405601,
                       "row-spans": 214748404401, "row-spans-pack": 214748404801,
                       "row-mobility": 214748403601, "row-mobility-pack": 214748404001,
                       "row-emit": 214748402801, "row-emit-pack": 214748403201,
                       "row-residue": 214748402001, "row-residue-pack": 214748402401,
                       "row-join": 214748401201, "row-join-pack": 214748401601,
                       "row-repair": 214748400401, "row-repair-pack": 214748400801,
                       "row-width": 214748399601, "row-width-pack": 214748400001}
HOLDOUT = {"row-holdout": row_holdout, "row-bands": row_bands, "row-bands-pack": row_bands.Pack(),
           "row-fragments": row_fragments, "row-fragments-pack": row_fragments.Pack(),
           "row-intervals": row_intervals, "row-interval-pack": row_intervals.Pack(),
           "row-shapes": row_shapes, "row-shape-pack": row_shapes.Pack(),
           "row-triples": row_triples, "row-triple-pack": row_triples.Pack(), "row-triple-parts": row_triples.Parts(),
           "row-split": row_split, "row-split-pack": row_split.Pack(),
           "row-band-fast": row_bands.Fast(False), "row-band-build": row_bands.Fast(True)}
ROW_CUSTOM = {**HOLDOUT, "row-grid": row_grid, "row-aligned": row_aligned, "row-quartet": row_four_lookup,
              "row-triple-grid": row_triple_grid,
              "row-windows": row_windows, "row-window-pack": row_windows.Pack(),
              "row-rivals": row_rivals, "row-rival-pack": row_rivals.Pack(),
              "row-offsets": row_offsets, "row-offset-pack": row_offsets.Pack(),
              "row-used": row_used, "row-used-pack": row_used.Pack(),
              "row-fresh": row_fresh, "row-fresh-pack": row_fresh.Pack(),
              "row-phases": row_phases, "row-phase-pack": row_phases.Pack(),
              "row-union": row_union, "row-union-pack": row_union.Pack(),
              "row-few": row_few, "row-few-pack": row_few.Pack(),
              "row-pivot": row_pivot, "row-pivot-pack": row_pivot.Pack(),
              "row-bitstream": row_bitstream, "row-bitstream-pack": row_bitstream.Pack(),
              "row-gpr": row_gpr, "row-wrap": row_wrap,
              "row-rounded": row_rounded, "row-rounded-pack": row_rounded.Pack(),
              "row-projection": row_projection, "row-projection-pack": row_projection.Pack(),
              "row-holes": row_holes, "row-holes-pack": row_holes.Pack(),
              "row-verified": row_verified, "row-verified-pack": row_verified.Pack(),
              "row-compactcut-pack": row_compactcut.Pack(), "row-listcut-pack": row_compactcut.ListPack(),
              "row-livecut": row_livecut, "row-livecut-pack": row_livecut.Pack(),
              "row-cartesian": row_cartesian, "row-cartesian-pack": row_cartesian.Pack(),
              "row-digits": row_digits, "row-digits-pack": row_digits.Pack(),
              "row-axis": row_axis, "row-axis-pack": row_axis.Pack(),
              "row-radix": row_radix, "row-radix-pack": row_radix.Pack(),
              "row-fold-pack": row_fold,
              "row-ragged": row_ragged, "row-ragged-pack": row_ragged.Pack(),
              "row-inside": row_inside, "row-inside-pack": row_inside.Pack(),
              "row-biaxis": row_biaxis, "row-biaxis-pack": row_biaxis.Pack(),
              "row-biguard-pack": row_biguard,
              "row-streams": row_streams, "row-streams-pack": row_streams.Pack(),
              "row-colex": row_colex, "row-colex-pack": row_colex.Pack(),
              "row-mirror": row_mirror, "row-mirror-pack": row_mirror.Pack(),
              "row-shelf": row_shelf, "row-shelf-pack": row_shelf.Pack(),
              "row-overlay": row_overlay, "row-overlay-pack": row_overlay.Pack(),
              "row-translate": row_translate, "row-translate-pack": row_translate.Pack(),
              "row-priced": row_priced, "row-priced-pack": row_priced.Pack(),
              "row-fence": row_fence, "row-fence-pack": row_fence.Pack(),
              "row-paint": row_paint, "row-paint-pack": row_paint.Pack(),
              "row-routes": row_routes, "row-routes-pack": row_routes.Pack(),
              "row-partial": row_partial, "row-partial-pack": row_partial.Pack(),
              "row-tail": row_tail, "row-tail-pack": row_tail.Pack(),
              "row-recut": row_recut, "row-recut-pack": row_recut.Pack(),
              "row-coltree": row_coltree, "row-coltree-pack": row_coltree.Pack(),
              "row-blockfix": row_blockfix, "row-blockfix-pack": row_blockfix.Pack(),
              "row-suffix": row_suffix, "row-suffix-pack": row_suffix.Pack(),
              "row-code16": row_code16, "row-code16-pack": row_code16.Pack(),
              "row-joint": row_joint, "row-joint-pack": row_joint.Pack(),
              "row-lineage": row_lineage, "row-lineage-pack": row_lineage.Pack(),
              "row-states": row_states, "row-states-pack": row_states.Pack(),
              "row-spans": row_spans, "row-spans-pack": row_spans.Pack(),
              "row-mobility": row_mobility, "row-mobility-pack": row_mobility.Pack(),
              "row-emit": row_emit, "row-emit-pack": row_emit.Pack(),
              "row-residue": row_residue, "row-residue-pack": row_residue.Pack(),
              "row-join": row_join, "row-join-pack": row_join.Pack(),
              "row-repair": row_repair, "row-repair-pack": row_repair.Pack(),
              "row-width": row_width, "row-width-pack": row_width.Pack(),
              "row-interval-grid": row_intervals, "row-shape-grid": row_shapes,
              "row-dual": row_transfer.Dual(), "row-transfer": row_transfer, "row-circle-ten": row_circle_ten,
              "row-circle": row_circle, "row-quota": row_quota, "row-series": row_series, "row-locality": row_locality,
              "row-eleven": row_eleven, "row-nested": row_nested, "row-ten": row_ten, "row-adjacent": row_adjacent,
              "row-pack": row_focus.Focus("row-pack"), "row-24": row_focus.Focus("row-24"),
              **HORIZONS}
ROW_COHORT = {**dict.fromkeys(HOLDOUT, "all15"), "row-quartet": "all15",
              "row-triple-grid": "all36",
              "row-windows": "all27", "row-window-pack": "all27",
              "row-rivals": "all27", "row-rival-pack": "all27",
              "row-offsets": "all27", "row-offset-pack": "all27",
              "row-used": "all27", "row-used-pack": "all27",
              "row-fresh": "all40", "row-fresh-pack": "all40",
              "row-phases": "all40", "row-phase-pack": "all40",
              "row-union": "all36", "row-union-pack": "all36",
              "row-few": "all6", "row-few-pack": "all6",
              "row-pivot": "all36", "row-pivot-pack": "all36",
              "row-bitstream": "all36", "row-bitstream-pack": "all36",
              "row-gpr": "all36", "row-wrap": "all36",
              "row-rounded": "all36", "row-rounded-pack": "all36",
              "row-projection": "all35", "row-projection-pack": "all35",
              "row-holes": "all21", "row-holes-pack": "all21",
              "row-verified": "all35", "row-verified-pack": "all35",
              "row-compactcut-pack": "all12", "row-listcut-pack": "all18",
              "row-livecut": "all24", "row-livecut-pack": "all24",
              "row-cartesian": "all12", "row-cartesian-pack": "all12",
              "row-digits": "all13", "row-digits-pack": "all13",
              "row-axis": "all13", "row-axis-pack": "all13",
              "row-radix": "all15", "row-radix-pack": "all15", "row-fold-pack": "all6",
              "row-ragged": "all12", "row-ragged-pack": "all12",
              "row-inside": "all14", "row-inside-pack": "all14",
              "row-biaxis": "all14", "row-biaxis-pack": "all14", "row-biguard-pack": "all8",
              "row-streams": "all16", "row-streams-pack": "all10",
              "row-colex": "all19", "row-colex-pack": "all19",
              "row-mirror": "all19", "row-mirror-pack": "all19",
              "row-shelf": "all15", "row-shelf-pack": "all15",
              "row-overlay": "all19", "row-overlay-pack": "all19",
              "row-translate": "all18", "row-translate-pack": "all18",
              "row-priced": "all15", "row-priced-pack": "all15",
              "row-fence": "all13", "row-fence-pack": "all13",
              "row-paint": "all18", "row-paint-pack": "all18",
              "row-routes": "all14", "row-routes-pack": "all14",
              "row-partial": "all15", "row-partial-pack": "all15",
              "row-tail": "all12", "row-tail-pack": "all12",
              "row-recut": "all16", "row-recut-pack": "all16",
              "row-coltree": "all16", "row-coltree-pack": "all16",
              "row-blockfix": "all14", "row-blockfix-pack": "all14",
              "row-suffix": "all12", "row-suffix-pack": "all12",
              "row-code16": "all14", "row-code16-pack": "all14",
              "row-joint": "all16", "row-joint-pack": "all16",
              "row-lineage": "all24", "row-lineage-pack": "all24",
              "row-states": "all14", "row-states-pack": "all14",
              "row-spans": "all88", "row-spans-pack": "all88",
              "row-mobility": "all88", "row-mobility-pack": "all88",
              "row-emit": "all40", "row-emit-pack": "all40",
              "row-residue": "all64", "row-residue-pack": "all64",
              "row-join": "all24", "row-join-pack": "all24",
              "row-repair": "all64", "row-repair-pack": "all64",
              "row-width": "all7", "row-width-pack": "all7",
              "row-dual": "all15", "row-transfer": "all15", "row-circle-ten": "all15",
              "row-circle": "all15", "row-public": "all24", "row-groups": "all15", "row-compact": "all19",
              "row-spread": "all19", "row-match": "all15", "row-quota": "all15",
              "row-series": "all2", "row-locality": "all15", "row-eleven": "all15", "row-pack": "all2", "row-24": "all2",
              "row-nested": "all15", "row-ten": "all15", "row-adjacent": "all15",
              **dict.fromkeys(HORIZONS, "all2"), "row-part-series": "all3", "row-grid": "all24",
              "row-aligned": "all48", "row-interval-grid": "all24", "row-shape-grid": "all24"}
ROW_MODES = ("row-order", "row-shared", *ROW_COHORT)
DIRECT = {"raw": rc, "joint": jc, "scale": sg, "cut": cc, "share": sh, "price": pr, "offers": oc, "bag": bg,
          "mixbag": mb, "guard": gd, "cursor": cu}
PAIRS, WINDOWS = 6, 4
HEADER = ("start pair pass position method reps wall_ns cpu_ns probe_reps pre_ns post_ns thread_ns "
          "case mode order_seed m k n products inputs answer left_B work_B groups cap goarch").split()


def names(mode, native=True):
    if mode in ROW_CUSTOM:
        return ROW_CUSTOM[mode].NAMES
    if mode == "row-match":
        return row_match.NAMES
    if mode == "row-spread":
        return row_compact.SPREAD_NAMES
    if mode == "row-compact":
        return row_compact.NAMES
    if mode == "row-groups":
        return row_groups.NAMES
    if mode == "row-public":
        return row_public.NAMES
    if mode == "row-shared":
        return row_shared.NAMES+tuple("restore-"+key for key in row_shared.NAMES)
    if mode == "row-order":
        if not native:
            return row_order.NAMES
        return (("dense",)+row_order.NAMES+("csr3",)
                +tuple("restore-"+key for key in row_order.NAMES[2:]))
    if mode in DIRECT:
        guest = {"raw": rc.raw.NAMES, "joint": jc.joint.NAMES, "scale": sg.scale.NAMES,
                 "cut": cc.cut.NAMES, "share": sh.share.NAMES, "price": pr.price.NAMES,
                 "offers": oc.offers.NAMES, "bag": bg.bag.NAMES, "mixbag": mb.mixbag.NAMES,
                 "guard": gd.guard.NAMES,
                 "cursor": cu.cursor.COMMON if native else cu.cursor.NAMES}[mode]
        if native and mode == "mixbag":
            guest += mb.ADDED
        return guest+(rc.EXTRA if native else ())
    if mode == "contest":
        return cm.NAMES if native else cm.contest.NAMES
    return sc.names(mode, native)


def comparisons(mode, native=True):
    if mode in ROW_CUSTOM:
        return ROW_CUSTOM[mode].PAIRS
    if mode == "row-match":
        return row_match.PAIRS
    if mode == "row-spread":
        return row_compact.SPREAD_PAIRS
    if mode == "row-compact":
        return row_compact.PAIRS
    if mode == "row-groups":
        return row_groups.PAIRS
    if mode == "row-public":
        return row_public.PAIRS
    if mode == "row-shared":
        pairs = [(x, y) for i, x in enumerate(row_shared.NAMES) for y in row_shared.NAMES[:i]]
        return pairs+[("restore-"+x, "restore-"+y) for x, y in pairs]
    if mode == "row-order":
        pairs = [("tuned", key) for key in ("span", "natural", "free", "gather", "replay")]
        pairs += [("free", "fixed"), ("replay", "span"), ("natural", "span"), ("fixed", "span")]
        controls = ("csr", "right-paired-8")+(("dense", "csr3") if native else ())
        return (pairs + [("restore-"+a, "restore-"+b) for a, b in pairs]
                + [("tuned", key) for key in controls])
    if mode in DIRECT:
        return DIRECT[mode].comparisons(native)
    if mode == "contest":
        return cm.comparisons(native)
    return sc.comparisons(mode, native)


def archive(mode, write=False):
    if mode in ("row-livecut", "row-livecut-pack"):
        return row_livecut.archive(write)
    if mode in ("row-cartesian", "row-cartesian-pack"):
        return row_cartesian.archive(write)
    if mode in ("row-digits", "row-digits-pack"):
        return row_digits.archive(write)
    if mode in ("row-axis", "row-axis-pack"):
        return row_axis.archive(write)
    if mode in ("row-ragged", "row-ragged-pack"):
        return row_ragged.archive(write)
    if mode in ("row-tail", "row-tail-pack"):
        return row_tail.archive(write)
    if mode in ("row-translate", "row-translate-pack"):
        return row_translate.archive(write)
    if mode in ("row-priced", "row-priced-pack"):
        return row_priced.archive(write)
    if mode in ("row-fence", "row-fence-pack"):
        return row_fence.archive(write)
    if mode in ("row-paint", "row-paint-pack"):
        return row_paint.archive(write)
    if mode in ("row-routes", "row-routes-pack"):
        return row_routes.archive(write)
    if mode in ("row-partial", "row-partial-pack"):
        return row_partial.archive(write)
    if mode in ("row-colex", "row-colex-pack"):
        return row_colex.archive(write)
    if mode in ("row-mirror", "row-mirror-pack"):
        return row_mirror.archive(write)
    if mode in ("row-shelf", "row-shelf-pack"):
        return row_shelf.archive(write)
    if mode in ("row-overlay", "row-overlay-pack"):
        return row_overlay.archive(write)
    if mode in ("row-streams", "row-streams-pack"):
        return row_streams.archive(write)
    if mode in ("row-biaxis", "row-biaxis-pack", "row-biguard-pack"):
        return row_biaxis.archive(write)
    if mode in ("row-inside", "row-inside-pack"):
        return row_inside.archive(write)
    if mode in ("row-radix", "row-radix-pack", "row-fold-pack"):
        return row_radix.archive(write)
    if mode in ("row-recut", "row-recut-pack", "row-compactcut-pack", "row-listcut-pack"):
        return row_recut.archive(write)
    if mode in ("row-coltree", "row-coltree-pack"):
        return row_coltree.archive(write)
    if mode in ("row-blockfix", "row-blockfix-pack"):
        return row_blockfix.archive(write)
    if mode in ("row-suffix", "row-suffix-pack"):
        return row_suffix.archive(write)
    if mode in ("row-code16", "row-code16-pack"):
        return row_code16.archive(write)
    if mode in ("row-joint", "row-joint-pack"):
        return row_joint.archive(write)
    if mode in ("row-lineage", "row-lineage-pack"):
        return row_lineage.archive(write)
    if mode in ("row-states", "row-states-pack"):
        return row_states.archive(write)
    if mode in ("row-spans", "row-spans-pack"):
        return row_spans.archive(write)
    if mode in ("row-mobility", "row-mobility-pack"):
        return row_mobility.archive(write)
    if mode in ("row-emit", "row-emit-pack"):
        return row_emit.archive(write)
    if mode in ("row-residue", "row-residue-pack"):
        return row_residue.archive(write)
    if mode in ("row-join", "row-join-pack"):
        return row_join.archive(write)
    if mode in ("row-repair", "row-repair-pack"):
        return row_repair.archive(write)
    if mode in ("row-width", "row-width-pack"):
        return row_width.archive(write)
    if mode in ("row-verified", "row-verified-pack"):
        return row_verified.archive(write)
    if mode in ("row-holes", "row-holes-pack"):
        return row_holes.archive(write)
    if mode in ("row-projection", "row-projection-pack"):
        return row_projection.archive(write)
    if mode in ("row-rounded", "row-rounded-pack"):
        return row_rounded.archive(write)
    if mode == "row-wrap":
        return row_wrap.archive(write)
    if mode == "row-gpr":
        return row_gpr.archive(write)
    if mode in ("row-bitstream", "row-bitstream-pack"):
        return row_bitstream.archive(write)
    if mode in ("row-pivot", "row-pivot-pack"):
        return row_pivot.archive(write)
    if mode in ("row-few", "row-few-pack"):
        return row_few.archive(write)
    if mode in ("row-union", "row-union-pack"):
        return row_union.archive(write)
    if mode in ("row-phases", "row-phase-pack"):
        return row_phases.archive(write)
    if mode in ("row-fresh", "row-fresh-pack"):
        return row_fresh.archive(write)
    if mode in ("row-used", "row-used-pack"):
        return row_used.archive(write)
    if mode in ("row-windows", "row-window-pack", "row-rivals", "row-rival-pack",
                "row-offsets", "row-offset-pack"):
        return row_windows.archive(write)
    if mode == "row-triple-grid":
        return row_triple_grid.archive(write)
    if mode == "row-aligned":
        return row_aligned.archive(write)
    if mode in ("row-grid", "row-interval-grid", "row-shape-grid"):
        return row_grid.archive(write)
    if mode == "row-part-series":
        return row_fragments.Series.archive(write)
    if mode in HOLDOUT:
        return row_holdout.archive(write)
    if mode in ("row-series", "row-pack", "row-24") or mode in HORIZONS:
        return row_series.archive(write)
    if mode in ("row-match", "row-quota", "row-locality", "row-eleven", "row-nested", "row-ten", "row-adjacent", "row-circle", "row-circle-ten", "row-transfer", "row-dual", "row-quartet"):
        return row_match.archive(write)
    if mode in ("row-compact", "row-spread"):
        return row_compact.archive(write, mode == "row-spread")
    if mode == "row-groups":
        return row_groups.archive(write)
    if mode == "row-public":
        return row_public.archive(write)
    if mode in ("row-order", "row-shared"):
        if write:
            sc.archive("scans", True)
        refs = sc.read_controls()
        if write and mode == "row-shared":
            row_shared.unpack(refs)
        return refs
    if mode in DIRECT:
        return DIRECT[mode].archive(write)
    return cm.archive(write) if mode == "contest" else sc.archive(mode, write)


def check_plans(mode, refs, plans):
    if mode in ROW_CUSTOM:
        ROW_CUSTOM[mode].check_plans(refs, plans)
        return
    if mode == "row-match":
        row_match.check_plans(refs, plans)
        return
    if mode in ("row-compact", "row-spread"):
        row_compact.check_plans(refs, plans, mode == "row-spread")
        return
    if mode == "row-groups":
        row_groups.check_plans(refs, plans)
        return
    if mode == "row-public":
        row_public.check_plans(refs, plans)
        return
    if mode == "row-shared":
        layouts = {}
        for rel in ("qemu.csv", "arm-optimum/qemu.csv", "balanced/qemu.csv"):
            with (row_order.REPORT/rel).open() as stream:
                for r in csv.DictReader(stream):
                    if r["phase"] == "full":
                        layouts[r["case"], r["method"]] = r
        for name, plan in plans.items():
            partial = 16*int(refs[name]["classes"])
            work = 4*((int(refs[name]["k"])+15) & ~15)+partial
            for method in row_shared.NAMES:
                r = layouts[name, method]
                require(plan[method] == (int(r["bytes"]), work), name+": "+method+" full")
                require(plan["restore-"+method] == (int(r["ref_B"]), partial), name+": "+method+" restore")
        return
    if mode == "row-order":
        with (row_order.REPORT/"qemu.csv").open() as stream:
            layouts = {(r["case"], r["method"]): r for r in csv.DictReader(stream)
                       if r["phase"] == "full"}
        for name, plan in plans.items():
            r = refs[name]
            m, k, nnz, classes = (int(r[key]) for key in ("m", "k", "nnz", "classes"))
            stride = (k+15) & ~15
            require(plan["dense"] == (m*stride, 4*stride), "row-order dense")
            require(plan["csr3"] == (3*nnz+4*m*((k+65535)//65536), 0), "row-order CSR3")
            for key in row_order.NAMES:
                x = layouts[name, key]
                work = 0 if key == "csr" else 4*stride
                if key in row_order.NAMES[2:]:
                    work += 16*classes
                    require(plan["restore-"+key] == (int(x["ref_B"]), 16*classes),
                            name+": different "+key+" reference plan")
                require(plan[key] == (int(x["bytes"]), work), name+": different "+key+" layout")
        return
    expected = cm.expected(refs) if mode == "contest" else sc.read_controls() if mode == "scans" else None
    for name, plan in plans.items():
        m, k = int(refs[name]["m"]), int(refs[name]["k"])
        require(plan["dense"] == (m*((k+15) & ~15), 4*((k+15) & ~15)), "dense layout")
        if mode == "contest":
            cm.check_sizes(plan, expected[name], name)
            require(plan["factor-paired"] == plan["gather-paired"], "different dictionary")
            z = int(refs[name]["nnz"])
            require(plan["csr"] == (4*(z+m), 0) and plan["csr3"] == (3*z+4*m, 0), "CSR layout")
        elif mode in DIRECT:
            DIRECT[mode].check_plan(plan, refs[name])
        else:
            sc.check_plan(mode, name, plan, refs[name], expected)


def schedule(refs, mode="contest"):
    jobs = []
    for window in range(WINDOWS):
        rng = random.Random(TIMED_SEEDS[mode]+window)
        cases = sorted(refs)
        rng.shuffle(cases)
        for name in cases:
            jobs.append(dict(window=window, case=name, order_seed=rng.getrandbits(63)))
    require(len({j["order_seed"] for j in jobs}) == len(jobs), "repeated seed")
    return jobs


def directory(mode):
    if mode == "row-match" or mode in ROW_CUSTOM:
        return row_match.FIXTURES
    return {"row-public": row_public.FIXTURES, "row-groups": row_groups.FIXTURES,
            "row-compact": row_compact.FIXTURES, "row-spread": row_compact.FIXTURES}.get(mode, cm.FIXTURES)


def program_mode(mode):
    # The paired control uses the exact same executable, methods and raw label.
    return {"row-aligned": "row-grid", "row-triple-grid": "row-triples",
            "row-fresh": "row-used", "row-fresh-pack": "row-used-pack"}.get(mode, mode)


def command(program, name, mode):
    source = directory(mode)
    cmd = [program, "-mode", program_mode(mode), "-input", source/(name+".pmm1")]
    if mode == "row-public":
        cmd += ["-rowplans", source/(name+".json")]
    if mode == "row-shared":
        cmd += ["-rowplans", row_shared.FOLDER/(name+".json")]
    return cmd


def preflight(program, mode="contest"):
    refs = archive(mode, write=True)
    methods = names(mode)
    plans = {}
    source = directory(mode)
    for name, r in sorted(refs.items()):
        raw = (source/(name+".pmm1")).read_bytes()
        factor_inputs.check(raw, r)
        text = subprocess.check_output(command(program, name, mode)+["-check"], text=True)
        header, *detail = text.splitlines()
        require(header.split() == [name, program_mode(mode), str(r["m"]), str(r["k"]), "4",
                                   str(len(methods)), r["inputs"], r["answer"]], "incorrect product")
        plan = {}
        for label, line in zip(methods, detail, strict=True):
            method, left, work, reserved, checksum = line.split()
            require(method == label and reserved == checksum == "0", "wrong native methods")
            plan[method] = int(left), int(work)
        plans[name] = plan
    check_plans(mode, refs, plans)
    outputs = sum(4*int(r["m"]) for r in refs.values())
    if mode in ("row-series", "row-locality", "row-pack", "row-24") or mode in HORIZONS:
        spec = row_locality if mode in ("row-pack", "row-24") else ROW_CUSTOM[mode]
        print(f"checked {len(plans)*len(methods)} trials, {len(methods)*outputs} final and "
              f"{max(spec.HORIZONS)*len(set(label.removesuffix('-ready') for label in spec.CORE))*outputs} individual outputs", file=sys.stderr, flush=True)
    else:
        print(f"checked {len(plans)} cases, {len(plans)*len(methods)} products, "
              f"{len(methods)*outputs} outputs", file=sys.stderr, flush=True)
    return refs, plans


def validate(job, rows, r, plans=None, mode="contest"):
    methods = names(mode)
    require(len(rows) == 2*PAIRS*len(methods), "batch length")
    name = job["case"]
    for row in rows:
        cap = row_compact.cap(row["method"], r) if mode in (
            "row-compact", "row-spread", "row-match", "row-quota", "row-bands-pack", "row-band-build",
            "row-fragments-pack", "row-interval-pack", "row-shape-pack", "row-triple-pack", "row-window-pack",
            "row-rival-pack", "row-split-pack", "row-offset-pack", "row-used-pack", "row-fresh-pack",
            "row-phase-pack", "row-union-pack", "row-few-pack", "row-pivot-pack", "row-bitstream-pack", "row-rounded-pack", "row-projection-pack", "row-holes-pack", "row-verified-pack") else 0
        if mode == "row-verified-pack":
            cap = row_verified.cap(row["method"], r)
        if mode in ("row-compactcut-pack", "row-listcut-pack"):
            cap = row_compactcut.cap(row["method"], r)
        if mode == "row-livecut-pack":
            cap = row_livecut.cap(row["method"], r)
        if mode == "row-cartesian-pack":
            cap = row_cartesian.cap(row["method"], r)
        if mode == "row-digits-pack":
            cap = row_digits.cap(row["method"], r)
        if mode == "row-axis-pack":
            cap = row_axis.cap(row["method"], r)
        if mode == "row-ragged-pack":
            cap = row_ragged.cap(row["method"], r)
        if mode == "row-tail-pack":
            cap = row_tail.cap(row["method"], r)
        if mode == "row-biaxis-pack":
            cap = row_biaxis.cap(row["method"], r)
        if mode == "row-translate-pack":
            cap = row_translate.cap(row["method"], r)
        if mode == "row-priced-pack":
            cap = row_priced.cap(row["method"], r)
        if mode == "row-fence-pack":
            cap = row_fence.cap(row["method"], r)
        if mode == "row-paint-pack":
            cap = row_paint.cap(row["method"], r)
        if mode == "row-routes-pack":
            cap = row_routes.cap(row["method"], r)
        if mode == "row-partial-pack":
            cap = row_partial.cap(row["method"], r)
        if mode == "row-colex-pack":
            cap = row_colex.cap(row["method"], r)
        if mode == "row-mirror-pack":
            cap = row_mirror.cap(row["method"], r)
        if mode == "row-shelf-pack":
            cap = row_shelf.cap(row["method"], r)
        if mode == "row-overlay-pack":
            cap = row_overlay.cap(row["method"], r)
        if mode == "row-streams-pack":
            cap = row_streams.cap(row["method"], r)
        if mode == "row-biguard-pack":
            cap = row_biguard.cap(row["method"], r)
        if mode == "row-inside-pack":
            cap = row_inside.cap(row["method"], r)
        if mode == "row-fold-pack":
            cap = row_fold.cap(row["method"], r)
        if mode == "row-radix-pack":
            cap = row_radix.cap(row["method"], r)
        if mode == "row-recut-pack":
            cap = row_recut.cap(row["method"], r)
        if mode == "row-coltree-pack":
            cap = row_coltree.cap(row["method"], r)
        if mode == "row-blockfix-pack":
            cap = row_blockfix.cap(row["method"], r)
        if mode == "row-suffix-pack":
            cap = row_suffix.cap(row["method"], r)
        if mode == "row-code16-pack":
            cap = row_code16.cap(row["method"], r)
        if mode == "row-joint-pack":
            cap = row_joint.cap(row["method"], r)
        if mode == "row-lineage-pack":
            cap = row_lineage.cap(row["method"], r)
        if mode == "row-states-pack":
            cap = row_states.cap(row["method"], r)
        if mode == "row-spans-pack":
            cap = row_spans.cap(row["method"], r)
        if mode == "row-mobility-pack":
            cap = row_mobility.cap(row["method"], r)
        if mode == "row-emit-pack":
            cap = row_emit.cap(row["method"], r)
        if mode == "row-residue-pack":
            cap = row_residue.cap(row["method"], r)
        if mode == "row-join-pack":
            cap = row_join.cap(row["method"], r)
        if mode == "row-repair-pack":
            cap = row_repair.cap(row["method"], r)
        if mode == "row-width-pack":
            cap = row_width.cap(row["method"], r)
        if mode == "row-holes-pack":
            cap = row_holes.cap(row["method"], r)
        if mode == "row-projection-pack":
            cap = row_projection.cap(row["method"], r)
        products = 1
        if mode in HORIZONS:
            cap, products = HORIZONS[mode].meta(row["method"], r)
        elif mode in ("row-locality", "row-pack", "row-24"):
            cap, products = row_locality.meta(row["method"], r)
        elif mode == "row-series":
            cap = row_series.cap(row["method"], r)
            products = int(row["method"].rsplit("-", 1)[1])
        require(list(row) == HEADER and all(row.values()) and row["case"] == name and
                row["mode"] == program_mode(mode) and row["goarch"] == "arm64" and
                int(row["order_seed"]) == job["order_seed"] and row["products"] == str(products) and
                row["cap"] == str(cap) and (not cap or int(row["reps"]) <= cap) and
                row["groups"] == "0" and row["method"] in methods and
                all(row[k] == str(r[k]) for k in ("m", "k", "n", "inputs", "answer")),
                "wrong trial: "+name)
        if plans is not None:
            require((int(row["left_B"]), int(row["work_B"])) == plans[name][row["method"]],
                    "plan differs from preflight")
    groups = single.collect(rows)
    key = (name, "", str(job["order_seed"]), "", "")
    require(set(groups) == {key} and set(groups[key][0, 0]) == set(methods)
            and len(groups[key]) == 2*PAIRS, "missing group")
    return groups[key]


def run(program, folder, mode="contest"):
    refs, plans = preflight(program, mode)
    jobs = schedule(refs, mode)
    folder.mkdir(parents=True, exist_ok=False)
    (folder/"plan.csv").write_text(cn.csv_text(jobs))
    sha = hashlib.sha256(program.read_bytes()).hexdigest()
    (folder/"program.sha256").write_text(sha+"  "+program.name+"\n")
    print("executable", sha, file=sys.stderr, flush=True)
    with (folder/"raw.csv.gz").open("xb") as raw, gzip.GzipFile(
            filename="", fileobj=raw, mode="wb", mtime=0) as zipped, io.TextIOWrapper(
                zipped, encoding="utf-8", newline="") as stream:
        writer = csv.DictWriter(stream, ["window"]+HEADER, lineterminator="\n")
        writer.writeheader()
        for i, job in enumerate(jobs, 1):
            name = job["case"]
            args = command(program, name, mode)+["-order", str(job["order_seed"]), "-pairs", str(PAIRS),
                                           "-target", "5ms", "-probe", "2ms"]
            text = subprocess.check_output(args, env=dict(os.environ, GOMAXPROCS="1"), text=True)
            rows = list(csv.DictReader(io.StringIO(text)))
            validate(job, rows, refs[name], plans, mode)
            writer.writerows(dict(window=job["window"], **r) for r in rows)
            stream.flush()
            if i % 5 == 0:
                print(i, "/", len(jobs), name, file=sys.stderr, flush=True)
    require(hashlib.sha256(program.read_bytes()).hexdigest() == sha, "changed executable")


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--program", type=Path, default=PROGRAM)
    p.add_argument("--dir", type=Path)
    p.add_argument("--mode", choices=TIMED_SEEDS, default="contest")
    p.add_argument("--prepare", action="store_true", help="also regenerate the 82 earlier fixtures")
    p.add_argument("--run", action="store_true", help="time all four windows in a new directory")
    args = p.parse_args()
    if args.prepare:
        factor_inputs.write()
    if args.run:
        run(args.program, args.dir or cm.ROOT/"build"/(args.mode+"-native"), args.mode)
    else:
        preflight(args.program, args.mode)


if __name__ == "__main__":
    main()
