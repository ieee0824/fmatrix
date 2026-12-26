"""Check the refinements in REVIEW.md independently of DENSE12.md."""
from fractions import Fraction as F
from math import ceil

def B(u):
    return (max(0, u*(u-4)) + 7)//8

for u in range(13):
    for t in range(u+1):
        v = u-t
        b = max(B(u), (v*(v-3)+5)//6)
        if u == 12 and v == 10:
            b = max(b, 14)
        assert -3240 + 2385*(12-u) + 1000*b + 25*(u+8)*t >= 10000

for j in range(13, 21):
    m = 21-j
    for u in range(j+1):
        assert 574*j*m - 1812*m*(m-1)//2 + 265*(j-u)*m + 1000*B(u) >= 10000

for u in range(22):
    assert max(1000*B(u), 49*20*(21-u)) >= 10000

rows = ((21,11,204,-8400), (22,11,194,-16296),
        (21,10,140,-29440), (22,10,134,-40464))
for a, j, alpha, expected in rows:
    w, m = a-1, a-j
    assert (148+alpha)*m <= (50*w-296)*(j-1)//2
    base = (50*w-426)*j*m - (852+48*w)*m*(m-1)//2
    assert base + min(alpha*(j-u)*m + 50*w*B(u) for u in range(j+1)) == expected

assert ceil(11976 + F(46,74) + F(2000,148)) == 11991
assert ceil(11976 + F(46,74) + F(28,148)) == 11977

for a, j, alpha, expected in rows:
    rem = 2-(12-j)
    least = (4-int(a == 21))*F(10000, 20) + F(expected, a-1)
    assert least >= 28
    if rem:
        for a2, j2, _, expected2 in rows[:2]:
            mixed = ((4-int(a == 21)-int(a2 == 21))*F(10000, 20)
                     + F(expected, a-1) + F(expected2, a2-1))
            assert mixed >= 28
print("12-point bound 11991, up to two points short 11977")
