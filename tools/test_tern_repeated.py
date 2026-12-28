import unittest

from tern_repeated import outcome, summary, inventory


class RepeatedTests(unittest.TestCase):
    def test_all_classifications(self):
        self.assertEqual(outcome("insufficient","faster"),"insufficient")
        self.assertEqual(outcome("faster","held"),"mixed")
        self.assertEqual(outcome("slower","faster"),"opposite")
        self.assertEqual(outcome("faster","faster"),"faster")

    def test_survivors(self):
        def row(i,raw,clean):
            data=dict(case=str(i),n="1",phase="mul",method="a",reference="b",raw=str(raw))
            for rule in ("series","local","common"):
                data[rule]=str(clean) if clean else ""
                data[rule+"_result"]="faster" if clean else "insufficient"
            return data
        a=inventory([row(1,1.1,1.2),row(2,100,0)])
        b=inventory([row(2,3,3),row(1,1.15,1.16)])
        first=summary(a,b)[0]
        self.assertEqual((first["common"],first["wins"],first["insufficient"]),(1,"1",1))
        self.assertEqual((first["same1"],first["same2"]),("1.100000","1.150000"))
        with self.assertRaises(ValueError):
            inventory([row(1,1,1),row(1,1,1)])
        with self.assertRaises(ValueError):
            summary(a,{})


if __name__=="__main__":
    unittest.main()
