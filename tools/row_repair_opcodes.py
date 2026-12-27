"""Audit widening, accumulation and narrowing of sparse ARM64 updates."""
from argparse import ArgumentParser
from pathlib import Path
import re

from row_rounded_asm import verify_opcodes

ROOT = Path(__file__).resolve().parents[1]/"internal/indexpanel"


def verify(compiler):
    # SUM16 is shared with the contiguous direct control.
    header = (ROOT/"direct16_arm64.h").read_text()
    ops = [("SADDL", 0, 16, 17), ("SADDL", 1, 18, 19),
           ("SADDL", 2, 16, 17), ("SADDL", 3, 18, 19)]
    ops.extend(("SADDW", j, j, j+16) for _ in range(2) for j in range(4))
    text = (ROOT/"repair_arm64.s").read_text()
    raw = re.findall(r"WORD \$(0x[0-9a-fA-F]+)", header)
    for code, (name, dst, x, y) in zip(raw, ops, strict=True):
        width = "8B" if name == "SADDL" else "8H"
        text += f"\nWORD ${code} // {name} V{dst}.8H,V{x}.{width},V{y}.8B"
    verify_opcodes(text, compiler)


if __name__ == "__main__":
    p = ArgumentParser(description=__doc__)
    p.add_argument("--clang", default="clang")
    verify(p.parse_args().clang)
