"""Assemble named ARM1176 instructions and verify all literal A32 words."""
from argparse import ArgumentParser
from pathlib import Path
import re
import struct
from subprocess import run
from tempfile import TemporaryDirectory

ROOT = Path(__file__).resolve().parents[1]/"internal/indexpanel"
OPCODES = {
    0xe18380d5: "ldrd r8, r9, [r3, r5]",
    0xe18360d5: "ldrd r6, r7, [r3, r5]",
    0xe18c60d5: "ldrd r6, r7, [r12, r5]",
    0xe6188f16: "sadd16 r8, r8, r6",
    0xe6199f17: "sadd16 r9, r9, r7",
    0xe6388f16: "shadd16 r8, r8, r6",
    0xe6399f17: "shadd16 r9, r9, r7",
    0xe6bf4078: "sxth r4, r8",
    0xe6bf6079: "sxth r6, r9",
    0xe6bf5079: "sxth r5, r9",
}


def check(compiler):
    found = {int(word, 16) for name in ("degree_arm.s", "holes_arm.s", "projection_arm.s", "projection_stream_arm.s", "holes_width_arm.h", "holes_join_arm.s")
             for word in re.findall(r"\bWORD\s+\$(0x[0-9a-fA-F]+)", (ROOT/name).read_text())}
    if found != OPCODES.keys():
        raise ValueError("check new or removed raw encodings")
    with TemporaryDirectory() as folder:
        obj = Path(folder)/"words.o"
        source = ".syntax unified\n.arm\n.text\n"+"\n".join(OPCODES.values())+"\n"
        run([compiler, "-target", "arm-linux-gnueabi", "-mcpu=arm1176jzf-s", "-x", "assembler",
             "-c", "-o", obj, "-"], text=True, input=source, check=True)
        obj = obj.read_bytes()
    if obj[:6] != b"\x7fELF\x01\x01":
        raise ValueError("expected ELF32 LE")
    start, = struct.unpack_from("<I", obj, 32)
    size, count = struct.unpack_from("<HH", obj, 46)
    code = bytearray()
    for j in range(count):
        section = start+j*size
        flags, = struct.unpack_from("<I", obj, section+8)
        if flags & 4:
            p, n = struct.unpack_from("<II", obj, section+16)
            code.extend(obj[p:p+n])
    for (v,), (want, op) in zip(struct.iter_unpack("<I", code), OPCODES.items(), strict=True):
        if v != want:
            raise ValueError(f"{op} assembled as {v:#010x} instead of {want:#010x}")
    print("verified", len(OPCODES), "ARM1176 instructions")


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--clang", default="clang")
    check(p.parse_args().clang)
