def narrow(x):
    return (x+128)%256-128


def signals(a,b,c,d,e,f,g,h,t):
    # Move the shared bit toggle to the original P.
    p=a-3*b-9*c-46*d+64*t
    q=2*e-10*f-28*g-86*h+t
    return p,q,narrow(4*p),narrow(28*p),narrow(84*p),narrow(3*q),narrow(9*q),narrow(27*q),narrow(p+128*q)


def inverse(p,q,u,v,w,r,s,h,i):
    delta=p-i
    return (3*w+u, w-3*v, v-5*u-4*p-4*i, u-2*p-2*i,
            r-q-s+5*h-delta, h-3*s, s-3*r, r-3*q, 2*delta)


def verify():
    from itertools import product
    seen=set()
    matrix=tuple(signals(*(int(i==j) for j in range(9))) for i in range(9))
    assert all(inverse(*a)==tuple(256*int(i==j) for j in range(9)) for i,a in enumerate(matrix))
    for x in product((-1,0,1),repeat=9):
        y=signals(*x)
        assert all(-127<=v<=127 for v in y)
        assert y==tuple(sum(a*b for a,b in zip(x,row)) for row in zip(*matrix))
        assert inverse(*y)==tuple(256*a for a in x)
        assert y[:2] not in seen
        seen.add(y[:2])
    print("affine alternative",len(seen),"states")


if __name__=="__main__":
    verify()
