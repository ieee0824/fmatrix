"""Addresses for the two immutable receiver sizes."""
import unittest
from build_probe import checked_size,frame_layout


class FrameLimits(unittest.TestCase):
    def test_spans(self):
        for suite,exponent,frame_mib,arena_mib in (("peel",14,4,32),("grid",16,10,20),("found",16,10,20),("mend",16,10,20),("panel32",16,10,20),("pairvote",16,10,20),("splitvote",16,10,20),("jump",16,10,20),("affine",16,10,20),("shorten",16,10,20),("regscan",16,10,20),("slots",16,10,20)):
            frame,m,arena = frame_layout(suite)
            self.assertEqual((frame,m,arena),(frame_mib<<20,1<<exponent,arena_mib<<20))
            self.assertEqual((16<<20)+2*frame+(8<<20)+arena,64<<20)
            self.assertEqual(checked_size(m,128,suite),576+144*m)
            self.assertLessEqual(checked_size(m,128,suite)+20,frame)
            for rows,k in ((0,8),(-1,128),(m+1,128),(1,0),(1,129)):
                with self.assertRaises(ValueError):
                    checked_size(rows,k,suite)
        self.assertGreater(checked_size(65516,128,"grid"),9_000_000)
        with self.assertRaises(ValueError):
            checked_size(65516,128,"peel")


if __name__=="__main__":
    unittest.main()
