"""Exact audits of the sphere bound, the two-byte obstruction and nine trits.

python3 -B tools/trit_review_29.py [--peers]
For the two separate finite searches see trit_review_29.go.
No timings, input files or generated data files are needed.
"""

import argparse
from fractions import Fraction as F
from itertools import product
from math import gcd

KMAX = 65408


def sphere():
    # Use only 8^3 cubes and |d_i| <= 85. Check all odd residues modulo 8.
    grid = range(-7, 8, 2)
    def cost(u):
        x = u % 16
        return min(x, 16-x)**2

    gains = set()
    for w in product((1, 3, 5, 7), repeat=3):
        dist = [[tuple(cost(x-2*h*b) for h in range(8))
                 for x in grid] for b in w]
        new = sum(min(sum(x) for x in zip(a,b,c,strict=True))
                  for a,b,c in product(*dist))
        old = 3*64*sum(x*x for x in grid)
        gains.add(F(old-new, 512*16**2))
    for m in range(256):
        g = gcd(m, 256)
        vals = [m*x % 256 for x in range(256)]
        num = sum(x*x for x in vals)*256 - sum(vals)**2
        assert num*12 == 256**2*(256**2-g*g)

    n = 3*243**2
    vol = 8*F(22,7)**2/15
    lower5 = F(5,7)**5*(n/(256*vol))**2
    plain = 5*(F(10*256,12*243)+F(2,3)*F(85,256)**2+F(1,12))
    top = plain - min(gains)

    assert min(gains) == F(303,2048)
    assert top < F(5026,1000) < plain
    assert lower5 > F(5026,1000)**5
    # Each nonzero difference at the last position survives modulo 3.
    for j in (1, 2):
        assert all((j*x)%3 for x in (-2,-1,1,2))
    assert len({a+3*b for a,b in product((-1,0,1),repeat=2)}) == 9
    print("8^3 cells", sorted(gains), "upper", top, "lower > 5.026")


def schur():
    # A cofactor retains 6 or 5 pivots. The lower two entries of all
    # other columns land in the SAME square plus that many line segments.
    # Zero generators can only shrink this set. Maximize separately over
    # each column, and over the first row of a three-column minor.
    assert 37*511**2 < 5**10 and 37 > 2**5
    for m in (5,6):
        bound = shapes = 0
        for a in range(m+1):
            for b in range(m-a+1):
                for c in range(m-a-b+1):
                    d = m-a-b-c
                    shapes += 1
                    pts = {(i*(a+1) + h*c+l*d, j*(b+1)+h*c-l*d)
                           for i,j,h,l in product((-1,1), repeat=4)}
                    origin = pts if m==5 else {(0,0)}
                    for (x,y),(s,t),(u,v) in product(pts,pts,origin):
                        bound = max(bound,abs((x-u)*(t-v)-(y-v)*(s-u)))
        assert (shapes,bound)==((56,84) if m==5 else (84,50))
        print("retained pivots",m,"shapes",shapes,"cofactor cap",bound)
    holes = 256**2-3**10
    assert 141**2 > 3*holes and 68*116 > holes


def shared():
    # Two pivot edges out of a common vertex. Give the two columns
    # consistent signs. The combined cofactor has first row x1+x2.
    # Lower coordinates have 4 free segments plus the unit square and
    # the two omitted pivot generators (1,gi), gi in {0,1}^2.
    # Evaluate the support function of the third column in the normal
    # direction of the first two; dropping the smallest contribution
    # enforces at least one absent coefficient.
    cap = zero = cases = 0
    corners = list(product((0,1), repeat=2))
    for a in range(5):
        for b in range(5-a):
            for c in range(5-a-b):
                d = 4-a-b-c
                pts = {(i*(a+1) + h*c+l*d, j*(b+1)+h*c-l*d)
                       for i,j,h,l in product((-1,1), repeat=4)}
                for i,g in enumerate(corners):
                    for f in corners[i:]:
                        cases += 1
                        vs = {(1+s,x+g[0]+s*f[0],y+g[1]+s*f[1])
                              for x,y in pts for s in (-1,1)}
                        for (z,x,y),(w,u,v) in product(vs,repeat=2):
                            r,p,q = x*v-y*u, y*w-z*v, z*u-x*w
                            vals = [abs(r+p*j+q*k) for j,k in (g,f)]
                            vals.extend([abs(p)]*(a+1)+[abs(q)]*(b+1))
                            vals.extend([abs(p+q)]*c+[abs(p-q)]*d)
                            cap = max(cap, sum(vals))
                            zero = max(zero, sum(vals)-min(vals))
    assert (cases, cap, zero) == (350,128,124)
    print("merged coefficients", cases, cap, zero)


def s8(x):
    return (x+128)%256-128


def s32(x):
    return (x+2**31)%2**32-2**31


def project(row):
    a,b,c,d,e,f,g,h,t = row
    p = a - 3*b - 9*c - 64*d + 18*t
    q = 2*e - 10*f - 28*g - 86*h + t
    u,v,w = (s8(j*p) for j in (4,28,84))
    r,s,k = (s8(j*q) for j in (3,9,27))
    i = s8(u ^ ((q & 1)<<7))
    assert i == s8(u-128*q)
    return p,q,u,v,w,r,s,k,i


