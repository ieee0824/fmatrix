"""Build a transient ARM1176 probe for the Pi-LLM dev-cold RAM interface."""
import argparse
import csv
from hashlib import sha256
import json
import os
from pathlib import Path
import re
import shutil
import struct
import subprocess
import sys
import zlib

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1]
sys.path.insert(0, str(ROOT / "tools"))
from armprobe import probe
from armprobe.report import require

# Positions are part of the on-board protocol. Only append new families.
NAMES = ("paint", "colex", "routes", "biaxis", "layout", "fast", "boundary", "strips",
         "rows23", "radii", "streams23", "pascal", "twins", "trios", "switch23", "stage23",
         "census", "hop", "rotor", "hinge", "corpus128", "pairtrap", "bases", "suffixes",
         "votes", "peel", "grid", "margin", "anchor", "duo", "tags", "paths", "hot", "a32", "octets", "alternating", "opening", "turns", "braid", "arbor", "overlap", "shifts", "bias", "tiles", "quads", "sprout", "ribbon", "thread", "pairs512", "gate", "position", "compact512", "reclaim", "unfold", "emit", "transfer", "trit", "splice", "book", "hold", "gray", "narrow", "bipolar", "onecol", "guardcol", "signbands", "circuit", "passes", "seams", "lanes",
         "lanebatch", "laneonce", "lanepair", "lanequad", "bytepasses", "reflected", "lanetrio", "reflectbatch", "trifold", "shift48", "found", "mend", "panel32", "pairvote", "splitvote", "jump", "affine", "shorten", "regscan", "slots", "relay", "bundle", "nine", "gap", "shade", "varied", "ledge")
# For these trials every timed repetition rewinds the arena and prepares
# a new plan before one multiplication. Keep in sync with guest phase 3.
LANE_USES = {"laneonce": 1, "lanepair": 2, "lanequad": 4, "lanetrio": 3}
LANE_TRIALS = ("lanebatch", *LANE_USES)
SIGN_SOURCES = {**dict.fromkeys(LANE_TRIALS, "lanes"), "reflectbatch":"reflected"}
INTEGRATED = ("opening","braid", *LANE_USES)
RECIPE_FAMILIES = ("arbor","bias","tiles","quads","sprout","ribbon","thread","pairs512","gate","position","compact512","reclaim","unfold","emit","transfer")
SIGNED_HINTS = {"trit":(64,18), "splice":(80,36), "onecol":(0,0), "guardcol":(0,0), "signbands":(0,0), "passes":(0,0), "seams":(0,0), "lanes":(0,0),
                "bytepasses":(0,0), "reflected":(0,0), "trifold":(0,0), "shift48":(0,0), **dict.fromkeys(SIGN_SOURCES, (0,0))}
BOOK_FAMILIES = ("book","hold","gray","narrow","bipolar")
# The new corpus changes the monitor's input allowlist, never the reader.
# The host enumerator keeps its own position so later protocol codes stay stable.
READERS = {"hold":"book"}
STAGED_FAMILIES = ("emit","transfer",*SIGNED_HINTS,*BOOK_FAMILIES)
FAMILIES = NAMES[:2] + ("translate/priced/fence/routes", "categorical/cartesian/dual") + tuple(
    SIGN_SOURCES.get(f,f) for f in NAMES[4:])
SUITES = {"primary":NAMES[:4], "layout":NAMES[4:6], **{name:(name,) for name in NAMES[6:]}}
FIXTURES = ROOT / "build/row-groups-inputs"
OUT = ROOT / "build/zeroprobe"
PILLM = ROOT.parent / "pi-llm"
CRC = zlib.crc32
MODEL = (290107570, 0x96b9bf49)
BASE = 0x400000
TAGS = """armprobe zeroprobe columns indexprobe groupprobe colorprobe statesprobe code16probe
cutsprobe recutprobe compactcutprobe listcutprobe livecutprobe cartesianprobe cartesianfastprobe
digitprobe paintprobe colexprobe translateprobe pricedprobe stepsprobe routeprobe axisprobe radixprobe
foldprobe raggedprobe tailprobe insideprobe dualprobe pitchprobe zerofastprobe boundaryprobe stripsprobe
rows23probe radiiprobe streams23probe mirrorprobe shelfprobe overlayprobe pascalprobe twinsprobe triosprobe switch23probe
switch23intoprobe stage23probe censusprobe hopprobe rotorprobe hingeprobe corpus128probe widekeysprobe pairtrapprobe basesprobe suffixesprobe votesprobe peelprobe gridprobe marginprobe anchorprobe duoprobe tagsprobe pathsprobe frequentprobe a32probe octetprobe alternatingprobe openingprobe turnsprobe braidprobe arborprobe overlapprobe shiftsprobe biasprobe tilesprobe quadsprobe sproutprobe ribbonprobe claspprobe reedprobe threadprobe pairs512probe gateprobe positionprobe compact512probe reclaimprobe unfoldprobe emitprobe transferprobe tritprobe spliceprobe bookprobe grayprobe maskprobe walkprobe digit3probe
narrowprobe bytebookprobe escapeprobe fiveprobe bipolarprobe signsprobe onecolprobe circuitprobe passesprobe seamsprobe lanesprobe bytepassesprobe signmirrorprobe trifoldprobe shift48probe foundprobe mendprobe panel32probe pairvoteprobe splitvoteprobe jumpprobe affineprobe shortenprobe regscanprobe slotsprobe relayprobe bundleprobe nineprobe gapprobe shadeprobe variedprobe ledgeprobe""".split()


