from itertools import combinations,product
from random import Random
S12=[(0,1,4,8),(0,1,2,6),(0,2,4,7),(0,1,3,9),(0,1,7,10)]
S14=[(0,1,2,4),(0,1,5,12),(0,1,8,9),(0,2,8,10),(0,3,8,11),(0,3,10,12),(0,3,9,13),(0,2,9,12),(0,1,10,11),(0,2,11,13),(0,1,7,13),(0,7,11,12),(7,8,9,12)]
def cover(n):
    stride=7 if n==14 else 12
    base=S14 if n==14 else S12
    blocks=[tuple((x+j)%stride+x//stride*stride for x in t) for t in base for j in range(stride)]
    assert {tuple(sorted(s)) for t in blocks for s in combinations(t,3)}==set(combinations(range(n),3))
    return blocks
sizes=[14,12,14,12,14,12,14,12,12,12]
cells=[tuple(range(sum(sizes[:i]),sum(sizes[:i+1]))) for i in range(10)]
atoms=[[c[j:j+2] for j in range(0,len(c),2)] for c in cells]
T=[tuple(c[x] for x in b) for c in cells for b in cover(len(c))]
P=[a+b for g in atoms for a,b in combinations(g,2)]
assert len(P)==174
P.extend(a+b for i in range(10) for a,b in product(atoms[i-1],atoms[i]))
assert len(P)==582
P.extend((j,j+2,j+1,j+3) for j in range(0,128,4))
S=[tuple(range(j,j+4)) for j in range(0,128,4)]
table=T[:362]+P+S+T[362:]
assert [len(T),len(P),len(S),len(table)]==[724,614,32,1370]
def mask(index,choice):
    if 362<=index<976:return (1<<(choice//2)) | (4<<(choice%2))
    if 976<=index<1008:return 1<<choice
    return 15^(1<<choice)
rng=Random(7)
B=[(-128,127,rng.randrange(-128,128),rng.randrange(-128,128)) for x in range(128)]
for base in [0,362]:
    found=set()
    for i in range(base,base+1008):
        for choice in range(4):
            code=(i-base)*4+choice
            assert code<4096 and base+(code>>2)==i
            m=mask(i,code&3)
            key=tuple(sorted(x for k,x in enumerate(table[i]) if (m>>k)&1))
            found.add(key)
            for j in range(4):
                assert sum((((m>>k)&1)*B[x][j]) for k,x in enumerate(table[i]))==sum(B[x][j] for x in key)
    assert all((x,) in found for x in range(128))
    assert all(p in found for c in cells for p in combinations(c,2))
    assert all(tuple(sorted((a,b))) in found for i in range(10) for a,b in product(cells[i-1],cells[i]))
    if base==0:first=found
    else:assert all(t in found|first for c in cells for t in combinations(c,3))
print('1370 blocks, 21920 bytes; two windows of 1008 x 4 choices, all required supports OK.')
