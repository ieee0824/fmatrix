"""Cross-check the operation counts by direct enumeration, including zeros."""
from random import Random
from unittest import TestCase, main
from image_work import counts


class CheckCounts(TestCase):
    def test_enumerate(self):
        rng = Random(801)
        for m,k,n,common in [(1,1,1,0),(33,3,32,32),(65,7,101,64),(101,5,101,101)]:
            a, b = [[[rng.randrange(4) for _ in range(k)] for _ in range(t)] for t in (m,n)]
            b[:common] = a[:common]
            data = counts(a,b)
            scalar = paired = reduced = 0
            for i,x in enumerate(a):
                for j,y in enumerate(b):
                    scalar += sum(bool(z*w) for z,w in zip(x,y))
                    nupdates = sum(any(x[l:l+2]) and any(y[l:l+2]) for l in range(0,k,2))
                    paired += nupdates
                    if not (j//32 < i//32 < data['shared_stripes']):
                        reduced += nupdates
            self.assertEqual((scalar, paired, reduced),
                             (data['sparse_updates'],data['pair_full_updates'],data['pair_updates']))

    def test_mask_end(self):
        got = counts([[0,2,3],[4,5,0]],[[0,2,3],[4,5,0]])
        self.assertEqual(got['pair_bytes'],18)
        self.assertEqual(got['shared_stripes'],1)


if __name__ == "__main__":
    main()