def event0(family):
    return "dep" if family in ("duo","tags","paths","hot","a32","octets","alternating","opening","turns","braid","arbor","overlap","shifts","circuit","bias","tiles","quads","sprout","ribbon","thread","pairs512","gate","position","compact512","reclaim","unfold","emit","transfer",*SIGNED_HINTS,*BOOK_FAMILIES) else "access"


def suite_for(family):
    return next(k for k,names in SUITES.items() if family in names)


def method_names(family):
    # Check CSV order against the guest's actual dispatch table. A pair of
    # wrappers can agree on all sizes and answers but have different costs.
    family = SIGN_SOURCES.get(family,READERS.get(family,family))
    src = (ROOT / "internal/method4" / (family+".go")).read_text()
    symbol = "BytePasses" if family == "bytepasses" else family.capitalize()
    pattern = r"var\s+" + symbol + r"Names\s*=\s*\[\.\.\.\]string\{([^}]*)\}"
    found = re.findall(pattern,src)
    require(len(found)==1, "cannot locate guest dispatch table: "+family)
    return re.findall(r'"([^"]+)"',found[0])


def method_capacity(suite):
    return 27 if suite=="narrow" else 20


def frame_layout(suite):
    # One contiguous sample copy plus its incoming command, bounded
    # output and scratch areas, then a per-setup arena ending at 64 MiB.
    large = suite in ("grid","anchor","duo","tags","found","mend","panel32","pairvote","splitvote","jump","affine","shorten","regscan","slots")
    frame = (10 if large else 4) << 20
    return frame,65536 if large else 16384,(40 << 20)-2*frame


def checked_size(m,k,suite,aux=None):
    frame,rows,_ = frame_layout(suite)
    require(0 < m <= rows and 0 < k <= 128,"guest shape")
    pad = lambda x: (x+31) & ~31
    size = 64+pad(m*k)+pad(k*4)+pad(m*16)
    if suite in ("reflected", "reflectbatch", "trifold", "shift48"):
        require(m>=32, "sign panel minimum")
    if suite == "bytepasses":
        require(m>=512, "partial sums need 4096 bytes of output space")
    if suite in BOOK_FAMILIES:
        require(k==128 and m<=4096 and aux is not None and 320<=aux<=1<<20,"signed dictionary hints")
        size += pad(aux)
    elif suite in SIGNED_HINTS:
        header,stride = SIGNED_HINTS[suite]
        require(k==128 and m<=4096 and aux==header+stride*m,"ternary hint envelope")
        size += pad(aux)
    elif suite in RECIPE_FAMILIES:
        require(k==128 and m>=272,"arbor recipe block")
        if suite in STAGED_FAMILIES:
            require(aux is not None and 1104<=aux<=frame,"missing or invalid schedule envelope")
            size += pad(aux)
        else:
            size += pad(4*m)
    require(size+20<=frame and 16*m+4<=4<<20,"frame too large")
    return size


