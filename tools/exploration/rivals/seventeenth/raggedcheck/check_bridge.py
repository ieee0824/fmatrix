"""Cross-check how a single mixed-radix digit bounds the two-axis index."""
from itertools import product
from math import isqrt
from pathlib import Path
import sys

sys.path.insert(0, str(Path(__file__).resolve().parents[1]/"table"))
from check_orbits import find_length


def minimum(word, u, r, weight):
    # Charge only changed values (D), allowing either base for free.
    groups = [[0, 0] for _ in range(r)]
    for i,v in enumerate(word):
        groups[i//u%r][v] += 1
    return min(sum(min(n[1-base],weight+n[base]) for n in groups)
               for base in (0, 1))


def check():
    count = 0
    for m in range(2, 11):
        for word in product((0,1), repeat=m):
            beta = find_length(word)
            for u in range(1, m):
                for r in range(2, (m-1)//u+2):
                    weight = min(u,(m+u*r-1)//(u*r))
                    assert weight <= 1+isqrt((m-1)//r)
                    assert beta <= minimum(word,u,r,weight)
                    count += 1
    for n in range(2, 25):
        word = tuple(i//n%2 for i in range(2*n*n))
        assert find_length(word) == n
        assert minimum(word,n,2,1) == 1
    print("verified",count,"digit comparisons and 23 sharp examples")


if __name__ == "__main__":
    check()
