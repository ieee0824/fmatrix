import unittest

from armprobe import cover_cases as cc


class CellCover(unittest.TestCase):
    def test_every_placement(self):
        for k in (4,8,12):
            def place(i,used,d,h,in_run):
                if i==k:
                    yield used,(4*d+h,h)
                    return
                yield from place(i+1,used,d,h,False)
                if i+4<=k:
                    yield from place(i+4,used|(15<<i),d+1,h+(not in_run),True)
            options = list(place(0,0,0,0,False))
            for mask in range(1<<k):
                want = min(cost for use,cost in options if not mask&~use)
                d,h = cc.optimum(bytes((mask>>i)&1 for i in range(k)))
                self.assertEqual((4*d+h,h),want)

    def test_boundaries(self):
        self.assertEqual(cc.optimum(bytes(2048)),(0,0))
        self.assertEqual(cc.optimum(bytes([2])*2048),(512,1))
        self.assertEqual(cc.optimum(bytes([1,0,0,0,0,0,0,0])*256),(256,256))
        with self.assertRaises(ValueError):
            cc.optimum(bytes(13))
