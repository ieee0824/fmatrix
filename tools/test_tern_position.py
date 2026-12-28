import unittest

from tern_position import OFFSETS, contrasts, names, placement, swaps


class Positions(unittest.TestCase):
    def test_relabel(self):
        for series in (1,2):
            first={}
            for name in names("swap"):
                p,w,d=swaps(name,series==2)
                first[name]=dict(plan_slot=p,tmp_mod=w*128,dst_mod=d*64,order=str(series%2))
            placement(first,"swap",series)
            records=list(contrasts("swap",first))
            self.assertEqual(len(records),15)
            self.assertEqual(records[0][2:],("alias","p0w0d0"))
            a,b=records[1][2:]
            self.assertEqual((first[a]["plan_slot"],first[b]["plan_slot"]),(1,0))
            for method,ref,a,b in records[3:]:
                slot=("left","work","output").index(method.split("1_")[0])
                c=swaps(a,series==2)
                e=swaps(b,series==2)
                self.assertEqual(sum(i!=j for i,j in zip(c,e)),1)
                self.assertEqual((c[slot],e[slot]),(1,0))
            first["alias"]["dst_mod"]+=4
            with self.assertRaises(ValueError):
                placement(first,"swap",series)

    def test_strides(self):
        first={key:dict(plan_slot=0,tmp_mod=0,dst_mod=0) for key in names("stride")}
        for n in OFFSETS:
            first["w"+str(n)]["tmp_mod"]=n
            first["d"+str(n)]["dst_mod"]=n
        placement(first,"stride",1)
        self.assertEqual(len(list(contrasts("stride",first))),17)
        first["aligned"]["tmp_mod"]=64
        with self.assertRaises(ValueError):
            placement(first,"stride",1)


if __name__=="__main__":
    unittest.main()
