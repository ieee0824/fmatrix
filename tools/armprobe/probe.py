"""Build and calibrate an OS-free Go integer kernel under QEMU raspi0."""
import csv
import json
import os
from pathlib import Path
import platform
import select
import shlex
import shutil
import struct
import subprocess
import sys
import tempfile
import time


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
HEADER = 0x31504d46
OK = 0x314b4f51
ENTRIES = tuple(f"jump{i}" for i in range(8))
DETAIL = ("bcc", "taken", "flips", "model_mispredict",
          "arena_read_B", "arena_rmiss", "work_read_B", "work_rmiss")
# The overlay applies only to the guest build. It redirects non-empty
# allocations to an arena in emulated RAM. There is no OS or heap service.
MALLOC = "func mallocgc(size uintptr, typ *_type, needzero bool) unsafe.Pointer {"
ARENA = """
    if size != 0 {
        next := (*uintptr)(unsafe.Pointer(uintptr(0x01000000)))
        addr := *next
        if addr < 0x02000000 || addr > 0x06000000 || 0x06000000-addr < size {
            for {} // host timeout rejects a broken job
        }
        *next = addr + ((size+7) &^ 7)
        p := unsafe.Pointer(addr)
        if needzero { memclrNoHeapPointers(p, size) }
        return p
    }
"""


def command(*args):
    return subprocess.check_output(args, text=True, cwd=ROOT).strip()


