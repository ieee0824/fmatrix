"""Matched controls for selecting all, none or part of an incidence dictionary."""
from array import array
from random import Random

if __package__:
    from .armprobe.product_cases import Problem
else:
    from armprobe.product_cases import Problem


def problems():
    for m, k, width in ((64, 512, 4), (64, 512, 5), (512, 2048, 32)):
        a = array("b", [0])*(m*k)
        for i in range(m):
            # One class of width pairs per block of 64 consecutive rows.
            # The first two cases differ by exactly one such pair.
            row = memoryview(a)[i*k:(i+1)*k]
            for j in range(width):
                row[4*j] = -128+i//64
                row[4*j+2] = 127-i//64
            # One private pair and one slot used by two non-adjacent rows.
            row[141] = i % 256-128
            row[143] = i//256+1
            row[164+4*(i % (m//2))] = 1
        b = array("b", Random(8374+k).randbytes(4*k))
        yield Problem(f"partial-{m}-{width}", m, k, 4, a, b)
