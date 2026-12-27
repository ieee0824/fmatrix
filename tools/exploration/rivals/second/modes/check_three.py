"""Three tables. Capital letters are one-sided ownership, small letters may use the opposite."""
from check_two import odd,local
from itertools import product
from math import comb

def cases(kinds,split=False):
    order='ACB'
    sizes=(22,21,21,21,21,22)
    intervals=[]
    for j,(n,k) in enumerate(zip(sizes,kinds)):
        if k.isupper():
            full,low=local(n,'+')
            row=[full if x==k else low for x in order]
        else:
            fh=0 if k=='b' else 1
            own,other=local(n,str(fh))
            row=[own if x==k.upper() else other for x in order]
        intervals.append(row)
    pairs=3449 if split else 3549
    peaks=tuple(pairs+128+sum(row[i] for row in intervals) for i in range(3))
    count=0
    fail=[]
    for r in product(range(3),repeat=6):
        t,k=divmod(16-sum(r),3)
        if k or t<0:continue
        masks=[]
        for x,label in zip(r,kinds):
            if x:masks.append('.')
            else:masks.append('.'+label.upper()+(label if label.islower() else ''))
        for selected in product(*masks):
            if sum(x!='.' for x in selected)>t:continue
            ys=[]
            for m in order:
                y=tuple(3 if label!='.' and ((label.isupper() and m!=label) or
                         (label.islower() and m==label.upper())) else x for x,label in zip(r,selected))
                ys.append(y)
            for xpart in range(max(v[1] for v in ys)+1 if split else 1):
                scores=[]
                for v in ys:
                    if split:
                        a=xpart if v[1] else 0
                        v=(a,v[0],v[1]-a)+v[2:]
                    u=(16-sum(v))//3
                    s=odd(v,split)
                    scores.append((16-u+s)//2)
                count+=1
                if min(scores)>7:fail.append((r,selected,xpart,scores))
    print(kinds,split,peaks,'tests',count,'failures',len(fail),fail[:4])
    return peaks,fail

if __name__=='__main__':
    for k in ['aAACBb','aAACBB','AAACBb','AAACBB','aACBBb','aABCAb']:
        for split in (False,True):cases(k,split)
