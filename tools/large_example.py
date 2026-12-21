"""Exact dyadic 1536-square input. Verify with fmctl -verify mul."""
from pathlib import Path
from random import Random
from struct import pack

n, width = 1536, 64
rng = Random(73)
dest = Path("build")
dest.mkdir(exist_ok=True)
book = [[rng.randrange(1, 17) for _ in range(n)] for _ in range(8)]
with (dest / "large-a.f32").open("xb") as out:
    for i in range(n):
        row = []
        for j in range(0, n, width):
            base = rng.choice(book)
            scale = rng.choice([-4, -2, -1, 1, 2, 4])
            row.extend(scale * v for v in base[j:j+width])
        out.write(pack("<1536f", *row))
with (dest / "large-b.f32").open("xb") as out:
    for i in range(n):
        values = [rng.randrange(-127, 128) / 128 for _ in range(n)]
        out.write(pack("<1536f", *values))
