"""Independent shortest-path and two-state checks for the signed prefix theorem."""
import itertools
import random
import unittest

from row_alternating_arm import counts_for
from test_alternating import atoms


def model(x,k,free=False):
    # Find a binary path with minimum Hamming distance plus total
    # variation. The far right can either pay for P_k or start in either state.
    costs = (0,int(not free))
    for j in reversed(range(k)):
        b = (x>>j)&1
        u,v = costs
        costs = (min(u,v+1)+b,min(v,u+1)+1-b)
    return min(costs)


def matching(x,k,free=False):
    # Count disjoint transitions, using run lengths only.
    s = format(x^(x>>1),f"0{k}b")[int(free):]
    return sum((1+len(t))//2 for t in s.split("0"))


def carries(x,k,free=False):
    d = x^(x>>1)
    if free:
        d &= (1<<(k-1))-1
    even = ((1<<(k+(k&1)))-1)//3
    starts = d&~(d<<1)
    # Select every second edge of each run, counted from its low end.
    singles = d&((d+(starts&even))^(even<<1))
    ends = d&~(singles|(singles>>1))
    return singles,ends


def replay(x,k,free=False):
    s,e = carries(x,k,free)
    assert not s&e and not s&(s>>1)
    state = (x>>(k-1)) if free else 0
    # Use independent binary coefficients in each column. A negative
    # temporary coefficient must not borrow a bit from its neighbour.
    out = [state]*k
    for j in reversed(range(k)):
        sign = 1-2*state
        if (s>>j)&1:
            out[j] += sign
        if (e>>j)&1:
            for i in range(j+1):
                out[i] += sign
            state ^= 1
    assert out==[(x>>j)&1 for j in range(k)],(x,k,free)
    return (s|e).bit_count()


class Turns(unittest.TestCase):
    def test_unrestricted(self):
        for k in range(1,10):
            single,_,alphabet,_ = atoms(k)
            alphabet.update(-v for v in single)
            pending = {sum(v for i,v in enumerate(single) if x>>i&1):x for x in range(1<<k)}
            visited,layer = {0},{0}
            for depth in range(k+1):
                for value in layer & pending.keys():
                    x = pending.pop(value)
                    self.assertEqual(depth,matching(x,k),(k,x))
                if not pending:
                    break
                layer = {v+w for v in layer for w in alphabet}-visited
                visited.update(layer)
            self.assertFalse(pending)
            self.assertEqual(depth,(k+1)//2)

    def test_bounds(self):
        for k in range(1,17):
            largest = [0]*3
            for x in range(1<<k):
                y = x^((1<<k)-1)
                c,q = counts_for(x,k)[1],counts_for(y,k)[1]
                f,g = matching(x,k),matching(x,k,True)
                h = min(c,q)
                self.assertEqual(f,model(x,k))
                self.assertEqual(g,model(x,k,True))
                self.assertEqual(g,min(f,matching(y,k)))
                self.assertEqual(f,replay(x,k))
                self.assertEqual(g,replay(x,k,True))
                self.assertTrue(g<=h and 2*h<=3*g and f<=c)
                self.assertLessEqual(2*min(c,1+q),3*f+1)
                largest = [max(x,y) for x,y in zip(largest,(f,g,h))]
            self.assertEqual(largest,[(k+1)//2,k//2,k//2])
        # In column order the six-bit row is 101100.
        self.assertEqual((counts_for(13,6)[1],counts_for(13^63,6)[1],matching(13,6,True)),(3,3,2))

    def test_boundaries(self):
        rng = random.Random(202612280941)
        for k in range(17,129):
            mask = (1<<k)-1
            for x,free in itertools.product([0,mask,mask//3,(mask//3)<<1]+[rng.getrandbits(k)
                                           for _ in range(24)],(False,True)):
                self.assertEqual(model(x,k,free),replay(x,k,free))


if __name__=="__main__":
    unittest.main()
