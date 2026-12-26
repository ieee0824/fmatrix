"""Finite checks for Sections 7-8. No input or benchmark files required."""
from math import comb


def signed16(z):
    return ((z+32768) & 65535)-32768


def check():
    # Test the odd factor of every residue. The independent exhaustive
    # signed recovery check only needs to consider the remaining power of 2.
    for r in range(1, 65536):
        p = r & -r
        assert (r*pow(r//p, -1, 65536)) & 65535 == p
    for s in range(17):
        residues = {signed16(y << s) for y in range(-2048, 2033)}
        assert (len(residues) == 4081) == (s <= 4)
        if s <= 4:
            assert all((signed16(y << s) >> s) == y for y in range(-2048, 2033))
        else:
            assert signed16(-2048 << s) == signed16(0)
    # Each selected or unselected bit is realizable with a degree-16
    # completion for every local mask and each balanced group width.
    for n, g, full, half in ((28, 4, 448, 256), (28, 5, 224, 128),
                              (32, 4, 896, 512), (32, 5, 384, 224)):
        widths = [(n+i)//g for i in range(g)]
        for w in widths:
            assert all(comb(n-w, 16-j) for j in range(w+1))
        sizes = [1 << w for w in widths]
        assert sum(sizes)-max(sizes)//2 == full
        assert sum(sizes)//2 == half
    print("All 65536 multipliers classified, 4 shape counts checked")


if __name__ == "__main__":
    check()
