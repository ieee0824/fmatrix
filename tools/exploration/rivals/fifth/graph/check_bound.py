"""第5戦。次数・容量・非辺二部グラフへの課金を整数で照合。"""
from fractions import Fraction as F
from itertools import combinations_with_replacement
from math import ceil

# alpha=.48, gamma=.105, beta=.26
# 10000 P = 1550 e + 1050 z - 44100 + 2400(k-1) - 10000*(p+o)
def vertices():
    result = []
    for e in range(87):
        for o in range(1+int(e>=71)):
            if e>=63:
                assert 1550*e-44100-2400-10000*o >= 51150
            assert 1550*e-2100*min(e,21)-10000*o + 550*e >= 0
            for k in (2,3):
                if e<21*(k-1):
                    continue
                for p in range(k+1):
                    score=1550*e-44100+2400*(k-1)-10000*(p+o)
                    assert score >= -30000
                    if o and e<72+p:
                        continue
                    if k==2 and p==2 and e<70:
                        continue
                    result.append((k,e,p,o,score))
    return result


def pairs():
    worst={}
    runs=0
    def record(code,s,guarantee=0):
        nonlocal runs
        runs += 1
        data = (s,x,y)
        if code not in worst or worst[code][0] > s:
            worst[code] = data
        assert s >= guarantee, (code,data,guarantee)
    states = vertices()
    for x,y in combinations_with_replacement(states,2):
        k,q,p,o,s=(u+v for u,v in zip(x,y))
        b=k-4
        # at least four full blocks
        record('4+',44*(s+20*(3*4800-10000)))
        # exactly three, all target union, or k=4 and identical two targets
        threshold=42+21*b
        z=max(0,84-q+2*p*int(q<=threshold+18))
        record('3',44*(s+1050*z-21*400),-5000*44)
        record('3-low',44*(s+1050*max(z,42+q-64)-21*400))
        if k==4 and q>=80:
            v=144 if o else 140 if max(x[2],y[2])==2 else 122
            def worst_size(z):
                return min(44*(s+1050*z-a*5200) + a*4800*max(0,v-q) for a in (20,21))
            record('2-large',worst_size(0),-25000*44)
            record('2-small',worst_size(max(0,42+q-2*64)))
    print(runs, {k:(str(F(v[0],440000)),v[1:]) for k,v in worst.items()})


def incoming():
    worst=None
    count = 0
    for q in range(2,22):
        for n in range(1,23-q):
            for t in range(1,23):
                # 異なる L 同士の原資 .48 は2方向に .24 ずつ使う
                cc=2400
                # AM-GM >0 only for t>q
                lhs = cc*q*n*2*q*q + 4800*max(0,2*t-q-q*q)**2
                rhs = 550*n*t*2*q*q
                count += 1
                if worst is None or lhs-rhs<worst[0]:
                    worst=(lhs-rhs,q,n,t)
                assert lhs>=rhs,(q,n,t,lhs,rhs)
    print('混在',count,'最小整数余裕と q,n,t',worst)

def reciprocal():
    count=0
    for l,m in combinations_with_replacement(range(1,23),2):
        j=(l if m==22 else 0)+(m if l==22 else 0)
        for u in range(22):
            for v in range(22):
                x=max(l*u,(l-1)*min(20,21-v))
                y=max(m*v,(m-1)*min(20,21-u))
                assert l*m<=x+y+1+j,(l,m,u,v,x,y)
                count+=1
    print('往復の整数条件',count)


def capacity_check():
    chunks = [0,0,0]
    for d in combinations_with_replacement(range(23), 5):
        if d[1] > 1:
            continue  # 最初から内部欠損不可
        # K2 で2点補完のとき
        if d[0] == d[1] == 1 and d[2] >= 2:
            if d[4] >= 8 or d[3] >= 5:
                continue  # 1,1,2,2,8 または 1,1,2,5,5
            assert sum(d) <= 17 and sum(d[2:]) <= 15
            assert 106-sum(d)+2-21 >= 70
            chunks[0]+=1
    for length, bound in ((3,25),(4,16),(5,16)):
        for caps in combinations_with_replacement(range(1,23),length):
            if sum(caps)!=bound:
                continue
            state={(0,0)}
            for c in caps:
                state={(n+z,t+z//3) for n,t in state
                       for z in range(min(c,14-n)+1) if t+z//3<=3}
            assert any(n==14 for n,_ in state), caps
            chunks[1]+=1
    # 大流入時、Lの点数による2通りの回収額。
    for a in (21,22):
        for receivers in range(a+1):
            for incoming_l in range(33,129-a):
                large = incoming_l >= 65
                needed = max(0,(12500 if large else 2500)-900*receivers)*(a-receivers)
                if receivers >= (5 if large else 3):
                    possible = max(0,receivers*(2100*(incoming_l-22-21)-10000))
                else:
                    possible = 105*(110*(incoming_l-22) - 220*receivers)
                assert possible >= needed
                chunks[2]+=1
    print('補完・容量境界・流入負担',chunks)


if __name__=='__main__':
    reciprocal()
    capacity_check()
    incoming()
    pairs()
    total=F(11174)+F(48,100)*18+F(105,1000)*2658
    assert total==F(1146173,100) and ceil(total)==11462
    print(total,ceil(total),ceil(total)*8)
