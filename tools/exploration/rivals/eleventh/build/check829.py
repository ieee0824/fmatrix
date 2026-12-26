"""固定窓504/511の6穴検算。check838.py と同じディレクトリに置く。"""
from itertools import combinations
from check838 import verify, windows as base


def windows():
    left, right = base()
    for pair in combinations((3,4,5), 2):
        for zero in range(3):
            right.remove((zero,) + pair)
        for point in (12,13,14,15,16):
            right.add(pair + (point,))
    for t in ((0,1,15), (0,2,16), (1,2,17)):
        right.remove(t)
    assert (len(left),len(right),len(left|right)) == (504,511,829)
    return left,right


if __name__ == "__main__":
    verify(*windows())
