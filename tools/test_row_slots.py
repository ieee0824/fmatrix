"""Check the optimizer against exhaustive permutations of small real windows."""
from itertools import permutations
import unittest

from row_slots_asm import schedules, sources
from row_slots_loops import trace
from row_slots_order import operations, optimize


def reference(ops):
    # Enforce every pairwise conflict directly, independent of the last
    # writer graph, and simulate availability with absolute issue times.
    edges = []
    for j,right in enumerate(ops):
        for i,left in enumerate(ops[:j]):
            if (set(left.writes).intersection(right.reads+right.writes)
                    or set(right.writes).intersection(left.reads)):
                edges.append((i,j))
    for perm in permutations(range(len(ops))):
        pos = [perm.index(i) for i in range(len(ops))]
        if all(pos[i]<pos[j] for i,j in edges):
            inversions = sum(x>y for j,y in enumerate(perm) for x in perm[:j])
            yield perm,inversions


class SlotOrder(unittest.TestCase):
    def test_windows(self):
        count = 0
        for _,_,ops in sources():
            for i in (0,(len(ops)-7)//2,len(ops)-7):
                sample = ops[i:i+7]
                legal = list(reference(sample))
                for full in (False,True):
                    perm,cost,_ = optimize(sample,full)
                    best = min((trace(sample,p,full)[1],d,p) for p,d in legal)
                    self.assertEqual((cost,perm),(best[0],best[2]))
                    count += 1
        self.assertEqual(count,84)

    def test_loops(self):
        for _,_,ops in sources():
            baseline = trace(ops,range(len(ops)),True)[0]
            choices = list(schedules(ops))
            for k,(_,order,_,_) in enumerate(choices):
                semantics,cost = trace(ops,order,True)
                self.assertEqual(baseline,semantics)
                self.assertGreaterEqual(cost,choices[2][2])
                self.assertGreaterEqual(trace(ops,order,False)[1],choices[1][2])
                if k:
                    self.assertNotEqual(order,choices[0][1])

    def test_reactivation(self):
        # The pointer register is read by both additions. Loading a new
        # pointer before either addition would violate the last-reader edge.
        ops = operations(["MOVW hop-8(SP),R14","ADD R14,R2","ADD R14,R3",
                          "MOVW limit-4(SP),R14","CMP R1,R14"])
        for full in (False,True):
            perm,_,_ = optimize(ops,full)
            self.assertIn(perm,[(0,1,2,3,4),(0,2,1,3,4)])
            self.assertEqual(trace(ops,perm,full)[0],trace(ops,range(5),full)[0])

    def test_reject_unmodeled(self):
        with self.assertRaises(ValueError):
            operations(["MUL R4,R8,R9"])


if __name__=="__main__":
    unittest.main()
