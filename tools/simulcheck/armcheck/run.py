"""Check five-trit storage, packed products, signed tables and auxiliary rows on raspi0.

All generated files stay in a fresh build directory. Only our ARM ELF and
generated input go into QEMU. We compare every single-precision output bit.
"""
import argparse
import hashlib
import os
from pathlib import Path
import select
import shutil
import struct
import subprocess
import sys
import tempfile
import time


HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[2]


def receive(out, shift, expected):
    args = [
        "qemu-system-arm", "-M", "raspi0", "-accel", "tcg,thread=single",
        "-icount", f"shift={shift},align=off,sleep=off",
        "-display", "none", "-serial", "stdio", "-monitor", "none", "-nic", "none",
        "-device", f"loader,file={out / 'guest.elf'},cpu-num=0",
        "-device", f"loader,file={out / 'input.bin'},addr=0x06000000,force-raw=on",
    ]
    result = bytearray()
    with (out / f"guest-{shift}.log").open("wb") as log, subprocess.Popen(
            args, stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, bufsize=0, stderr=log) as proc:
        try:
            deadline = time.monotonic() + 60
            while len(result) < len(expected):
                delay = min(8, max(0, deadline - time.monotonic()))
                if not select.select([proc.stdout], [], [], delay)[0]:
                    raise TimeoutError(f"guest stopped at {len(result)} bytes")
                chunk = proc.stdout.read(min(65536, len(expected)-len(result)))
                if not chunk:
                    raise EOFError(f"QEMU terminated at {len(result)} bytes")
                result.extend(chunk)
        finally:
            if proc.poll() is None:
                proc.terminate()
            try:
                proc.wait(timeout=3)
            except subprocess.TimeoutExpired:
                proc.kill()
                proc.wait()
            (out / f"answer-{shift}.bin").write_bytes(result)
    if result != expected:
        pos = next(i for i, (a, b) in enumerate(zip(result, expected)) if a != b) & ~3
        raise ValueError((shift, pos, struct.unpack_from("<I", result, pos),
                          struct.unpack_from("<I", expected, pos)))


