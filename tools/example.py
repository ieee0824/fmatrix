"""Produce two deterministic, row-major, little-endian FP32 matrices for fmctl."""
from pathlib import Path
import struct


def write_matrix(path, values):
    with path.open("xb") as f:
        f.write(struct.pack("<4096f", *values))


def generate():
    dest = Path("build")
    dest.mkdir(exist_ok=True)
    # Four distinct rows, each with four exact signed scales.
    a = [((7 * (i % 4) + j * j + i % 4 * j) % 15 - 7) * (1, -1, 2, -2)[(i // 4) % 4]
         for i in range(64) for j in range(64)]
    b = [((3 * i + i * j + 2 * j) % 13 - 6) for i in range(64) for j in range(64)]
    write_matrix(dest / "a.f32", a)
    write_matrix(dest / "b.f32", b)
    write_matrix(dest / "reference.f32",
                 [sum(a[i * 64 + k] * b[k * 64 + j] for k in range(64))
                  for i in range(64) for j in range(64)])


if __name__ == "__main__":
    generate()
