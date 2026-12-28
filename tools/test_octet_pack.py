"""Exhaustive small words for the ordered packing lemma in docs/OCTET_PACK.md."""
import unittest


def constant(b,s,t):
    return sum(1<<(b*(s-1-j)+t*j) for j in range(s))


class PackedDigits(unittest.TestCase):
    def test_constants(self):
        self.assertEqual(constant(8,4,1),0x01020408)
        self.assertEqual(constant(8,4,2),0x01041040)
        self.assertEqual(constant(8,8,1),0x0102040810204080)

    def test_every_digit(self):
        for b in range(1,11):
            for t in range(1,b+1):
                for s in range(1,b//t+1):
                    for r in range(1,b//(t*s)+1):
                        c = constant(b,s,t)
                        for expected in range(1<<(r*s*t)):
                            z = 0
                            for group in range(r):
                                x = 0
                                for i in range(s):
                                    v = expected>>(t*(s*group+i)) & ((1<<t)-1)
                                    x |= v<<(b*i)
                                z |= x<<(s*t*group)
                            self.assertEqual((z*c)>>(b*(s-1)) & ((1<<b)-1),expected,
                                             (b,s,r,t,expected))


if __name__=="__main__":
    unittest.main()