def recover(acc, bias=84):
    p,q,u,v,w,r,s,h,i = acc
    d = s32(u-i)
    z = s32(w+bias)
    # SQDMULH is a signed high-half operation, NOT low 32 then shift.
    a = z*(3<<23)//(1<<31) + (u>>8)
    return (a, s32(z-3*v)>>8, s32(v-3*u-4*i)>>8, s32(u-4*p)>>8,
            s32(s32(5*h)+r-q-s-d)>>8, s32(h-3*s)>>8,
            s32(s-3*r)>>8, s32(r-3*q)>>8, d>>7)


def nine():
    # Derive the 9x9 integer matrix from unit columns, then check the
    # entire ternary cube including carries and folds of the lower byte.
    coeff = [project(tuple(int(i==j) for i in range(9))) for j in range(9)]
    matrix = tuple(zip(*coeff,strict=True))
    maxima = tuple(sum(map(abs,r)) for r in matrix)
    assert maxima == (95,127,124,124,124,125,127,125,108)

    codes = set()
    overflow = False
    for row in product((-1,0,1),repeat=9):
        vals = project(row)
        codes.add(vals[:2])
        assert vals == tuple(sum(x*y for x,y in zip(row,r,strict=True)) for r in matrix)
        assert vals[2]-vals[8] == 128*row[-1]
        for right in (-128*KMAX, 127*KMAX):
            acc = tuple(right*x for x in vals)
            expected = tuple(right*x for x in row)
            assert recover(acc) == expected == recover(acc,85)
            overflow |= s32(5*acc[7]) != 5*acc[7]
    assert overflow and len(codes)==3**9
    # On a unit input U=4 times the right. Its residue spans the whole
    # subgroup. The exact floor identity therefore requires these biases.
    residues = {4*r%256 for r in range(-128,128)}
    assert [b for b in range(256) if all(0<=3*b-r<256 for r in residues)] == [84,85]
    assert recover(tuple(-x for x in coeff[0]),83)[0]==-2
    assert recover((0,)*9,86)[0]==1
    assert max(maxima)*128*KMAX + 85 < 2**31
    assert 256*128*KMAX + 85 < 2**31 == 256*128*65536
    assert recover(tuple(128*65536*x for x in coeff[1]))[1]==-128*65536
    print("two-byte codewords",len(codes),"bias 84,85","K=65536 wrap reproduced")


def cost9(m,k,n,rows):
    """Count main groups only. Include one right transpose for width 4."""
    groups,tail = divmod(m,18)
    wide = n==4
    assert n in (1,2,4) and (rows==18 or rows==36 and not wide)
    pairs = groups//2 if rows==36 else 0
    singles = groups-2*pairs
    u = k//32
    # Four K8 pieces per K32. Each needs seven byte operations and
    # nine SIMD products per active output pair. A uses two loads.
    per = 4*(7+9*(2 if wide else 1))+2
    fixed = (11 if wide else 14) if groups else 0
    body = (65 if n==1 else 78)*pairs + {1:51,2:42,4:79}[n]*singles
    passes = singles+pairs
    scan = fixed + body + (groups*per + passes*{1:3,2:8,4:4}[n])*u
    prep = 4+34*(k//128) if wide and groups else 0
    return scan+prep, 4*groups*k+tail*(k//4), n*k*passes


def peers():
    from trit_nine_stream import price as stream
    from trit_nine_wide import price as wide
    from trit_review_26 import price as span
    from trit_review_28 import core as lut, affine
    from trit_span import price as four
    affine()
    for m,k in product((1,17,18,19,35,36,37,53,54,719,720,721),
                       (128,256,1024,65408)):
        for n,rows in ((1,18),(1,36),(2,18),(2,36),(4,18)):
            d = wide(m,k) if n==4 else stream(m,k,n,rows)
            assert cost9(m,k,n,rows)==(d.get("with_right",d["total"]),d["left"],d["b_read"])

    first = {}
    for k in range(128,KMAX+1,128):
        t = k//32
        for n in (1,2):
            val = cost9(720,k,n,36)[0]
            rival = span(720,k,n,"base",48).instructions
            assert val-rival == (261-45*t if n==1 else 701-20*t)
            if val < rival:
                first.setdefault(("stream",n),k)
        for r in range(1,6):
            mark = four(144*r,k)
            val = cost9(144*r,k,4,18)[0]
            assert 2*(val-mark["pair"]) == 8+544*r+(4*r-15)*t
            if val < mark["pair"]:
                first.setdefault(("wide",r),k)
        assert 2*(val-mark["total"]) == 2626-355*t
    assert first=={("stream",1):256,("stream",2):1152,("wide",1):1664,
                   ("wide",2):5120,("wide",3):17536}
    print("first k with fewer A64 instructions", first)
    for k in (128,256,1024,1152,65408):
        for n in (1,2,4):
            val = cost9(720,k,n,36 if n<=2 else 18)[0]
            if n==4:
                mark = four(720,k)["pair"]
                ls = [lut(720,k,n,10,True)["total"]+4+34*(k//128)]
            else:
                mark = span(720,k,n,"base",48).instructions
                ls = [lut(720,k,n,x,True)["total"] for x in (30,40)]
            print("m720 k n nine span lookup", k,n,val,mark,*ls)


if __name__=="__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--peers",action="store_true")
    opts = parser.parse_args()
    sphere()
    schur()
    shared()
    nine()
    if opts.peers:
        peers()

