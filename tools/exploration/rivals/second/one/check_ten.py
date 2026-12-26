"""R=10 alone does not imply seven references. Standard library only."""
from functools import lru_cache
from itertools import combinations, product
from math import comb

graph=(14,3201,3265,225,224,3096,3100,30,3584,3328,870,870)
sizes=(11,11,10,11,11,11,10,11,11,11,10,10)
f=(1,2,3,4,5,6,7,0,9,8,11,10)

def edge(i,j):
    return i==j or bool(graph[i] >> j & 1)
assert all(edge(i,j)==edge(j,i) for i,j in combinations(range(12),2))
P=sum(comb(n,2) for n in sizes)+sum(sizes[i]*sizes[j] for i,j in combinations(range(12),2) if edge(i,j))
T=sum(comb(n,3)+comb(n,2)*sizes[f[i]] for i,n in enumerate(sizes))
assert 128+P+T==11956

@lru_cache(None)
def pairs(points):
    if not points:return True
    return any(edge(points[0],points[i]) and pairs(points[1:i]+points[i+1:])
               for i in range(1,len(points)))

n=0
for r in product(range(3),repeat=12):
    if sum(r)!=10 or any(v==2 and r[f[i]] for i,v in enumerate(r)): continue
    n+=1
    assert pairs(tuple(i for i,v in enumerate(r) for _ in range(v)))
assert n==5042
print('P',P,'T',T,'total',128+P+T,'R=10 patterns',n)
x=(1,0,0,0,0,1,1,0,7,6,0,0)
assert sum(x)==16 and all(x[i]<=sizes[i] for i in range(12))
for i in [0,5,6]:
    assert x[i]==1 and x[f.index(i)]<=1
    assert all(not edge(i,j) for j in range(12) if j!=i and x[j])
print('three forced singles',x)
