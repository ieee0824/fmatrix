"""Search unrestricted integer sums of singles and signed prefixes on small widths."""
from itertools import accumulate
import unittest

from row_alternating_arm import counts_for, permutation


def atoms(k):
    # Encode a signed coefficient vector in one Python integer. Sums up
    # to depth k have coefficients in [-k,k]. Equal encodings therefore
    # imply equality in every digit, starting with the least significant.
    single = [(2*k+1)**i for i in range(k)]
    prefix = list(accumulate(single))
    all_terms = set(single+prefix+[-v for v in prefix])
    needed = set(single+prefix+[-v for v in prefix[:max(0,k-3)]])
    return single,prefix,all_terms,needed


class AlternatingProof(unittest.TestCase):
    def test_shortest_sum(self):
        # No assumption on coefficient signs, output order, adjacency of
        # endpoints or alternation, except that -B_i is not a new atom.
        for k in range(1,10):
            single,_,alphabet,_ = atoms(k)
            pending = {sum(w for i,w in enumerate(single) if x>>i&1):x for x in range(1<<k)}
            visited,layer = {0},{0}
            for depth in range(k+1):
                for value in layer & pending.keys():
                    x = pending.pop(value)
                    self.assertEqual(depth,counts_for(x,k)[1],(k,x))
                if not pending:
                    break
                layer = {v+w for v in layer for w in alphabet}-visited
                visited.update(layer)
            self.assertFalse(pending)
            self.assertEqual(depth,(2*k+1)//3)

    def test_mandatory_values(self):
        for k in range(1,17):
            single,prefix,alphabet,needed = atoms(k)
            # All singles and leading intervals require one term. The
            # other mandatory values each have a two-term witness.
            forced = set(single+prefix)
            for start in range(1,k-2):
                target = prefix[-1]-prefix[start-1]
                choices = [{a,target-a} for a in alphabet if target-a in alphabet]
                self.assertTrue(choices)
                forced.update(set.intersection(*choices))
            self.assertEqual(forced,needed)
            self.assertEqual(len(needed),2*k-1+max(0,k-3))

    def test_permutations(self):
        for length in (8,4,2,1):
            perm = permutation(length)
            self.assertEqual(sorted(perm),list(range(128)))
            for mask in range(256):
                x = sum(1<<perm[32*q+8*((mask>>(2*q))&3)+j] for q in range(4) for j in range(8))
                self.assertEqual(x.bit_count(),32)
                self.assertLessEqual(counts_for(x)[1],min(32,64//length))


if __name__=="__main__":
    unittest.main()