def inventory(*, offline=False, suite="primary"):
    _,_,budget = frame_layout(suite)
    cases = []
    for code, folder in enumerate(FAMILIES, 1):
        if NAMES[code-1] not in SUITES[suite]:
            continue
        family = NAMES[code-1]
        reader = READERS.get(family,family)
        wire_code = NAMES.index(reader)+1
        path = ROOT / "results/row-order" / folder / "arm/counts.csv"
        with path.open() as f:
            rows = list(csv.DictReader(f))
        if folder in STAGED_FAMILIES:
            with (path.parents[1]/"cases.csv").open() as f:
                packets = {r["case"]:r for r in csv.DictReader(f)}
            require(list(packets)==list(dict.fromkeys(r["case"] for r in rows)),"schedule roster")
        all_names = list(dict.fromkeys(r["method"] for r in rows))
        require(all_names==method_names(NAMES[code-1]),"guest order "+folder)
        for case in dict.fromkeys(r["case"] for r in rows):
            recs = [r for r in rows if r["case"] == case]
            m, k = (int(recs[0][a]) for a in ("m", "k"))
            aux = int(packets[case]["aux_B"]) if folder in STAGED_FAMILIES else None
            size = checked_size(m,k,suite,aux)
            if aux is not None:
                require(size==int(packets[case]["frame_B"]),"schedule frame span")
            if not offline:
                data = (FIXTURES / (case + ".pmm1")).read_bytes()
                if aux is not None:
                    require(sha256(data).hexdigest()==packets[case]["frame"],"schedule frame hash")
                require(len(data)==size and struct.unpack_from("<4I", data)==(0x314d4d50,size,1,0)
                        and struct.unpack_from("<5I", data, 32)==(size-32,m,k,4,aux or (1088 if folder in RECIPE_FAMILIES else 0)),case)
            methods = []
            for i, name in enumerate(all_names):
                ref = {r["phase"]: r for r in recs if r["method"] == name}
                require(set(ref) == {"full", "setup"} and 0 <= int(ref["setup"]["allocated_B"]) < budget
                        and 0 <= int(ref["full"]["work_B"]) < 4 << 20 and int(ref["full"]["allocated_B"]) == 0, case)
                insn = int(ref["full"]["insns"])
                if family in INTEGRATED:
                    insn = int(ref["setup"]["insns"]) + LANE_USES.get(family,1)*insn
                reps = min(2048, (5000000+insn-1)//insn)
                if folder=="boundary":
                    require(m<16384,"room for plane guard")
                    reps = (reps+3)&~3
                methods.append(dict(method=name, id=i, reps=reps, insns=insn,
                                    left=int(ref["full"]["left_B"]), work=int(ref["full"]["work_B"]),
                                    allocated=int(ref["setup"]["allocated_B"])))
            require(len(methods) <= method_capacity(suite) and len(recs) == 2*len(methods), case)
            cases.append(dict(tag=len(cases), family=family, code=wire_code, case=case, m=m, k=k,
                              size=size, crc=None if offline else CRC(data),
                              sha256=None if offline else sha256(data).hexdigest(), methods=methods))
    return cases


def guest_image(elf):
    # ELF32 little endian, contiguous zero-filled address image. Include the
    # ELF header when mapped. BSS and gaps are real zeros in the RAM update.
    src = elf.read_bytes()
    require(src[:6] == b"\x7fELF\x01\x01" and struct.unpack_from("<H", src, 18)[0] == 40, "ARM ELF32")
    entry, ph = struct.unpack_from("<II", src, 24)
    size, count = struct.unpack_from("<HH", src, 42)
    segments, start_ok = [], False
    for i in range(count):
        kind, off, va, pa, num, span, flags, _ = struct.unpack_from("<8I", src, ph+i*size)
        if kind != 1:
            continue
        require(va == pa and BASE <= va <= va+span < 0x808000 and
                num <= span and off+num <= len(src), "Go boot memory")
        if flags & 1 and va <= entry < va+num:
            start_ok = True
        segments.append((va, va+span, src[off:off+num]))
    require(start_ok and entry % 4 == 0, "Go text entry")
    mem = bytearray()
    for va, end, data in sorted(segments):
        require(va >= BASE+len(mem), "overlapping Go segments")
        mem.extend(bytes(end-BASE-len(mem)))
        mem[va-BASE:va-BASE+len(data)] = data
    return entry, bytes(mem)


def go_image(out,suite):
    tags = TAGS+(["largeframeprobe"] if frame_layout(suite)[0]>(4<<20) else [])
    version = probe.command("go", "env", "GOVERSION")
    require(version == "go1.27.5", "Go 1.27.5 required for the arena overlay")
    src = Path(probe.command("go", "env", "GOROOT")) / "src/runtime/malloc.go"
    text = src.read_text()
    require(text.count(probe.MALLOC) == 1, "allocator signature")
    # Keep the Pi-LLM archive at 0x05000000 intact. The arena is reset
    # between known plans. Validate each allocation against the suite budget.
    arena = probe.ARENA.replace("0x01000000", "0x00e00100").replace("0x06000000", "0x04000000")
    shadow = out/"arena.gosrc"
    shadow.write_text(text.replace(probe.MALLOC, probe.MALLOC+arena))
    (out/"overlay.json").write_text(json.dumps({"Replace": {str(src): str(shadow)}}))
    env = dict(os.environ, GOOS="linux", GOARCH="arm", GOARM="6", CGO_ENABLED="0",
               GOEXPERIMENT="noruntimefreegc,nosizespecializedmalloc")
    elf = out/"board.elf"
    subprocess.run(["go", "build", "-p=2", "-trimpath", "-buildvcs=false", "-tags="+",".join(tags),
                    "-ldflags=-w -E main.board -T 0x401000 -buildid=", "-overlay", out/"overlay.json",
                    "-o", elf, "./tools/zeroprobe/guest"], cwd=ROOT, env=env, check=True)
    return guest_image(elf)


def build(pillm, out, suite):
    image = pillm / "build/sarashina/dev-cold"
    old = (image/"boot/kernel.img").read_bytes()
    require(old[:12] == b"\x03\x00\x00\xeaPILLMDEV" and struct.unpack_from("<2I", old, 12) == MODEL
            and len(old) % 4 == 0 and old[20:24] != b"\x00\x00\x00\xea", "original SFM developer kernel")
    out.mkdir(exist_ok=True, parents=True)
    entry, program = go_image(out,suite)
    roster = inventory(suite=suite)
    header = [
        f"#define GO_ENTRY 0x{entry:08x}",
        f"#define FRAME_BYTES {frame_layout(suite)[0]}u",
        "#ifndef __ASSEMBLER__",
        f"#define MODEL_BYTES {MODEL[0]}u",
        f"#define MODEL_CRC {MODEL[1]}u",
        f"#define RETURN_BYTES {len(old)}u",
        f"#define RETURN_CRC {CRC(old)}u",
        f"#define NUM_INPUTS {len(roster)}u",
        f"struct spec {{ unsigned family,m,k,count,size,crc,limit[{method_capacity(suite)}]; }};",
        "static const struct spec cases[NUM_INPUTS]={",
    ]
    for r in roster:
        header.append("{%u,%u,%u,%u,%u,%uu,{%s}}," % (r["code"], r["m"], r["k"], len(r["methods"]),
                      r["size"], r["crc"], ",".join(str(a["reps"]) for a in r["methods"])))
    (out/"image.h").write_text("\n".join(header+["};", "#endif", ""]))
    (out/"return.bin").write_bytes(old)
    llvm = Path(os.environ.get("LLVM_BIN", "/opt/homebrew/opt/llvm/bin"))
    ld = os.environ.get("LD_LLD", shutil.which("ld.lld") or "/opt/homebrew/opt/lld@20/bin/ld.lld")
    def run(*args):
        subprocess.run(args, cwd=out, check=True)
    counter, = {event0(f) for f in SUITES[suite]}
    flags = ["-DFZP_DEPENDENCY_STALLS"] if counter=="dep" else []
    for unit in ("monitor.c", "call.S"):
        run(llvm/"clang", "--target=arm-none-eabi", "-mcpu=arm1176jzf-s", "-mfpu=vfp", "-mfloat-abi=hard",
            "-ffreestanding", "-fno-builtin", "-fno-strict-aliasing", "-Wall", "-Wextra", "-Werror",
            "-Wno-unused-function", "-O3", *flags, "-I.", "-I", ROOT/"firmware", "-c", HERE/unit, "-o", unit+".o")
    # The existing launcher handles the warm handoff, the CDC endpoint and
    # the read-only model layout. Only compiler builtins are needed from Rust.
    script = (pillm/"link.ld").read_text().replace("/DISCARD/", """
        ASSERT(__runtime_end < 0x400000, "temporary front end overlaps Go")
        /DISCARD/""")
    require("temporary front end" in script, "linker layout")
    (out/"zero.ld").write_text(script)
    run(ld, "--gc-sections", "--defsym=__model_start=0x05000000", "-T", "zero.ld", "-Map=zero.map",
        image/"start.o", image/"cache.o", image/"hal.o", "monitor.c.o", "call.S.o",
        image/"target/armv6-none-eabihf/release/libsarashina_zero.a", "-o", "zero.elf")
    run(llvm/"llvm-objcopy", "-O", "binary", "zero.elf", "zero.bin")
    front = (out/"zero.bin").read_bytes()
    require(len(front)+0x8000 <= BASE and front[:20] == old[:20], "RAM header")
    data = front + bytes(BASE-0x8000-len(front)) + program
    data += bytes((-len(data))%4)
    require(len(data) <= 8 << 20, "RAM image length")
    (out/"kernel.img").write_bytes(data)
    meta = dict(suite=suite,uart_ready=True,sha256=sha256(data).hexdigest(), crc=CRC(data), size=len(data), go_len=len(program),
                go_entry=entry, return_crc=CRC(old), return_sha256=sha256(old).hexdigest())
    if counter=="dep":
        meta["counter0"] = "dep"
    (out/"image.json").write_text(json.dumps(meta, indent=2)+"\n")
    (out/"inputs.json").write_text(json.dumps(roster, indent=2)+"\n")
    print(meta)
    print("cases", len(roster), "methods", sum(len(v["methods"]) for v in roster))


if __name__ == "__main__":
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--pillm", type=Path, default=PILLM)
    ap.add_argument("--suite",choices=SUITES,default="primary")
    ap.add_argument("--out", type=Path)
    args = ap.parse_args()
    dest = OUT if args.suite=="primary" else OUT.with_name("zeroprobe-"+args.suite)
    build(args.pillm.resolve(),(args.out or dest).resolve(),args.suite)