def compile_guest(out, columns=False, *, index=False, groups=False, compact=False, match=False, quota=False,
                  locality=False, policy=False, order=False, nested=False, ten=False, adjacent=False, circle=False,
                  circle_ten=False, four=False, bands=False, fragments=False, controls=False, intervals=False,
                  experiment=None, factor=False, layer=False, merge=False, tape=False, budget=False):
    version = command("go", "env", "GOVERSION")
    if version != "go1.27.5":
        raise ValueError(f"this experimental arena requires Go 1.27.5, found {version}")
    src = Path(command("go", "env", "GOROOT")) / "src/runtime/malloc.go"
    text = src.read_text()
    if text.count(MALLOC) != 1:
        raise ValueError("unexpected Go runtime")
    shadow = out / "arena.gosrc"
    shadow.write_text(text.replace(MALLOC, MALLOC + ARENA))
    overlay = out / "overlay.json"
    overlay.write_text(json.dumps({"Replace": {str(src): str(shadow)}}))
    elf = out / "bench.elf"
    env = dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6", CGO_ENABLED="0",
               GOEXPERIMENT="noruntimefreegc,nosizespecializedmalloc")
    # GOOS selects an ELF toolchain, not an OS. Leave 4 KiB for the ELF header.
    joint = experiment == "joint"
    localpatch = experiment == "blockfix"
    suffix = experiment == "suffix" or localpatch
    fold = experiment == "fold"
    streams = experiment == "streams"
    dual = experiment == "biaxis" or streams
    inside = experiment == "inside" or dual
    tail = experiment == "tail" or inside
    ragged = experiment == "ragged" or tail
    radix = experiment == "radix" or fold or ragged
    axis = experiment == "axis" or radix
    routes = experiment == "routes"
    steps = experiment == "fence" or routes
    priced = experiment == "priced" or steps
    translate = experiment == "translate" or priced
    partial = experiment == "partial"
    radii = experiment == "radii"
    census = experiment == "census"
    buckets = experiment == "buckets"
    warm = experiment == "warm" or buckets
    parents = experiment == "parents" or warm
    frontier = experiment == "frontier" or parents
    a32 = experiment == "a32"
    hot = experiment == "hot" or a32
    paths_case = experiment == "paths" or hot
    tagged = experiment == "tags" or paths_case
    duo = experiment == "duo" or tagged
    anchor = experiment == "anchor" or duo
    ledge = experiment == "ledge"
    varied = experiment == "varied" or ledge
    shade = experiment == "shade" or varied
    gap = experiment == "gap" or shade
    nine = experiment == "nine" or gap
    bundle = experiment == "bundle" or nine
    relay = experiment == "relay" or bundle
    slots = experiment == "slots" or relay
    regscan = experiment == "regscan" or slots
    shorten = experiment == "shorten" or regscan
    affine = experiment == "affine" or shorten
    jump = experiment == "jump" or affine
    splitvote = experiment == "splitvote" or jump
    pairvote = experiment == "pairvote" or splitvote
    panel32 = experiment == "panel32" or pairvote
    mend = experiment == "mend" or panel32
    found = experiment == "found" or mend
    grid = experiment == "grid" or found or anchor
    peel = experiment == "peel" or grid
    votes = experiment == "votes" or peel
    suffixes = experiment == "suffixes" or votes
    pairtrap = experiment == "pairtrap" or frontier or suffixes
    widekeys = experiment == "widekeys" or pairtrap
    corpus128 = experiment == "corpus128" or widekeys
    bases = experiment == "bases"
    hinge = experiment == "hinge" or corpus128 or bases
    position = experiment == "position"
    compact512 = experiment == "compact512"
    guardcol = experiment == "guardcol"
    shift48 = experiment == "shift48"
    trifold = experiment == "trifold" or shift48
    reflected = experiment == "reflected" or trifold
    bytepasses = experiment == "bytepasses" or reflected
    lanes = experiment == "lanes" or bytepasses
    seams = experiment == "seams" or lanes
    passes = experiment == "passes" or seams
    signbands = experiment == "signbands" or passes
    onecol = experiment == "onecol" or guardcol or signbands
    bipolar = experiment == "bipolar" or onecol
    narrow = experiment == "narrow" or bipolar
    gray = experiment == "gray" or narrow
    book = experiment == "book" or gray
    splice = experiment == "splice" or book
    trit = experiment == "trit" or splice
    transfer = experiment == "transfer" or trit
    emit = experiment == "emit" or transfer
    reclaim = experiment == "reclaim" or emit
    pairs512 = experiment == "pairs512" or reclaim or compact512 or position
    unfold = experiment == "unfold" or transfer
    thread = experiment == "thread" or pairs512 or unfold
    ribbon = experiment == "ribbon" or thread
    sprout = experiment == "sprout" or ribbon
    gate = experiment == "gate"
    quads = experiment == "quads" or sprout or gate
    tiles = experiment == "tiles" or quads
    bias = experiment == "bias" or tiles
    arbor = experiment == "arbor" or bias
    shifts = experiment == "shifts"
    circuit = experiment == "circuit"
    overlap = experiment == "overlap" or shifts or circuit
    turns = experiment == "turns" or arbor or overlap
    braid = experiment == "braid"
    opening = experiment == "opening" or braid
    alternating = experiment == "alternating" or opening or turns
    octets = experiment == "octets" or alternating
    rotor = experiment == "rotor" or hinge or octets
    hop = experiment == "hop" or rotor
    trios = experiment == "trios" or census or hop
    twins = experiment == "twins" or trios
    strips = experiment == "strips" or radii or twins
    layout = experiment == "layout" or strips
    stage23 = experiment == "stage23"
    switch23into = experiment == "switch23into" or stage23
    switch23 = experiment == "switch23" or switch23into
    streams23 = experiment == "streams23"
    rows23 = experiment == "rows23" or streams23 or switch23
    fast = experiment == "fast" or rows23
    paint = experiment == "paint" or layout or fast
    digits = experiment == "digits" or axis or translate or partial or paint
    cartesian_fast = experiment == "cartesian-fast" or digits
    cartesian = experiment == "cartesian" or cartesian_fast
    livecut = experiment == "livecut" or cartesian
    listcut = experiment == "listcut" or livecut
    compactcut = experiment == "compactcut" or listcut
    pascal = experiment == "pascal"
    shared_layers = experiment == "overlay" or pascal
    shelf = experiment == "shelf" or shared_layers
    mirror = experiment == "mirror" or shelf
    boundary = experiment == "boundary"
    colex = experiment == "colex" or mirror or boundary
    recut = experiment == "recut" or compactcut or colex
    cuts = experiment == "cuts" or recut
    code16 = experiment == "code16" or suffix or cuts
    states = experiment == "states" or joint or code16
    quota = quota or joint
    if states:
        compact = True
        experiment = None
    order = order or ten
    circle_ten = circle_ten or four
    if experiment:
        if experiment not in ("shape", "triple", "window", "rival", "offset", "used", "phase", "union", "few", "pivot", "maskstream", "split", "holes", "quick", "width", "join", "residue"):
            raise ValueError("unknown guest")
        intervals = True
    fragments = fragments or controls or intervals
    bands = bands or fragments
    circle = circle or circle_ten or bands
    adjacent = adjacent or circle
    nested = nested or adjacent
    policy = policy or order or nested
    locality = locality or policy
    quota = quota or locality
    match = match or quota
    compact = compact or match
    tags = "armprobe,columns,indexprobe" if index or groups or compact else "armprobe,columns" if columns else "armprobe"
    if budget and not tape:
        raise ValueError("budget probe requires the tape guest")
    if tape and not merge:
        raise ValueError("tape probe requires the merge guest")
    if layer and merge:
        raise ValueError("choose only one factor guest")
    if factor or layer or merge:
        if tags != "armprobe" or experiment:
            raise ValueError("factor probe requires the default guest")
        tags += ",factorprobe"
        if layer:
            tags += ",layerprobe"
        if merge:
            tags += ",mergeprobe"
        if tape:
            tags += ",tapeprobe"
            if budget:
                tags += ",budgetprobe"
    if groups or compact:
        tags += ",groupprobe"
    if compact:
        tags += ",colorprobe"
    if states:
        tags += ",statesprobe"
    if joint:
        tags += ",jointprobe"
    if code16:
        tags += ",code16probe"
    if cuts:
        tags += ",cutsprobe"
    if recut:
        tags += ",recutprobe"
    if colex:
        tags += ",colexprobe"
    if boundary:
        tags += ",boundaryprobe"
    if mirror:
        tags += ",mirrorprobe"
    if shelf:
        tags += ",shelfprobe"
    if shared_layers:
        tags += ",overlayprobe"
    if pascal:
        tags += ",pascalprobe"
    if translate:
        tags += ",translateprobe"
    if priced:
        tags += ",pricedprobe"
    if steps:
        tags += ",stepsprobe"
    if routes:
        tags += ",routeprobe"
    if compactcut:
        tags += ",compactcutprobe"
    if listcut:
        tags += ",listcutprobe"
    if livecut:
        tags += ",livecutprobe"
    if cartesian:
        tags += ",cartesianprobe"
    if cartesian_fast:
        tags += ",cartesianfastprobe"
    if digits:
        tags += ",digitprobe"
    if partial:
        tags += ",partialprobe"
    if paint:
        tags += ",paintprobe"
    if layout:
        tags += ",pitchprobe"
    if strips:
        tags += ",stripsprobe"
    if twins:
        tags += ",twinsprobe"
    if trios:
        tags += ",triosprobe"
    if census:
        tags += ",censusprobe"
    if hop:
        tags += ",hopprobe"
    if rotor:
        tags += ",rotorprobe"
    if octets or panel32:
        tags += ",octetprobe"
    if alternating:
        tags += ",alternatingprobe"
    if opening:
        tags += ",openingprobe"
    if braid:
        tags += ",braidprobe"
    if turns:
        tags += ",turnsprobe"
    if arbor:
        tags += ",arborprobe"
    if bias:
        tags += ",biasprobe"
    if tiles:
        tags += ",tilesprobe"
    if quads:
        tags += ",quadsprobe"
    if gate:
        tags += ",gateprobe"
    if sprout:
        tags += ",sproutprobe"
    if ribbon:
        tags += ",ribbonprobe"
    if thread:
        tags += ",claspprobe,reedprobe,threadprobe"
    if unfold:
        tags += ",unfoldprobe"
    if pairs512:
        tags += ",pairs512probe"
    if book:
        tags += ",bookprobe"
    if bipolar:
        tags += ",bipolarprobe,signsprobe"
    if onecol:
        tags += ",onecolprobe"
        if guardcol:
            tags += ",guardcolprobe"
        if signbands:
            tags += ",signbandsprobe"
        if passes:
            tags += ",passesprobe"
        if seams:
            tags += ",seamsprobe"
        if lanes:
            tags += ",lanesprobe"
        if bytepasses:
            tags += ",bytepassesprobe"
        if reflected:
            tags += ",signmirrorprobe"
        if trifold:
            tags += ",trifoldprobe"
        if shift48:
            tags += ",shift48probe"
    if narrow:
        tags += ",narrowprobe,bytebookprobe,escapeprobe,fiveprobe"
    if gray:
        tags += ",grayprobe,maskprobe,walkprobe,digit3probe"
    if splice:
        tags += ",spliceprobe"
    if trit:
        tags += ",tritprobe"
    if transfer:
        tags += ",transferprobe"
    if emit:
        tags += ",emitprobe"
    if reclaim:
        tags += ",reclaimprobe"
    if compact512 or reclaim:
        tags += ",compact512probe"
    if position or compact512 or reclaim:
        tags += ",positionprobe"
    if overlap:
        tags += ",overlapprobe"
    if shifts:
        tags += ",shiftsprobe"
    if circuit:
        tags += ",circuitprobe"
    if hinge:
        tags += ",hingeprobe"
    if bases:
        tags += ",basesprobe"
    if corpus128:
        tags += ",corpus128probe"
    if widekeys:
        tags += ",widekeysprobe"
    if pairtrap:
        tags += ",pairtrapprobe"
    if suffixes:
        tags += ",suffixesprobe"
    if votes:
        tags += ",votesprobe"
    if peel:
        tags += ",peelprobe"
    if grid:
        tags += ",gridprobe"
    if found:
        tags += ",foundprobe"
    if mend:
        tags += ",mendprobe"
    if panel32:
        tags += ",panel32probe"
    if pairvote:
        tags += ",pairvoteprobe"
    if splitvote:
        tags += ",splitvoteprobe"
    if jump:
        tags += ",jumpprobe"
    if affine:
        tags += ",affineprobe"
    if shorten:
        tags += ",shortenprobe"
    if regscan:
        tags += ",duoprobe,regscanprobe"
    if slots:
        tags += ",slotsprobe"
    if ledge:
        tags += ",ledgeprobe"
    if varied:
        tags += ",variedprobe"
    if shade:
        tags += ",shadeprobe"
    if gap:
        tags += ",gapprobe"
    if nine:
        tags += ",nineprobe"
    if bundle:
        tags += ",bundleprobe"
    if relay:
        tags += ",relayprobe,anchorprobe,tagsprobe,pathsprobe,frequentprobe,a32probe"
    if anchor:
        tags += ",anchorprobe"
    if duo:
        tags += ",duoprobe"
    if tagged:
        tags += ",tagsprobe"
    if paths_case:
        tags += ",pathsprobe"
    if hot:
        tags += ",frequentprobe"
    if a32:
        tags += ",a32probe"
    if frontier:
        tags += ",frontierprobe"
    if parents:
        tags += ",parentsprobe"
    if warm:
        tags += ",warmprobe"
    if buckets:
        tags += ",bucketsprobe"
    if radii:
        tags += ",radiiprobe"
    if fast:
        tags += ",zerofastprobe"
    if rows23:
        tags += ",rows23probe"
    if streams23:
        tags += ",streams23probe"
    if switch23:
        tags += ",switch23probe"
    if switch23into:
        tags += ",switch23intoprobe"
    if stage23:
        tags += ",stage23probe"
    if axis:
        tags += ",axisprobe"
    if radix:
        tags += ",radixprobe"
    if fold:
        tags += ",foldprobe"
    if ragged:
        tags += ",raggedprobe"
    if tail:
        tags += ",tailprobe,foldprobe"
    if inside:
        tags += ",insideprobe"
    if dual:
        tags += ",dualprobe"
    if streams:
        tags += ",streamprobe"
    if suffix:
        tags += ",suffixprobe"
    if localpatch:
        tags += ",localpatchprobe"
    if match:
        tags += ",matchprobe"
    if quota:
        tags += ",quotaprobe"
    if locality:
        tags += ",hotprobe"
    if policy:
        tags += ",elevenprobe"
    if order:
        tags += ",orderprobe"
    if nested:
        tags += ",nestedprobe"
    if adjacent:
        tags += ",adjacentprobe"
    if circle:
        tags += ",circleprobe"
    if circle_ten:
        tags += ",circletenprobe"
    if fragments:
        tags += ",fragmentprobe"
    if controls:
        tags += ",fragmentcontrolprobe"
    if intervals:
        tags += ",intervalprobe"
    if experiment:
        tags += ",experimentprobe,shapeprobe"
        if experiment == "residue":
            tags += ",repairprobe"
            experiment = "quick"
        if experiment == "join":
            tags += ",joinprobe"
            experiment = "width"
        if experiment == "width":
            tags += ",widthprobe"
            experiment = "holes"
        if experiment in ("holes", "quick"):
            tags += "," + experiment + "probe"
            experiment = "pivot"
        if experiment in ("triple", "window", "rival", "offset", "used", "phase", "union", "few", "pivot", "maskstream", "split"):
            tags += ",tripleprobe"
        if experiment in ("window", "rival", "offset", "used", "phase", "union", "few", "pivot", "maskstream"):
            tags += ",windowprobe"
        if experiment == "split":
            tags += ",splitprobe"
        if experiment in ("rival", "offset", "used", "phase", "union", "few", "pivot", "maskstream"):
            tags += ",rivalprobe"
        if experiment in ("offset", "used", "phase", "union", "few", "pivot", "maskstream"):
            tags += ",offsetprobe"
        if experiment in ("used", "phase", "union", "few", "pivot", "maskstream"):
            tags += ",usedprobe"
        if experiment in ("phase", "union", "few", "pivot", "maskstream"):
            tags += ",phaseprobe"
        if experiment in ("union", "few", "pivot", "maskstream"):
            tags += ",unionprobe"
        if experiment == "few":
            tags += ",fewprobe"
        if experiment in ("pivot", "maskstream"):
            tags += ",pivotprobe"
        if experiment == "maskstream":
            tags += ",maskstreamprobe"
    if bands:
        tags += ",bandprobe"
    if four:
        tags += ",fourprobe"
    if ten:
        tags += ",tenprobe"
    subprocess.run(["go", "build", "-p=2", "-trimpath", "-buildvcs=false",
                    "-tags="+tags,
                    "-ldflags=-E main.boot -T 0x101000",
                    "-overlay", overlay, "-o", elf, "./tools/armprobe/guest"],
                   env=env, check=True, cwd=ROOT)
    syms = {f[2]: int(f[0], 16) for line in command("go", "tool", "nm", elf).splitlines()
            if len(f := line.split()) == 3 and f[2] in ("main.start", "main.end", "runtime.end",
                                                       "main.pause", "main.resume")}
    if syms["runtime.end"] >= 0x00800000:
        raise ValueError("guest overlaps stack")
    markers = syms["main.start"], syms["main.end"]
    if "main.pause" in syms or "main.resume" in syms:
        markers += (syms["main.pause"], syms["main.resume"])
    return markers


