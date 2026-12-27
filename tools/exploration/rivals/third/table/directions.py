"""Independent check of the natural i+1 schedule, including closure of the cycle."""
from random import Random
import check as c


def verify(b,keep):
    lows,highs = {},{}
    adds,peak = 0,0
    ranks = set()
    def live():
        return sum(map(len,lows.values())) + sum(map(len,highs.values()))
    def emit(i,edge):
        if edge:
            j = (i+3)%14
            first,second = highs[i],lows[j]
            if i % 7 in (0,6):
                first[0] = c.add(b[c.S[i+1]-1],b[c.S[j]+4])
        else:
            first,second = lows[i],highs[i]
        for idx in c.BUCKET[i,edge]:
            x,y = c.COORDS[idx]
            assert c.add(first[x],second[y]) == c.direct(c.ATOMS[idx],b)
            assert idx not in ranks
            ranks.add(idx)
    for i in range(14):
        lows[i],cost = c.half(b,c.S[i],c.L[i])
        adds += cost
        peak = max(peak,live())
        if i >= 3:
            emit(i-3,1)
            del highs[i-3]
        highs[i],cost = c.half(b,c.S[i]+c.L[i],c.R[i])
        adds += cost
        peak = max(peak,live())
        emit(i,0)
        if not keep or i >= 3:
            del lows[i]
    for i in range(3):
        if not keep:
            lows[i],cost = c.half(b,c.S[i],c.L[i])
            adds += cost
        peak = max(peak,live())
        emit(i+11,1)
        del lows[i],highs[i+11]
    assert not lows and not highs and len(ranks) == 9678
    assert (peak,adds) == ((176,548) if keep else (128,581))
    print('natural order keep',keep,'old ranks',len(ranks),'peak',peak,'half-adds',adds)


if __name__ == '__main__':
    rng = Random(5897)
    b = [tuple(rng.randrange(-128,128) for _ in range(4)) for _ in range(128)]
    for keep in (True,False):
        verify(b,keep)
