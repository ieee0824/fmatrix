"""Finite certificate for eight arbitrary changed points of the 7-cycle.

Run with python3 -B check_eight.py, with assertions enabled.
The first two diagnostic counts refer to the bound before redistribution.
See README.md for the deduction from the finite inequalities.
"""
from functools import lru_cache
from itertools import combinations_with_replacement, permutations
from time import monotonic

W=(10,22,11,21,21,21,22)
B=(0,1,0,2,3,4,5)
R=range(7)
N=tuple(((i-1)%7,i,(i+1)%7) for i in R)
P=tuple(tuple(t for t in R if B[t]==B[i]) for i in R)
T=tuple(tuple(combinations_with_replacement(v,2)) for v in P)

def drop(r,i):return r[:i]+(r[i]-1,)+r[i+1:]
@lru_cache(None)
def cover(r):
 """Minimum entries for the unmodified vertices, by residual type counts."""
 if not any(r):return 0
 i=next(j for j,x in enumerate(r) if x)
 q=drop(r,i)
 return min([1+cover(q)]+[1+cover(drop(q,j)) for j in N[i] if q[j]]+
            [1+cover(drop(drop(q,j),k)) for j,k in T[i] if q[j] and q[k]>int(j==k)])

def rows(total,cap,dim=7):
 if dim==0:
  if not total: yield ()
  return
 for x in range(max(0,total-cap*(dim-1)),min(cap,total)+1):
  for y in rows(total-x,cap,dim-1): yield (x,)+y

def minimal(C):
 """Delete clauses implied by previously retained, stronger clauses."""
 bymask={}
 for c in sorted(C,key=lambda t:(len(t),-sum(v for _,v in t),t)):
  key=sum(1<<i for i,v in c)
  table=dict(c)
  if any(all(table[i]<=v for i,v in q) for support,old in bymask.items() if support&key==support for q in old):continue
  bymask.setdefault(key,[]).append(c)
 return [q for old in bymask.values() for q in old]

def choices(C,cap,w,budget):
 """Minimal normalized degree vectors. The last coordinate is unused."""
 C=[tuple((j,w[j]+v-cap if j<7 else 1) for j,v in c) for c in C]
 C=sorted(C,key=lambda t:(len(t),-min(x for _,x in t)))
 front=set()
 seen=set()
 def branch(v):
  if v in seen:return
  seen.add(v)
  best=None;spare=budget-sum(v)
  for c in C:
   if any(v[j]>=a for j,a in c):continue
   left=[(j,a) for j,a in c if a-v[j]<=spare]
   if not left:return
   if best is None or len(left)<len(best):
    best=left
    if len(best)==1:break
  if best is None:
   front.add(v); return
  for j,a in best:branch(v[:j]+(a,)+v[j+1:])
 branch((0,)*8)
 out=[]
 for v in sorted(front,key=sum):
  if not any(all(a<=b for a,b in zip(y,v)) for y in out):out.append(v)
 return out

@lru_cache(None)
def rem(i,u,r):
 s=[r]
 for j in u:
  if r[j]:s.append(drop(r,j))
 for j,k in T[i]:
  if r[j] and r[k]>int(j==k):s.append(drop(drop(r,j),k))
 return s

def can(i,u,j,v,r):
 """Relax to complete support sets, allow both singles, but forbid xy."""
 if B[i]==B[j] and any(r[k] and cover(drop(r,k))<=6 for k in P[i]):return True
 return any(cover(z)<=5 for y in rem(i,u,r) for z in rem(j,v,y))
def families(k):
 """Return all low-cost (old type, chosen support, price) patterns."""
 cap=5
 c=[set() for i in R]
 for r in rows(15,cap):
  if cover(r)<=6:continue
  good=tuple((j,cap+1-r[j]) for j in R if r[j] and cover(drop(r,j))<=6)
  for i in R:
   if sum(r[t] for t in P[i])>1:continue
   if any(r[t]>W[t]-(t==i)-(k-1) for t in R):continue
   c[i].add(good)
 L=[]
 for i in R:
  m=minimal(c[i]);V=sum(W[t] for t in N[i])
  for f in choices(m,cap,W,V+2*(k-1)-1):
   u=tuple(j for j in R if f[j])
   score=sum(f)-V+int(i not in u)
   if score<2*(k-1):L.append((i,u,score))
 return sorted(set(L))