def compile_plugin(out, *, work_writes=False):
    prefix = Path(shutil.which("qemu-system-arm")).resolve().parents[1]
    include = os.environ.get("QEMU_INCLUDE", str(prefix / "include"))
    glib = shlex.split(command("pkg-config", "--cflags", "glib-2.0"))
    flags = ["-bundle", "-undefined", "dynamic_lookup"] if platform.system() == "Darwin" else ["-shared"]
    if work_writes:
        flags.append("-DTRACE_WORK_WRITES")
    subprocess.run([os.environ.get("HOST_CC", "cc"), "-std=c11", "-O3", "-Wall",
                    "-Wextra", "-Werror", "-fPIC", *flags, *glib, "-I", include,
                    HERE / "trace.c", "-o", out / "trace.so"], check=True)


def build(columns=False, *, index=False, groups=False, compact=False, match=False, quota=False,
          locality=False, policy=False, order=False, nested=False, ten=False, adjacent=False, circle=False,
          circle_ten=False, four=False, bands=False, fragments=False, controls=False, intervals=False,
          experiment=None):
    (ROOT / "build").mkdir(exist_ok=True)
    out = Path(tempfile.mkdtemp(prefix="armprobe.", dir=ROOT / "build"))
    if "," in str(out):
        raise ValueError("QEMU options require a working path without commas")
    print(f"armprobe files in {out}", file=sys.stderr)
    compile_plugin(out, work_writes=experiment in ("inside", "biaxis", "streams", "colex", "boundary", "mirror", "shelf", "overlay", "pascal", "translate", "priced", "fence", "partial", "routes", "paint", "layout", "fast", "strips", "twins", "trios", "census", "hop", "rotor", "octets", "alternating", "opening", "turns", "braid", "arbor", "overlap", "shifts", "circuit", "bias", "tiles", "quads", "sprout", "ribbon", "thread", "unfold", "pairs512", "reclaim", "emit", "transfer", "trit", "splice", "book", "gray", "narrow", "bipolar", "onecol", "guardcol", "signbands", "passes", "seams", "lanes", "bytepasses", "reflected", "trifold", "shift48", "compact512", "position", "gate", "hinge", "bases", "corpus128", "widekeys", "pairtrap", "suffixes", "votes", "peel", "grid", "found", "mend", "panel32", "pairvote", "splitvote", "jump", "affine", "shorten", "regscan", "slots", "relay", "bundle", "nine", "gap", "shade", "varied", "ledge", "anchor", "duo", "tags", "paths", "hot", "a32", "frontier", "parents", "warm", "buckets", "rows23", "radii", "streams23", "switch23", "switch23into", "stage23"))
    return out, compile_guest(out, columns, index=index, groups=groups, compact=compact, match=match,
                              quota=quota, locality=locality, policy=policy, order=order, nested=nested, ten=ten,
                              adjacent=adjacent, circle=circle, circle_ten=circle_ten, four=four, bands=bands,
                              fragments=fragments, controls=controls, intervals=intervals, experiment=experiment)


