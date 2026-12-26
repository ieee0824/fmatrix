"""固定窓504/512の6穴検算。check838.py と同じディレクトリに置く。"""
from itertools import combinations
from check838 import verify, windows as base


def windows():
    left, right = base()
    for pair in ((3,4), (3,5)):
        for zero in range(3):
            right.remove((zero,) + pair)
        for point in (12,13,14,15,16):
            right.add(pair + (point,))
    assert (len(left),len(right),len(left|right)) == (504,512,832)
    return left,right


if __name__ == "__main__":
    verify(*windows())
