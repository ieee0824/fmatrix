"""Static costs for an in-place XY rectangle program with register-only z.

The cost convention for arithmetic and 8-byte reads/writes is that of
rival_table/compare.py. This is a symbolic schedule, not a CPU benchmark.
"""
from itertools import product
from factored import bands, tails, y36
from rectangles import table_masks
from inplace import reserve


def tree(n, part, use, root, kind):
    # Each item (z,parent) names a signed one-bit step except 2 -> 1.
    if n == 32 and part == 0:
        route = [(2,None),(0,2),(1,2),(3,2),(6,2),(4,6),(5,4),(7,6)]
    else:
        route = [(0,None)] + [(i,i&(i-1)) for i in range(1,len(use))]
    seen = set()
    for z,p in route:
        if kind not in use[z]:
            continue
        if p is None:
            assert z == root
        else:
            assert p in seen
            assert (p^z).bit_count() == 1 or (p,z) == (2,1)
        seen.add(z)
        yield z,p
    assert seen == {z for z in range(len(use)) if kind in use[z]}


def price(n,j,move):
    masks = table_masks(n,j,move)
    rx,ry = reserve(n,j,move)
    special = n == 36 and j == 0
    s = {32:4,36:6,40:5}[n]
    sy = 5 if special else s
    z0,use = (0,("N",)) if special else tails(n,j,move)
    # Variables below denote masks in original local bit positions.
    size = (1<<s) + (1<<sy)
    reads = size-4
    alu = size//2
    if n == 32 and j == 0:
        # Seed X with Z(2), and form D_0 - D_1 for 2 -> 1.
        alu += 2
    pairs = []
    reserved = []
    peak = 0

    def emit(xys,kind):
        nonlocal alu
        flags = {x in rx and y in ry for x,y in xys}
        assert len(flags)==1
        out = reserved if True in flags else pairs
        for z,p in tree(n,j,use,z0,kind):
            out.append(tuple(x | (y<<s) | (z<<(s+sy)) for x,y in xys))
            alu += 1

    if special:
        folded,bridges = {},[]
        for (x,y,_),(xx,yy,_) in y36(move):
            if y != yy:
                bridges.append(((x,y),(xx,yy)))
                continue
            layer = ((x in rx and y in ry), y)
            folded.setdefault(layer,[]).append((x,xx))
        by_pattern = {}
        for (_,y),xs in folded.items():
            by_pattern.setdefault(tuple(xs),[]).append(y)
        for xp,ys in by_pattern.items():
            # On the final tile both sides are snapshotted before output.
            reads += 2*len(xp)+len(ys)
            peak = max(peak, len(xp)+(len(ys) if xp[0][0] in rx and ys[0] in ry else 1))
            for y in ys:
                for a,b in xp:
                    emit(((a,y),(b,y)),"N")
        assert len({(a[0],b[0]) for a,b in bridges}) == 1
        reads += 2 + 2*len(bridges)
        for pair in bridges:
            emit(pair,"N")
    else:
        for kind,xs,ys in bands(n,s):
            reads += len(xs)+len(ys)
            swap = bool(len(xs)&1)
            inner, outer = (ys,xs) if swap else (xs,ys)
            nz = (len(use)-1).bit_length() + int(n==32 and j==0)
            # The N tile is executed last. Keep its reserved Y broadcasts
            # along with all inner X pairs, then flush after other stores.
            carry = len(ry) if kind=="N" else 0
            peak = max(peak,len(inner)//2+1+nz+carry)
            for v in outer:
                for k in range(0,len(inner),2):
                    pair = tuple((v,t) if swap else (t,v) for t in inner[k:k+2])
                    emit(pair,kind)
    flat = [v for p in pairs+reserved for v in p]
    assert len(flat)==len(masks) and set(flat)==masks
    assert 2*len(reserved) >= size
    assert peak <= (21 if move else 26)
    assert all(len(p)==2 for p in pairs+reserved)
    return alu,reads,size+len(masks),peak


if __name__ == "__main__":
    for n,move in product((32,36,40),(True,False)):
        results = [price(n,j,move) for j in range(3)]
        counts = tuple(map(sum,list(zip(*results))[:3]))
        print(n, "move" if move else "plain", "ALU/read8/write8", counts,
              "max source vectors", max(v[3] for v in results))
        if move:
            assert counts == {32:(1232,288,2460),36:(2621,930,5242),40:(5796,540,11592)}[n]
