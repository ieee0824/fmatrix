"""Ternary byte carries and the number of independent signed-byte products.

Only exact integer arithmetic. The lower bound allows arbitrary encoders
and affine preprocessing of each byte by multiplication and wrapping.
It does not apply to nonlinear postprocessing, shifts or table lookups.
"""
from collections import Counter
from fractions import Fraction
from itertools import product


def require(ok, where):
    if not ok:
        raise ValueError(where)


def signed(v, modulus=256):
    return (v+modulus//2) % modulus-modulus//2


def rank(rows):
    # Small matrices, exact over Q. A real linear decoder has the same rank.
    basis = {}
    for vec in rows:
        row = list(map(Fraction,vec))
        for i in range(len(row)):
            x = row[i]
            if not x:
                continue
            if i in basis:
                row = [v-x*y for v,y in zip(row,basis[i],strict=True)]
            else:
                basis[i] = [v/x for v in row]
                break
    return len(basis)


def linear_codes(width=5, bound=127):
    """Canonical coefficient tuples modulo input signs and permutations."""
    def step(c,sums,left,lo):
        need = width-len(c)
        if need == 0:
            yield c
            return
        hi = (left - need*(need-1)//2)//need
        for v in range(lo,hi+1):
            # {-1,0,1} translated to {0,1,2}. Each new digit creates
            # three translated copies which must be pairwise disjoint.
            if any(t+v in sums or t+2*v in sums for t in sums):
                continue
            nxt = {t+d*v for d in range(3) for t in sums}
            yield from step(c+(v,),nxt,left-v,v+1)
    return step((),{0},bound,1)


def slopes(c):
    # Both the intercept of the affine function and the byte offset
    # disappear when taking differences between adjacent digits.
    for m in range(256):
        vec = tuple(signed(m*x) for x in c)
        if sum(map(abs,vec))<=127:
            yield vec


def obstruction():
    bases = list(linear_codes())
    require(len(bases)==len(set(bases))==25, "canonical coefficient count")
    hist = Counter()
    for c in bases:
        z = {sum(x*y for x,y in zip(c,row)) for row in product((-1,0,1),repeat=5)}
        require(len(z)==243 and min(z)>=-127 and max(z)<=127, "injectivity")
        hist[rank(slopes(c))]+=1
    require(hist=={1:4,2:12,3:9}, "linear byte ranks")
    return hist


def fold(row, radix):
    x = 0
    for t in row:
        x = x*radix+t
    return x


def encode(row, radix=3, modulus=256):
    base = radix**len(row)
    return (fold(row,radix)*modulus + base//2)//base


def features(q, width=5, radix=3, modulus=256):
    return tuple(signed(q*radix**i,modulus) for i in range(width+1))


def decode(q, width=5, radix=3, modulus=256):
    v = features(q,width,radix,modulus)
    return tuple((radix*x-y)//modulus for x,y in zip(v,v[1:]))


def carry_byte():
    count = Counter()
    for q in range(-128,128):
        row = decode(q)
        require(all(abs(x)<=1 for x in row), "digit")
        require(fold(row,3)==(243*q+128)//256,"telescoping")
        count[row]+=1
    require(Counter(count.values())=={1:230,2:13},"preimages")
    aliases = 0
    for row in product((-1,0,1),repeat=5):
        q = encode(row)
        # TQ1_0 stores a scaled ceiling of the nonnegative number.
        # An unsigned byte XOR 128, read as signed, is u-128.
        u = (256*(fold(row,3)+121)+242)//243
        require(decode(u-128)==row, "unsigned five-digit ceiling")
        require(tuple((3*((u*3**i)%256))//256-1 for i in range(5))==row,
                "unsigned shifts")
        neg = 127 if u==0 else 128-u
        require(tuple(-x for x in decode(neg))==row, "negated marker")
        require((tuple(-x for x in decode(signed(128-u)))==row)==(u!=0), "exception")
        aliases += q!=u-128
        require(-127<=q<=127 and decode(q)==row,"balanced byte")
        v = features(q)
        for b in range(-128,128):
            sums = [x*b for x in v]
            require(all(3*x-y==256*t*b for t,x,y in zip(row,sums,sums[1:])),
                    "integer dot")
    for row in product((-1,0,1),repeat=4):
        u = (256*3*(fold(row,3)+40)+242)//243
        require(decode(u-128)==row+(-1,), "four-digit high positions")
    require(aliases==7, "equivalent codes")
    # If only the low 32 bits survive, the division after accumulation
    # is exact through K=65535. Negating the B endpoint exercises +128.
    for k in (1,128,65535,65536):
        for a in (-1,1):
            for b in (-128,127):
                terms = [signed(x*k*b,2**32) for x in features(encode((a,)*5))]
                word = signed(3*terms[0]-terms[1],2**32)
                require((word//256==a*b*k)==(k<65536 or a*b!=128),"32-bit limit")
    return len(count)


def other_alphabets():
    # With five digits the exception is ternary. Every other odd
    # consecutive alphabet that fits at least twice in a byte also
    # admits a full rank construction here for its maximum width.
    for r in range(3,16,2):
        d = 1
        while r**(d+1)<=256:
            d+=1
        A = range(-(r//2),r//2+1)
        for row in product(A,repeat=d):
            require(decode(encode(row,r),d,r)==row, "odd carry")
        if r==3:
            d=4
            c=(1,4,16,64)
        elif r==5:
            c=(1,5,35)
        else:
            c=(1,16)
        for row in product(A,repeat=d):
            q = sum(a*b for a,b in zip(c,row,strict=True))
            require(-128<=q<=127,"signed byte")
            if r==5:
                v,w = signed(7*q),signed(51*q)
                out = (q+5*w,2*q+7*v-w,7*q-v)
            else:
                base = 4 if d==4 else 16
                x = [signed(q*base**j) for j in range(d)]+[0]
                # c is low-to-high here. Multiplying by the radix
                # removes the leading digit, so reverse the result.
                out = tuple(reversed([base*a-b for a,b in zip(x,x[1:])]))
            require(tuple(out)==tuple(256*t for t in row),"shorter reconstruction")


if __name__=="__main__":
    print("rank histogram",sorted(obstruction().items()))
    print("five-trit codes",carry_byte(),"inputs",243*256)
    other_alphabets()
    print("odd symmetric alphabets through 15 checked")
