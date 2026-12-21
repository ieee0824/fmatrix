"""Rebuild a pinned release and bound the streamed patch product paths.

Offline. This is a sum of named byte ranges, not high-water telemetry.
Only an exact binary match is accepted. Run in the corresponding checkout.
"""
import argparse
from hashlib import sha256
import json
import os
from pathlib import Path
import re
from shutil import which
import subprocess
from tempfile import TemporaryDirectory


RELEASES = {
    30: "9cd30395d9a5abcd9bfe58d4d39d91bcf03c85149b126d745b98194705309be6",
    27: "a13b25ef6fed9ddd19b4cb4966ce059092c7b74e1157af97adc11f4aab5b477a",
    28: "08826881cb2d441dc69b3c8e32666d8a743ead9d53a0afc226a5fb734d59a432",
    29: "69a6b7f5f26febc6ecb234ba0497f2a988af9b68bea2a1a674d45e291ecedd4f",
}
FLAGS = ("--target=arm-none-eabi", "-mcpu=arm1176jzf-s", "-mfpu=vfp")
# run dispatches the stream. Its computation command calls compute, and only
# the patch16 handler (also used by mode 56) is possible here. The other command returns a result chunk.
SELECTED = {"run": {"compute", "packed_result"}, "compute": {"patch16"}}
ASM = {"outer", "gather8", "gather16", "ref16_vector", "ref16_pipeline",
       "ref8_scalar", "ref8_vector", "ref8_pipeline"}
ASM.update(f"ref{width}_{hint}" for width in (8,16) for hint in ("nop", "out", "ids", "both"))


def build(folder, version=27):
    def run(*args):
        subprocess.run(args, cwd=folder, check=True)

    source = Path("firmware").resolve()
    ld = os.environ.get("LD_LLD") or which("ld.lld") or "/opt/homebrew/opt/lld@20/bin/ld.lld"
    run("clang", *FLAGS, "-mfloat-abi=hard", "-O3", "-ffp-contract=off",
        "-ffreestanding", "-fno-builtin", "-fno-strict-aliasing",
        "-Wall", "-Wextra", "-Werror", "-fstack-usage", "-c", source/"app.c", "-o", "app.o")
    run("clang", *FLAGS, "-c", source/"outer.S", "-o", "outer.o")
    run(ld, "-T", source/"app.ld", "app.o", "outer.o", "-o", "app.elf")
    run("llvm-objcopy", "-O", "binary", "app.elf", "app.bin")
    application = (folder/"app.bin").read_bytes()
    if sha256(application).hexdigest() != RELEASES[version]:
        raise ValueError(f"release code differs; use the pinned v{version} sources and toolchain")
    listing = subprocess.check_output(
        ["llvm-objdump", "--no-show-raw-insn", "--disassemble", folder/"app.elf"], text=True)
    return len(application), (folder/"app.su").read_text(), listing


def frames(stack, listing, version=27):
    sizes = {}
    for line in stack.splitlines():
        name, size, kind = line.split("\t")
        if kind == "static":
            sizes[name.rsplit(":", 1)[-1]] = int(size)
    calls, indirect, name = {}, set(), None
    for line in listing.splitlines():
        if label := re.fullmatch(r"[0-9a-f]+ <([^>]+)>:", line):
            name = label[1]
            calls[name] = set()
            continue
        if name is None or not re.match(r"\s*[0-9a-f]+:\s+", line):
            continue
        if target := re.search(r"\s+b(?:l|lx)?\s+0x[0-9a-f]+ <(\w+)>", line):
            calls[name].add(target[1])
        if re.search(r"\s+blx\s+r\d+", line):
            indirect.add(name)
        if name in ASM:
            if op := re.search(r"\s+(v?push)\s+\{([^}]+)\}", line):
                width = 8 if op[1] == "vpush" else 4
                sizes[name] = sizes.get(name, 0) + len(op[2].split(","))*width
            if re.search(r"\s+(?:sub|mov|bic)\s+sp,", line):
                raise ValueError("unhandled stack manipulation")
    reachable = {}

    def longest(name, path):
        if name in path or name in indirect or name not in sizes:
            raise ValueError(f"unresolved stack for {name}")
        reachable[name] = sizes[name]
        children = SELECTED.get(name, calls[name])
        if version >= 28 and name == "run":
            children = children | {"left_crc"}
        if not children <= calls[name]:
            raise ValueError("missing streamed dispatch")
        # Treat every tail call as retaining its parent for an upper bound.
        extra, trace = max((longest(child, path+[name]) for child in children),
                           default=(0, []))
        return sizes[name]+extra, [name, *trace]

    size, path = longest("run", [])
    return dict(sorted(reachable.items())), size, path


def report(app, stack, listing, request_and_product, version=27, mode=54):
    used, ceiling, path = frames(stack, listing, version)
    # Exactly one streamed request at a time. 16-byte transport header.
    # The packed output scratch may expand before reverting to raw bytes.
    chunk = 512 << 10
    regions = dict(matrix_request_and_product=request_and_product,
                   result_header=16, stream_state=(7 if version >= 28 else 5)*4,
                   receive_frame=16+16+4064, transmit_scratch=16+16+chunk+2*(chunk//1024),
                   application_image=app, application_stack_bound=ceiling)
    return dict(app_sha256=RELEASES[version], mode=mode, static_frames_bytes=used,
                longest_path=path, counted_regions_bytes=regions,
                sum_of_counted_regions_bytes=sum(regions.values()))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--version", type=int, choices=RELEASES, default=27)
    parser.add_argument("--plan", type=Path, default=Path("results/tiles-8192-plan.json"))
    args = parser.parse_args()
    plan = json.loads(args.plan.read_text())
    peak = max(r["encoded_bytes"]+24+r["output_bytes"] for r in plan["tiles"])
    mode = plan["tiles"][0]["mode"]
    modes = {54}
    if args.version >= 29:
        modes |= {56, 57, 58, 59, 60}
    if args.version >= 30:
        modes.update(range(61,83))
    if (mode not in modes or
            peak != plan["max_request_plus_product_bytes"] or any(
                r["mode"] != mode or not r["stream"] for r in plan["tiles"])):
        raise ValueError("expected a supported streamed patch plan")
    with TemporaryDirectory() as directory:
        print(json.dumps(report(*build(Path(directory),args.version), peak,args.version,mode), indent=2))