patterns=sorted({r for s in [(2,2,5,5),(4,5,5),(2,2,2,8),(1,1,2,5,5),(1,1,2,2,8),(1,2,2,2,7),(1,2,2,4,5),(1,2,2,9),(1,1,4,8),(1,1,1,2,2,7),(1,1,1,1,5,5),(1,3,5,5),(1,3,2,8)] for r in permutations(s+(0,)*(7-len(s))) if sum(s)==14})
patterns.sort(key=lambda r:(max(r[0],r[2]),sum(r[j]**2 for j in R)))
@lru_cache(None)
def badrows(i,u,j,v):
 return [r for r in patterns if not can(i,u,j,v,r)]
def cut(i,u,j,v,loss):
 """Can deleting at most loss points destroy every obstructing row?

 Return a surviving capacity vector if so. False certifies impossibility.
 The first test handles a row that fits even with loss in any one type.
 """
 n=tuple(W[t]-(i==t)-(j==t) for t in R)
 pre=[r for r in patterns if all(n[t]-loss>=r[t] for t in R)]
 if any(not can(i,u,j,v,r) for r in pre):return False
 witnesses=badrows(i,u,j,v)
 def rec(w,b):
  for r in witnesses:
   if all(x>=y for x,y in zip(w,r)):
    for t in R:
     spend=w[t]-r[t]+1
     if r[t] and spend<=b:
      rem=rec(w[:t]+(r[t]-1,)+w[t+1:],b-spend)
      if rem:return rem
    return False
  return w
 return rec(n,loss)
def assess(k):
 t=monotonic()
 L=families(k); print("ordinary signatures",len(L))
 G={};bad=[]
 for a,(i,u,d) in enumerate(L):
  for b,(j,v,e) in enumerate(L[:a+1]):
   z=(j in u)+(i in v)-(j in N[i])
   base=d+e-(k-1)*z
   if {i,j}=={0,2} and set(u)==set(N[j]) and set(v)==set(N[i]):
    G[a,b]=G[b,a]=10000;continue
   g=0
   if base<3:
    for r in range(k-1):
     if cut(i,u,j,v,k-2+r):break
     g=r+1
   G[a,b]=G[b,a]=base+g
   if base+g<0: bad.append((a,b,base+g))
 print("negative pairs before redistribution",len(bad))
 tr=[(a,b,c,G[a,b]+G[b,c]+G[c,a]) for a,b,c in combinations_with_replacement(range(len(L)),3) if G[a,b]+G[b,c]+G[c,a]<0]
 print("negative triples before redistribution",len(tr))
 print("seconds for initial table",round(monotonic()-t,3))
 return L,G

def main():
 if not __debug__:
  raise RuntimeError("Run with Python assertions enabled")
 L,G=assess(8)
 assert len(L)==38
 special=[a for a,(i,u,d) in enumerate(L) if i in (4,5) and u==(1,3,6)]
 opposite=[a for a,(i,u,d) in enumerate(L) if i in (3,6) and d==0]
 assert special==[25,33] and opposite==[20,37]
 for a in special:
  # Excess from edges to types 0 and 2 pays for the four exceptional pairs.
  i,u,d=L[a]
  for b,(j,v,e) in enumerate(L):
   if j in (0,2):
    assert G[a,b]>=1
    G[a,b]=G[b,a]=G[a,b]-1
   if b in opposite:
    assert any(r[0]==(2 if j==3 else 0) and r[2]==(2 if j==6 else 0) and max(r)<=5 for r in badrows(i,u,j,v))
    G[a,b]=G[b,a]=0
 for q in range(1,8):
  assert q>max(q-3,0)*(7-q)
 for a,(i,u,d) in enumerate(L):
  assert d>=0
  if d==0: assert set(u)==set(N[i])
  if i in (0,2) and set(u)==set(N[2-i]):assert d==1
 wild=len(L)
 # An expensive point pays >=14. The subtraction here is conservative
 # even if the expensive point was not originally in type 0 or type 2.
 for a,(i,u,d) in enumerate(L): G[a,wild]=G[wild,a]=d-int(a in special)
 G[wild,wild]=14
 count=0
 for a,b,c in combinations_with_replacement(range(wild+1),3):
  assert G[a,b]+G[b,c]+G[c,a]>=0
  count+=1
 print("corrected triples including wildcard",count,"passed")
if __name__=='__main__':main()