def validate(rows):
    if len(rows) < 3:
        raise ValueError("incomplete instrumentation")
    empty = [1] + [0] * 12
    check = [14, 9, 1, 36, 4, 0, 0, 0, 0, 4, 1, 1, 0]
    for label, got, expected in zip(("empty", "ARM"), rows, (empty, check)):
        if list(got.values()) != expected:
            raise AssertionError(f"{label} calibration failed: {got} vs {expected}")
    if rows[2]["insns"] <= 14 or not rows[2]["write_B"]:
        raise ValueError("no Go product")


def boot(out, markers, name, payload=None, receive=None, timeout=120, shift=3, detail=False, entries=None,
         lines=None, every_access=False):
    start, end = markers[:2]
    stats = out / (name + ".csv")
    args = ["qemu-system-arm", "-M", "raspi0", "-accel", "tcg,thread=single",
            "-icount", f"shift={shift},align=off,sleep=off",
            "-display", "none", "-serial", "stdio", "-monitor", "none", "-nic", "none",
            "-device", f"loader,file={out/'bench.elf'},cpu-num=0",
            "-plugin", f"{out/'trace.so'},start={start:x},end={end:x},out={stats}"]
    if len(markers) == 4:
        args[-1] += f",pause={markers[2]:x},resume={markers[3]:x}"
    if detail:
        args[-1] += ",detail=1"
    if entries:
        if len(entries) not in (2, 3):
            raise ValueError("expected two or three A32 jump sites")
        args[-1] += ",entries="+":".join(f"{pc:x}" for pc in entries)
    if lines is not None:
        if "," in str(lines):
            raise ValueError("trace path contains a comma")
        args[-1] += (",access=" if every_access else ",lines=")+str(lines)
    if payload is not None:
        args += ["-device", f"loader,file={payload},addr=0x06000000,force-raw=on"]
    with (out / (name+".log")).open("wb") as log, subprocess.Popen(
            args, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, bufsize=0, stderr=log) as proc:
        try:
            deadline = time.monotonic() + timeout

            def words(n):
                buf = bytearray()
                while len(buf) < 4*n:
                    remaining = max(0, deadline-time.monotonic())
                    if not select.select([proc.stdout], [], [], remaining)[0]:
                        raise TimeoutError(f"no ARM output in {name}")
                    chunk = proc.stdout.read(4*n-len(buf))
                    if not chunk:
                        raise EOFError(f"guest stopped in {name}, see {out / (name+'.log')}")
                    buf.extend(chunk)
                return struct.unpack(f"<{n}I", buf)

            if words(1) != (HEADER,):
                raise ValueError("guest did not start")
            if receive:
                receive(words)
            if words(1) != (OK,):
                raise ValueError("guest failed validation")
        finally:
            proc.terminate()
            try:
                proc.wait(timeout=5)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
    with stats.open(newline="") as fh:
        rows = [{k: int(v) for k, v in row.items()} for row in csv.DictReader(fh)]
    if entries:
        columns = ENTRIES + (("jump8",) if len(entries) == 3 else ())
        extra = [{k:r.pop(k) for k in columns} for r in rows]
        if any(any(r.values()) for r in extra[:4]):
            raise ValueError("indirect jump in calibration")
    if detail:
        # The optional counter is after DETAIL so all older experiments
        # keep their exact CSV schema. calibrate starts with one MOVW.
        writes = None
        if rows and "work_write_B" in rows[0]:
            writes = [r.pop("work_write_B") for r in rows]
            if writes[:2] != [0, 4]:
                raise AssertionError("unexpected scratch writes in calibration")
        if any(tuple(r)[-len(DETAIL):] != DETAIL for r in rows):
            raise ValueError("missing branch counters")
        validate([{k: v for k, v in r.items() if k not in DETAIL} for r in rows])
        if any(rows[0][k] for k in DETAIL) or [rows[1][k] for k in DETAIL] != [0]*6 + [36, 4]:
            raise AssertionError("unexpected extended calibration")
        if writes is not None:
            for r, n in zip(rows, writes, strict=True):
                r["work_write_B"] = n
    else:
        validate(rows)
    if entries:
        for r, histogram in zip(rows[4:], extra[4:], strict=True):
            r.update(histogram)
    return rows


