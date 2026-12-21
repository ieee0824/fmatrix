"""Exercise the actual Go client, serial framing and ARM code via a private PTY."""
import csv
import json
from pathlib import Path
import re
import struct
import sys
from tempfile import TemporaryDirectory

from virtual import board, makecard


def matrix(folder, name, values):
    path = folder / (name + ".f32")
    path.write_bytes(struct.pack(f"<{len(values)}f", *values))
    return path


def products(run, folder, m, k, n, formats, stream):
    # Small integral dot products, including alternating signed scales.
    a = [((7 * (i % 4) + j * j + i % 4 * j) % 15 - 7) * (1, -1, 2, -2)[(i // 4) % 4]
         for i in range(m) for j in range(k)]
    b = [(3 * i + i * j + 2 * j) % 13 - 6 for i in range(k) for j in range(n)]
    left, right = matrix(folder, "a", a), matrix(folder, "b", b)
    expected = matrix(folder, "ref", [sum(a[i*k+l]*b[l*n+j] for l in range(k))
                                      for i in range(m) for j in range(n)]).read_bytes()
    for name in formats:
        path = folder / f"out-{m}-{name}-{int(stream)}.f32"
        flags = ["-stream"] if stream else []
        r = run("-a", left, "-b", right, "-out", path, "-m", str(m), "-k", str(k),
                "-n", str(n), "-format", name, "-verify", *flags, "mul")
        assert "max normalized error 0\n" in r.stdout and path.read_bytes() == expected, name
    print(f"PASS {m}x{k}x{n} stream={stream} all {m*n} values exact for", ",".join(formats), flush=True)


def suite(client="build/fmctl"):
    with TemporaryDirectory() as tmp:
        folder = Path(tmp)
        img = folder / "test.img"
        makecard(img)
        with board(img, client=client) as run:
            startup = run("check")
            assert "generation=1" in startup.stderr
            versions = re.findall(r"app=(\d+) ", startup.stdout)
            assert len(versions) == 4 and len(set(versions)) == 1
            version = int(versions[0])
            print("PASS check and virtual SD boot, no USB timings", flush=True)
            all_formats = "auto memory dense stripe dict fused combined patch compact wide adaptive packed dsp scaled8 dsp-slab scaled8-slab adaptive24 row16 row16-combined affine8 affine8-slab scalar4 vector4 scalar4-24 vector4-24 vector4-w16 vector4-w32 vector4-w64 vector4-w32h16 vector4-w32h128 scalar4-w32 vector4-w16-24 vector4-w32-24 vector4-w64-24 vector4-w32h16-24".split()
            for stream in [False, True]:
                products(run, folder, 64, 64, 64, all_formats, stream)
                flags = ["-pack-output"] if stream else []
                args = ["-a", folder / "a.f32", "-b", folder / "b.f32",
                        "-m", "64", "-k", "64", "-n", "64", "-json",
                        "-format", "scaled8-slab", *flags]
                rec = json.loads(run(*args, "-out", folder / f"staged{stream}.f32",
                                     "-verify", "mul").stdout)
                assert rec["stream"] == stream and rec["fits"]
                assert rec["verified_elements"] == 4096 and rec["max_normalized_error"] == 0
                assert rec["different_from_rounded_fp64"] == 0 and rec["mode"] == 22
                assert rec["upload_ns"] > 0 and rec["command_ns"] > 0
                assert ("download_ns" in rec) == stream
                assert (rec["returned_bytes"] < rec["output_bytes"]) == stream
                assert (rec["packed_chunks"] == 1) == stream
                assert sum(rec.get(k, 0) for k in ("upload_ns", "command_ns", "download_ns")) <= rec["transfer_compute_ns"]
                print("PASS verified JSON, phase timers, stream", stream, flush=True)
            products(run, folder, 513, 9, 257, ["dsp", "scaled8", "dsp-slab", "scaled8-slab"], True)
            big = run("-m","513","-k","9","-n","257","-a",folder / "a.f32",
                      "-b",folder / "b.f32","-out",folder / "two-chunks.f32",
                      "-verify","-format","dsp","-json","-pack-output","-progress","mul")
            rec = json.loads(big.stdout)
            for marker in ("upload bytes 100%", "Pi computing", "decoded output bytes 100%",
                           "checked rows 100%", "writing FP32 output"):
                assert big.stderr.count(marker) == 1, big.stderr
            assert rec["packed_chunks"] == 2 and rec["verified_elements"] == 513*257
            assert (folder / "two-chunks.f32").read_bytes() == (folder / "ref.f32").read_bytes()
            print("PASS two packed fragments, exact full output", flush=True)
            residuals = [
                ("diagonal", "137x129x65", "patch,patch16,patch16-combined,row16,packed,dsp-slab"),
                ("diagonal", "257x1103x11", "patch16,patch16-combined"),
                ("noisy", "171x131x17", "packed,patch,patch16,patch16-combined"),
            ] if version >= 27 else []
            if version >= 29:
                residuals.append(("diagonal", "131x129x69",
                    "patch16,patch16-combined,patch8,patch8-combined,patch16-vector,patch16-pipe,patch8-scalar,patch8-vector"))
            if version >= 28:
                for kind, method in [("diagonal","patch16-combined"),
                                     ("normal","vector4-w32h128-24")]:
                    r = run("-kind",kind,"-only",method,"-shapes","131x129x37",
                            "-placement","-verify-log","-rounds","2","bench")
                    rows = list(csv.DictReader(r.stdout.splitlines()))
                    assert len(rows) == 12
                    assert all(int(row["version"])==version and
                               0 <= float(row["max_error"]) <= 2e-5 for row in rows)
                    names = [row["method"] for row in rows]
                    assert names[:4] == [f"{method}@{i}" for i in range(4)]
                    assert set(names[4:8]) == set(names[:4]) and names[8:] == names[4:8][::-1]
                    sums = re.findall(r"sha256=([0-9a-f]{64})",r.stderr)
                    assert len(sums) == 4 and len(set(sums)) == 1
                    print("PASS",method,"four stream placements",flush=True)
            for kind, shape, names in [
                *residuals,
                ("gain", "129x127x35", "ijk,ikj,panel,joined,literal,scaled,fused,literal-fused"),
                ("gain", "129x127x35", "stripe,vfp,patch,packed,combined,row16,literal-row16,row16-combined"),
                ("gain", "131x1103x11", "fused,row16,row16-combined,literal-row16"),
                ("gain", "149x519x9", "fused,row16,row16-combined,literal-row16"),
                ("spread", "31x63x19", "compact,compact32,wide,adaptive,adaptive24"),
                ("random", "37x127x273", "packed,adaptive,adaptive24,scalar4,vector4,scalar4-24,vector4-24"),
                ("random","67x65x277","packed,vector4-w16,vector4-w32,vector4-w64,vector4-w32h16,vector4-w32h128,scalar4-w32"),
                ("spread","131x19x71","adaptive24,vector4-w16-24,vector4-w32-24,vector4-w64-24,vector4-w32h16-24"),
                ("spread", "19x65x9", "packed,adaptive24,scalar4,vector4,scalar4-24,vector4-24"),
                ("normal","137x65x267","packed,vector4-w32h128-24,panel4,panel4-24"),
                ("random","33x127x513","panel4,panel4-24,vector4-w32h128"),
                ("spread","257x67x129","panel4,panel4-24,vector4-w32h128-24"),
                ("bytes", "31x63x19", "dsp,dsp-slab"),
                ("axes", "31x63x19", "packed,adaptive,scaled8,scaled8-slab"),
                ("axes", "23x197x131", "scaled8,scaled8-slab"),
                ("bytes", "7x8192x9", "dsp,dsp-slab,scaled8-slab,affine8,affine8-slab"),
                ("u8-15", "33x67x19", "packed,csr8,tile8,tile8-16,tile8-64,tile8-128,tile8-separate,affine8-slab"),
                ("u8-55", "71x157x65", "pair8,pair8-full,pair8-match,packed,csr8,tile8,affine8-slab"),
                ("u8-35", "73x127x99", "pair8,pair8-match,pair8-2x2,pair8-match-2x2"),
                ("binary","35x256x13","signs,ternary,packed"),
                ("mixed","19x36x11","signs,ternary,dsp"),
                ("mixed","17x8192x8","signs,ternary"),
                ("ternary","9x1321x7","signs,ternary"),
            ]:
                r = run("-kind", kind, "-only", names, "-shapes", shape, "-rounds", "1", "bench")
                data = list(csv.DictReader(r.stdout.splitlines()))
                assert len(data) == 2 * len(names.split(",")), r.stderr
                assert {v["method"] for v in data} == set(names.split(","))
                assert all(float(v["max_error"]) <= 2e-5 for v in data)
                print("PASS", shape, kind, names, flush=True)
            assert "generation=1" in run("ram").stderr
            assert "generation=2" in run("install").stderr
        with board(img, client=client) as run:
            assert "slot=1 generation=2" in run("check").stderr
        print("PASS RAM staging, SD installation and boot of second generation", flush=True)


if __name__ == "__main__":
    suite(*sys.argv[1:])
