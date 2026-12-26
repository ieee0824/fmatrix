"""流入費用を回収する強化版。1000倍した整数で必要条件を照合する。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement
from math import ceil


def mixed_classes():
    """活性点が q、非活性が r の同一区画。活性点の行先は最大5個。"""
    count = 0
    for b in (21,22):
        def partition(left, sizes):
            if not left:
                yield sizes
                return
            if len(sizes) < 5:
                for n in range(min(left, b-2, sizes[-1] if sizes else b),0,-1):
                    yield from partition(left-n,sizes+(n,))
        for q in range(1,b+1):
            for sizes in partition(q,()):
                cross = (q*q-sum(n*n for n in sizes))//2
                assert 440*cross+270*q*(b-q) >= 24*22*q, (b,q,sizes)
                count += 1
    return count


def single_points():
    states = []
    for e in range(87):
        for o in range(1+int(e>=71)):
            for j in range(1+int(e>0)):
                g = min(20,e-j)
                # L の流入と未予約数の合計は e-j
                assert 185*e-209*g-1000*o+24*(e-j) >= 0
            if e >= 63:
                h = 185*e-4210-1000*o
                assert h >= 7445 and h >= 270*21 and 2*h >= 440*21
            if e >= 21:
                for p in range(3):
                    k = 185*e-3770-1000*(p+o)
                    assert k >= -1885 and 2*k+440*20 >= 0
                    assert k+(440-270)*20 >= 0  # L,K の組から最低0.27
                    if (p < 2 or e >= 41) and (o == 0 or e >= 72):
                        states.append((e,p,o,k))
    return states


def gap_check():
    count = 0
    smallest = {}
    for x,y in combinations_with_replacement(single_points(),2):
        q,p,o = (x[i]+y[i] for i in range(3))
        for a in (21,22):
            def test(label, z, lambda_offset):
                nonlocal count
                # lambda_offset は1000×0.44×(λ−1) の下限
                value = x[3]+y[3]+95*z+(a-1)*(lambda_offset-1000)
                assert value >= 0, (x,y,a,label,z,lambda_offset,value)
                count += 1
                if label not in smallest or value < smallest[label][0]:
                    smallest[label] = (value,x[:3],y[:3],a)
            # h<=2。q<=45 かつ行先の和集合3区画なら補完前も同じ3区画が全被覆。
            # 行先が互いに素なら4区画で126-q、同行先なら少なくともq=63。
            if q <= 45:
                test('h2-three',84-q+2*p,880)
                test('h2-four',126-q,880)
            else:
                test('h2-general',max(0,84-q),880)
            if q >= 80:
                if o:
                    test('h3-single',0,440+10*max(0,144-q))
                else:
                    test('h3-separated',2*p,440+10*max(0,122-q))
                    if p >= 2:
                        test('h3-shared',0,440+10*max(0,140-q))
    return count,smallest


def charge_pattern():
    # 3区画全被覆で、補完の穴があるときの1点ごとの下限。
    # 0/1 は x,y の補完前の実辺の有無、reserved は当該点からAを予約したか。
    for x0,y0 in ((1,0),(0,1),(1,1)):
        for reserved in range(1+(x0 and y0)):
            # x だけの行先。補完後は x の辺が必ずあり、y も y0=1 なら残る。
            outside = y0
            unpaid = (1-reserved)*(1+y0)
            assert outside+unpaid >= 1+2*(1-x0)
            # 共通の行先。欠損は高々片側だけで、あれば2辺とも未予約。
            assert 2*(1-reserved) >= 2*(2-x0-y0)


if __name__ == '__main__':
    print('流入元の行先分布',mixed_classes())
    charge_pattern()
    print('内部欠損',gap_check())
    total = 9830+1344+18*F(44,100)+2658*F(95,1000)
    assert total == F(1143443,100)
    assert ceil(total) == 11435
    print('下限',ceil(total),8*ceil(total),'B')