def validate_branches(row):
    # Six alternating decisions and a loop backedge, then a call to end.
    if list(row.values()) != [40, 15, 0, 60, 0, 0, 0, 0, 0, 3, 0, 0, 0,
                              12, 8, 6, 8, 48, 2, 12, 1]:
        raise AssertionError(f"branch calibration failed: {row}")


def validate_exclusion(row):
    if list(row.values()) != [4, 2, 0, 8, 0, 0, 0, 0, 0, 1, 0, 0, 0]:
        raise AssertionError(f"verifier exclusion failed: {row}")


if __name__ == "__main__":
    directory, pcs = build()
    payload = directory / "exclusion.bin"
    payload.write_bytes(struct.pack("<4I", 0x31545041, 16, 0, 8))
    first = boot(directory, pcs, "a", payload)
    second = boot(directory, pcs, "b", payload, shift=7)
    if first != second or len(first) != 4:
        raise AssertionError("calibration changed between boots")
    validate_exclusion(first[3])
    payload.write_bytes(struct.pack("<4I", 0x31444243, 16, 0, 0))
    branches = boot(directory, pcs, "branch", payload, detail=True)
    repeat = boot(directory, pcs, "again", payload, shift=7, detail=True)
    plain = boot(directory, pcs, "plain", payload)
    if branches != repeat or len(branches) != 4 or plain != [
            {k: v for k, v in row.items() if k not in DETAIL} for row in branches]:
        raise AssertionError("branch counters changed other measurements")
    validate_branches(branches[3])
    print("A32 branch calibration passed", file=sys.stderr)
    print((directory / "a.csv").read_text(), end="")
