"""Exact occurrence counts for the uniform family; expectation uses float64."""
from collections import Counter
from math import comb,expm1,log1p
import check as c

ROWS = 128*comb(23,15)


def occurrences():
    freq = [0]*9678
    for i in range(c.N):
        for a in range(1,c.W[i]+1):
            left = 24-a
            for j in ((i+1)%c.N,(i+2)%c.N):
                width = min(left,c.W[j])
                assert width > 0
                subtotal = 0
                for m in range(1 << width):
                    t = comb(23-width,15-m.bit_count())
                    freq[c.REG[j]+m] += t
                    subtotal += t
                assert subtotal == comb(23,15)
                left -= width
            assert left == max(0,c.K[i]-a)
            subtotal = 0
            for h in range(1 << (a-1)):
                first = (2*h+1) << (c.W[i]-a)
                for tail in range(1 << left):
                    t = comb(24-a-left,16-first.bit_count()-tail.bit_count())
                    if tail:
                        before = ((a-1) << (c.K[i]-1)) - (1 << (a-1)) + 1
                        idx = c.END[i]+before+h*((1 << left)-1)+tail-1
                    else:
                        idx = c.REG[i]+first
                    freq[idx] += t
                    subtotal += t
            assert subtotal == comb(23,15)
    assert sum(freq) == 3*ROWS
    zero = sum(freq[t] for t in c.REG)
    for t in c.REG:
        freq[t] = 0
    special = [sum(freq[id] for id in c.BUCKET[i,1] if c.COORDS[id][0] == 0)
               for i in range(c.N) if i % 7 in (0,6)]
    assert all(0 < n < ROWS for n in special)
    assert all(0 < n < ROWS for n in (zero,*[v for v in freq if v]))
    return Counter(v for v in freq[:8192] if v), Counter(freq[8192:]),zero,special


def run():
    ordinary,ends,zero,special = occurrences()
    scale = 1 << 80
    # Certify the two neighbors of each proposed crossing with outward
    # rounding after every fixed-point multiplication.
    def interval(m,col):
        def product(x,y):
            return (x[0]*y[0]//scale, (x[1]*y[1]+scale-1)//scale)
        def hit(n):
            v = scale*(ROWS-n)
            base = (v//ROWS,(v+ROWS-1)//ROWS)
            accum = scale,scale
            p = m
            while p:
                if p & 1:
                    accum = product(accum,base)
                p >>= 1
                base = product(base,base)
            return scale-accum[1],scale-accum[0]
        lo,hi = 0,0
        for n,k in (ordinary+ends).items():
            x,y = hit(n)
            lo += k*x
            hi += k*y
        a,b = hit(zero)
        if col == 4:
            return 10*lo+8*a+696*scale,10*hi+8*b+696*scale
        if col == 6:
            return 8*(lo+a)+1952*scale,8*(hi+b)+1952*scale
        assert col == 5
        for n in special:
            x,y = hit(n)
            lo,hi = lo+x,hi+y
        return lo+548*scale,hi+548*scale
    def expected(m):
        def hit(n):
            return -expm1(m*log1p(-n/ROWS))
        z = hit(zero)
        o = z+sum(hit(n)*num for n,num in ordinary.items())
        e = sum(hit(n)*num for n,num in ends.items())
        u = o+e
        return o,e,u,8*(u+80),10*u+696-2*z,548+sum(hit(k) for k in special)+u-z,8*u+1952
    print('supports', ROWS, 'available ordinary incl. zero', 1+sum(ordinary.values()),
          'ends',sum(ends.values()),'zero occurrences',zero,'special counts',special)
    print('m  ordinary  ends  U  right80  right80+pairs  preparation-adds  right80+bitmap')
    for m in [1,32,128,512,1024,2048,4096,8192,16384,32768,65536,131072]:
        print(m,*['%.2f'%x for x in expected(m)])
    for col,cut in [(4,77424),(4,38712),(5,9536),(6,77424),(6,38712)]:
        a,b = 1,1<<25
        assert expected(a)[col] < cut <= expected(b)[col]
        while b-a > 1:
            mid = (a+b)//2
            if expected(mid)[col] < cut:
                a = mid
            else:
                b = mid
        assert interval(a,col)[1] < scale*cut <= interval(b,col)[0]
        print('column',col,'first m at or above',cut,'=',b,'neighbors',expected(a)[col],expected(b)[col])


if __name__ == '__main__':
    run()
