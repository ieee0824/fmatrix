"""固定窓510/511。check829.py と check838.py を同じディレクトリに置く。"""
from itertools import combinations
from check829 import windows as base
from check838 import verify


def windows():
    left,right = base()
    for four, pair in zip((12,13,14), combinations((19,20,21),2)):
        left.remove((four,) + pair)
        for zero in range(3):
            left.add((zero,) + pair)
    assert (len(left), len(right), len(left|right)) == (510,511,826)
    return left,right


if __name__ == "__main__":
    verify(*windows())
