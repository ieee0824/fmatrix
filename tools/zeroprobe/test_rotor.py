"""Independent traffic, tail and instruction-count checks for the ARMv6 selector loops."""
import unittest

from analyze import FOCUS
from build_probe import inventory
from row_rotor_asm import MODES,OUTPUT,kernel,source


class SelectorWindows(unittest.TestCase):
    def test_every_loop_reads_exactly_one_row(self):
        self.assertEqual(OUTPUT.read_text(),source())
        for mode in MODES:
            for width in (6,7,8):
                if mode=="tight" and width==8:
                    continue
                asm = kernel(mode,width)
                count = 4*asm.count("MOVW.P 4(R1)")+8*asm.count("MOVM.IA.W (R1)")
                tail = 2*asm.count("MOVHU.P 2(R12)")+asm.count("MOVBU.P 1(R12)")
                want = (24,20,16)
                if mode=="ten":
                    want = (28,24,24)
                    self.assertEqual(asm.count("AND R4>>27"),int(width<8))
                if mode=="tight":
                    want = (22,19)
                self.assertEqual(count+tail,want[width-6],(mode,width))
                loads = sum(asm.count("; "+s) for s in ("FIRSTADD","FIRSTSUB","A0","S0","A1","S1"))
                self.assertEqual(loads,127//width+1)
                self.assertEqual(asm.count("FIRSTADD")+asm.count("FIRSTSUB"),1)

    def test_comparability(self):
        now = inventory(offline=True,suite="rotor")
        prev = inventory(offline=True,suite="hop")
        cases = lambda xs: [(r["case"],r["m"],r["k"],r["size"]) for r in xs]
        self.assertEqual(cases(now),cases(prev))
        residuals = {}
        for case in now:
            methods = {r["method"]:r for r in case["methods"]}
            for label in FOCUS["rotor"].split():
                for name in label.split("/"):
                    self.assertIn(name,methods)
            for w,bases,loads in (("6",3,3),("7",5,2),("8",8,2)):
                pos,rot,bulk = [methods[k+w] for k in ("pos","rot","bulk")]
                for a,b,d in ((pos,rot,bases),(rot,bulk,loads)):
                    for k in ("left","work","allocated"):
                        self.assertEqual(a[k],b[k])
                    key = a["method"],b["method"]
                    extra = a["insns"]-b["insns"]-d*case["m"]
                    self.assertEqual(residuals.setdefault(key,extra),extra)
                if w!="8":
                    self.assertEqual(methods["pair"+w]["left"],methods["tight"+w]["left"])
            self.assertEqual(methods["fast8"]["left"],methods["rot8"]["left"])
        self.assertEqual(len(residuals),6)


if __name__=="__main__":
    unittest.main()
