"""Finite checks of the row certificates in the two stability theorems."""
from itertools import combinations, product

def component(row):
    # Relax the model inside a separated component: permit every remaining pair.
    t = sum(x//3 for x in row)
    return t + (sum(row)-3*t+1)//2

def fails(*parts):
    assert sum(sum(p) for p in parts) == 16
    assert sum(component(p) for p in parts) >= 8

def test_rows():
    for k in (1,2,3):
        first = [1]+[2]*(k-1)
        other = [1,5,5]+[2]*(3-k)
        assert sum(first)<=5 and max(other)<=10-sum(first)
        fails(first,other)
    fails([1],[1],[4,5,5])
    fails([1],[1,2],[7,5])
    fails([1],[1],[4,5,5])
    fails([1],[4],[1,5,5])
    fails([1],[7,5],[1,2])
    # In the last two lines the missing pair lies in one original block.
    # Its two vertices are isolated from each other and can never be a triple.

def images():
    U = set(range(10))
    big = [U] + [U-{i} for i in U]
    for a,b in product(big,repeat=2):
        assert a & b
    for a,b in product(big,combinations(U,2)):
        assert a.intersection(b)
    print("matching image checks",len(big)**2,len(big)*45)

def capacity():
    # At m=8 the exceptional deletion budget is 6. If m is increased by one
    # the budget rises by one, so a counterexample could be projected to m=8
    # by dropping one deletion and reducing each class by one.
    tested = 0
    for base,need in (((2,2,2,2),2),((1,1,1,2,2),3),((1,2,2),3)):
        for d in product(range(7),repeat=len(base)):
            if sum(d)>6:
                continue
            assert all(8-y>=x for x,y in zip(base,d))
            assert sum((8-y-x)//3 for x,y in zip(base,d))>=need
            tested+=1
    print("deletion distributions",tested)

if __name__=="__main__":
    test_rows()
    images()
    capacity()
    print("all stability checks passed")
