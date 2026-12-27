"""11,977 件構成で、2行先法のどの不等式に余りがあるかを厳密に再集計。"""
from itertools import combinations

def run():
    # 6区画を A,B,C,D,E,F、A のみ 10,11 の2群へ分ける。
    size = (21,22,21,21,21,22)
    groups = [set((i,t) for t in range(a)) for i,a in enumerate(size)]
    vertices = sorted(set.union(*groups))
    nb = {x:set() for x in vertices}
    for x,y in combinations(vertices,2):
        i,j = x[0],y[0]
        if i == j:
            continue
        if (i==0 and (j==1 or j==(5 if x[1]<10 else 2))) or (i>=2 and j==i+1):
            nb[x].add(y)
            nb[y].add(x)
    strong = {x: {i for i,g in enumerate(groups) if i!=x[0] and len(g-nb[x])<=1}
              for x in vertices}
    k = {x for x in vertices if len(strong[x])>=2}
    ell = {x for x in vertices if x not in k and len(strong[x])==1}
    assert len(k)+len(ell)==128
    assert all(len(strong[x])<=2 and all(groups[i]<=nb[x] for i in strong[x]) for x in vertices)
    directed = {(x,y) for x in ell for i in strong[x] for y in groups[i]}
    z = {(x,y) for x in vertices for y in nb[x] if x<y and
         (x,y) not in directed and (y,x) not in directed}
    excess = {x:len(nb[x])-21 for x in vertices}
    M=110
    W = sum(map(len,nb.values()))//2
    assert W==2257 and 9830+W-M==11977
    # 内部対の λ を列挙し、分母0時に比を0とする。
    from fractions import Fraction as F
    lam = F()
    alpha,gamma=F(121,281),F(25,281)
    h = {x:F(110*e - 1979 if x in k else 110*(e-min(e,20)),562)
           +gamma*sum(1 for edge in z if x in edge) for x,e in excess.items()}
    by_group = {}
    for i,g in enumerate(groups):
        for x,y in combinations(g,2):
            lv = F()
            for j,other in enumerate(groups):
                if i==j:
                    continue
                u,v=other-nb[x],other-nb[y]
                c=len(u&v)
                lv += 1 - (F(c,len(u) or 1)+F(c,len(v) or 1))/2
            lam += lv
            missing = i==0 and (x[1]<10)!=(y[1]<10)
            key = 'ABCDEF'[i]+('-欠損' if missing else '')
            by_group[key] = by_group.get(key,0)+(h[x]+h[y])/(size[i]-1)+alpha*(lv-1)-int(missing)
    psi_res = W-1362-F(len(k),2)-(lam-1302)
    charge_res = sum(excess.values()) + F(11,5)*sum(min(20,excess[x]) for x in ell) + 42*len(k)-2658-2*len(z)
    P = sum((110*e - 1979 if x in k else 110*(e-min(e,20))) for x,e in excess.items())
    P = F(P,562) + 2*gamma*len(z) + alpha*(lam-1302) - M
    # 定数、非辺次数の差、行先往復、内部点対の残差を足し戻す。
    base=F(11418)+F(64,281)
    assert base + alpha*psi_res + gamma*charge_res + P == 11977
    assert sum(by_group.values())==P
    print('K,L,Z',len(k),len(ell),len(z))
    print('基準',base,'非辺計数の余り',alpha*psi_res,'行先計数の余り',gamma*charge_res,'内部点対の余り',P)
    print('内部点対の内訳', sorted((key,round(float(val),3)) for key,val in by_group.items()))

if __name__=='__main__':
    run()
