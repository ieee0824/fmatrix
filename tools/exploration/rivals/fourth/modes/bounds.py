from itertools import combinations
def parts(cap,q):
    pairs=[(512,384)]*10+[(768,304)]*2+[(768,240)]*2
    def need(i,pinned):
        d,p=pairs[i]
        room=cap-d-(q if pinned else 0)
        return (p+room-1)//room if room>0 else 10**6
    return min(sum(need(i,i not in x) for i in range(14)) for x in combinations(range(14),2))
if __name__=='__main__':
    for n in [16,18,20,32]:
        best=max(q for q in range(256) if parts(1024,q)<=n)
        peak=min(k for k in range(769,1025) if parts(k,0)<=n)
        print(n,best,peak)
