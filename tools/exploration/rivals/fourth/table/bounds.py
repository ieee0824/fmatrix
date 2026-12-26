"""A deterministic guarantee for sparse active starts via averaging rotations."""
import check as c


def d(w):
    return (1<<(w-1))+w-2


def charges(config):
    # Each amount is twice the upper charge for one start.
    gs,owner=c.layout(set(range(128)),config)
    cost={}
    for x,(i,t) in owner.items():
        j=(i+1)%14
        w,v=c.W[i],c.W[j]
        left=d(w) if t<0 else d(w-t-1)+1
        right=d(v+min(0,c.K[i]+t))
        p=(1<<max(-t-1,c.K[i]-1))+1 if t<0 else 1<<(c.K[i]+t)
        cost[x]=max(d(w),2*left)+max(d(v),2*right)+2*p
        assert 2*c.estimate({x},config)[0]<=cost[x]
    return cost


if __name__=='__main__':
    for flags in (0,3):
        weights=charges(64*flags)
        assert all(weights[i]==weights[i+64] for i in range(64))
        total=sum(weights[i] for i in range(64))
        print('flags',flags,'sum of double charges',total,'mean',total/128,
              'five guaranteed',5*total//128)
        for name,xs in [('adjacent',[0,9,18,27,36]),('separated',[0,18,36,64,91])]:
            bound=min(sum(weights[(x-r)%128] for x in xs)//2 for r in range(64))
            print(name,'charge upper bound',bound)