def main():
    parser = argparse.ArgumentParser()
    parser.add_argument("--check", action="store_true", help="compare the output list to the archive")
    mode = parser.add_mutually_exclusive_group()
    mode.add_argument("--wide", action="store_true", help="exercise the nonbinary bases and extreme digits")
    mode.add_argument("--levels", action="store_true", help="check every certified three-digit base")
    mode.add_argument("--word", action="store_true", help="check the signed table kernel and word repair counts")
    mode.add_argument("--cert", action="store_true", help="check triple preparation, squared sums and row repairs")
    mode.add_argument("--chain", action="store_true", help="check linked verification and carry recovery")
    mode.add_argument("--geometry", action="store_true", help="verify mixed triples, a posteriori bounds and exact score checks")
    mode.add_argument("--quartet", action="store_true", help="check four rows with 5-bit or mixed-width carries")
    mode.add_argument("--middle", action="store_true", help="check right triples using only middle digits")
    mode.add_argument("--scaled", action="store_true", help="check scaled triples and nonfinite partial sums")
    mode.add_argument("--adjacent", action="store_true", help="check three adjacent observations, overflow and repair")
    mode.add_argument("--octets", action="store_true", help="test five and eight digits at exact FP32 limits")
    mode.add_argument("--couple", action="store_true", help="test long products, two-word sums and shared checks")
    mode.add_argument("--room", action="store_true", help="check shared left inputs, panel schedules and five-answer recovery")
    mode.add_argument("--waves", action="store_true", help="verify short-radix totals and in-place depth accumulation")
    mode.add_argument("--tall", action="store_true", help="verify band schedules within the final output")
    mode.add_argument("--turn", action="store_true", help="verify reuse across increasing and decreasing panels")
    mode.add_argument("--prefix", action="store_true", help="check tagged sums and selective long retries through 32768 terms")
    mode.add_argument("--sidon", action="store_true", help="exercise grouped checks, Gram bounds and eleven-digit recovery")
    mode.add_argument("--sixsum", action="store_true", help="verify cumulative bounds and selective second passes")
    mode.add_argument("--recenter", action="store_true", help="exercise streamed corrections and the pair marker")
    mode.add_argument("--weave", action="store_true", help="compare byte projections, separated weights and selective retries")
    mode.add_argument("--lean", action="store_true", help="verify left row packing and guard, maximum and column prefixes")
    opt = parser.parse_args()
    build = ROOT / "build"
    build.mkdir(exist_ok=True)
    # The guest combines a subset of Go sources with ARM-only types.
    # Keep its explicit "go build ." out of the host's "go test ./...".
    out = Path(tempfile.mkdtemp(prefix="_simul-arm.", dir=build))
    print(out, file=sys.stderr)
    fixtures = "wide_fixtures.go" if opt.wide or opt.levels else "fixtures.go"
    stem = "arm-levels" if opt.levels else "arm-wide" if opt.wide else "arm"
    shared = [HERE / "vfp_arm.s", ROOT / "tools/armprobe/guest/boot_arm.s"]
    tags = "armprobe"
    if opt.lean:
        stem, tags = "arm-lean", "armprobe,leanprobe"
        files = [HERE / "lean_fixtures.go", HERE / "lean_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "ladders_core.go",
                 HERE.parent / "twist_core.go",
                 HERE.parent / "room_core.go",
                 HERE.parent / "lean_head.go",
                 HERE.parent / "lean_panel.go",
                 HERE.parent / "lean_column.go"]
        command = ["go", "run", "lean_fixtures.go"]
    elif opt.weave:
        stem, tags = "arm-weave", "armprobe,weaveprobe"
        files = [HERE / "weave_fixtures.go", HERE / "weave_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "weave_core.go",
                 HERE.parent / "weave_tables.go"]
        command = ["go", "run", "weave_fixtures.go"]
    elif opt.recenter:
        stem, tags = "arm-recenter", "armprobe,recenterprobe"
        files = [HERE / "recenter_fixtures.go", HERE / "recenter_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "twist_core.go",
                 HERE.parent / "room_core.go",
                 HERE.parent / "prefix_core.go",
                 HERE.parent / "prefix_support.go",
                 HERE.parent / "recenter_core.go",
                 HERE.parent / "recenter_compact.go",
                 HERE.parent / "recenter_pairs.go"]
        command = ["go", "run", "recenter_fixtures.go"]
    elif opt.sidon or opt.sixsum:
        probe = "sixsum" if opt.sixsum else "sidon"
        stem, tags = "arm-" + probe, "armprobe," + probe + "probe"
        files = [HERE / "grampack_fixtures.go", HERE / (probe + "_guest_arm.go"),
                 HERE / "grampack_guest_arm.go",
                 HERE.parent / "geo_bits.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "sidon_core.go",
                 HERE.parent / "sidon.go"]
        extra = "sixsum" if opt.sixsum else "eleven"
        files.extend([HERE.parent / (extra + "_core.go"), HERE.parent / (extra + ".go")])
        command = ["go", "run", "grampack_fixtures.go", probe]
    elif opt.prefix:
        stem, tags = "arm-prefix", "armprobe,prefixprobe"
        files = [HERE / "prefix_fixtures.go", HERE / "prefix_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "twist_core.go",
                 HERE.parent / "room_core.go",
                 HERE.parent / "prefix_core.go",
                 HERE.parent / "prefix_schedule.go",
                 HERE.parent / "prefix_support.go"]
        command = ["go", "run", "prefix_fixtures.go"]
    elif opt.waves or opt.tall or opt.turn:
        stem, tags = ("arm-tall" if opt.tall else "arm-waves"), "armprobe,wavesprobe"
        fixtures = "tall_fixtures.go" if opt.tall else "waves_fixtures.go"
        files = [HERE / fixtures, HERE / "waves_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "ladders_core.go",
                 HERE.parent / "twist_core.go",
                 HERE.parent / "room_core.go",
                 HERE.parent / "norms_core.go",
                 HERE.parent / "waves_core.go"]
        files.extend([HERE / "turn_guest_arm.go", HERE.parent / "turn_core.go"])
        command = ["go", "run", fixtures]
        if opt.turn:
            stem = "arm-turn"
            files[0] = HERE / "turn_fixtures.go"
            files.append(HERE.parent / "turn.go")
            command = ["go", "run", "turn_fixtures.go", "turn.go", "turn_core.go",
                       "storage.go", "room_core.go"]
    elif opt.room:
        stem, tags = "arm-room", "armprobe,roomprobe"
        files = [HERE / "room_fixtures.go", HERE / "room_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "ladders_core.go",
                 HERE.parent / "couple_core.go",
                 HERE.parent / "joined_core.go",
                 HERE.parent / "room_core.go"]
        command = ["go", "run", "room_fixtures.go"]
    elif opt.couple:
        stem, tags = "arm-couple", "armprobe,coupleprobe"
        files = [HERE / "couple_fixtures.go", HERE / "couple_guest_arm.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go",
                 HERE.parent / "ladders_core.go",
                 HERE.parent / "twist_core.go",
                 HERE.parent / "couple_core.go"]
        command = ["go", "run", "couple_fixtures.go"]
    elif opt.octets:
        stem, tags = "arm-octets", "armprobe,octetsprobe"
        files = [HERE / "octets_fixtures.go", HERE / "octets_guest_arm.go",
                 HERE.parent / "storage.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "duet_core.go",
                 HERE.parent / "powers_core.go",
                 HERE.parent / "octets_core.go"]
        command = ["go", "run", "octets_fixtures.go"]
    elif opt.adjacent:
        stem, tags = "arm-adjacent", "armprobe,adjacentprobe"
        files = [HERE / "adjacent_fixtures.go", HERE / "adjacent_guest_arm.go",
                 HERE.parent / "digitcore.go",
                 HERE.parent / "adjacent_core.go",
                 HERE.parent / "adjacent.go"]
        command = ["go", "run", "adjacent_fixtures.go", "adjacent_core.go", "digitcore.go"]
    elif opt.scaled:
        stem, tags = "arm-scaled", "armprobe,scaledprobe"
        files = [HERE / "scaled_fixtures.go", HERE / "scaled_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "middle_core.go",
                 HERE.parent / "scaled_core.go", HERE.parent / "scaled.go"]
        command = ["go", "run", "scaled_fixtures.go", "middle_core.go", "scaled_core.go"]
    elif opt.middle:
        stem, tags = "arm-middle", "armprobe,middleprobe"
        files = [HERE / "middle_fixtures.go", HERE / "middle_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "middle_core.go", HERE.parent / "middle.go"]
        command = ["go", "run", "middle_fixtures.go", "middle_core.go"]
    elif opt.quartet:
        stem, tags = "arm-quartet", "armprobe,quartetprobe"
        files = [HERE / "quartet_fixtures.go", HERE / "quartet_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "quartet_core.go",
                 HERE.parent / "quartet_table.go", HERE.parent / "quartet.go"]
        command = ["go", "run", "quartet_fixtures.go"]
    elif opt.geometry:
        stem, tags = "arm-geometry", "armprobe,geometryprobe"
        files = [HERE / "geometry_fixtures.go", HERE / "geometry_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "geometry_core.go"]
        command = ["go", "run", "geometry_fixtures.go", "digitcore.go", "geometry_core.go"]
    elif opt.chain:
        stem, tags = "arm-chain", "armprobe,chainprobe"
        files = [HERE / "chain_fixtures.go", HERE / "chain_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "chain.go"]
        command = ["go", "run", "chain_fixtures.go"]
    elif opt.cert:
        stem, tags = "arm-cert", "armprobe,certprobe"
        files = [HERE / "cert_fixtures.go", HERE / "cert_guest_arm.go",
                 HERE.parent / "digitcore.go", HERE.parent / "checkrow.go", HERE.parent / "carry.go"]
        command = ["go", "run", "cert_fixtures.go"]
    elif opt.word:
        stem, tags = "arm-word", "armprobe,wordprobe"
        files = [HERE / "word_fixtures.go", HERE / "word_guest_arm.go"]
        command = ["go", "run", "-tags=armprobe", "word_fixtures.go"]
    else:
        files = [HERE / fixtures, HERE / "guest_arm.go", HERE / "wide_guest_arm.go", HERE.parent / "storage.go"]
        command = ["go", "run", fixtures, "storage.go"]
    for p in shared + files:
        shutil.copyfile(p, out / p.name)
    env = dict(os.environ, GOEXPERIMENT="")
    if opt.wide or opt.levels:
        for name in ("wide.go", "levels.go"):
            shutil.copyfile(HERE.parent / name, out / name)
            command.append(name)
    if opt.levels:
        command.append("levels")
    table = subprocess.check_output(command, cwd=out, env=env)
    env.update(GOOS="linux", GOARCH="arm", GOARM="6", CGO_ENABLED="0")
    subprocess.run(["go", "build", "-trimpath", "-buildvcs=false", "-tags=" + tags,
                    "-ldflags=-E main.boot -T 0x101000", "-o", "guest.elf", "."],
                   cwd=out, env=env, check=True)
    expected = (out / "expected.bin").read_bytes()
    for shift in (3, 7):
        receive(out, shift, expected)
    digests = "".join(f"{hashlib.sha256((out/name).read_bytes()).hexdigest()}  {name}\n"
                      for name in ("input.bin", "expected.bin"))
    (out / (stem + ".sha256")).write_text(digests)
    print(digests, file=sys.stderr, end="")
    archive = ROOT / "results/simulcheck"
    if opt.check:
        if table != (archive / (stem + ".csv")).read_bytes():
            raise ValueError("case metadata differs from the archive")
        if digests != (archive / (stem + ".sha256")).read_text():
            raise ValueError("input or reference differs from the archive")
    sys.stdout.buffer.write(table)


if __name__ == "__main__":
    main()
