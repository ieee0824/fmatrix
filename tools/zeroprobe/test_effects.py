"""Run secondary endpoint tests without a board or saved wall times."""
from fractions import Fraction
import unittest

from effects import COLEX, FOCUS, bands, boundary, compare, miss_counts
from row_compact import read


class ExtraEndpoints(unittest.TestCase):
    def test_half_event_and_strict_miss_cut(self):
        self.assertEqual(miss_counts({"reps":2048,"miss1":"0.000244"},1), [Fraction(1,4096)])
        pairs,times = {},{}
        for pair in FOCUS["routes"].split():
            a,b = pair.split("/")
            pairs["q",a,b] = dict(m=1,result="held",speed1="1",speed2="1",
                                 first_win1="42",first_win2="12")
            for method in (a,b):
                times["q",method] = dict(m=1,reps=4,miss1="20",miss2="20",
                                         left_B=1,work_B=0,setup_us1=10,setup_us2=12)
        times["q","both"].update(miss1="19",miss2="18")
        row = compare("routes",times,pairs,2)["effects"][0]
        self.assertEqual((row["less_miss"],row["first_win_all"]),(0,""))
        times["q","both"]["miss1"] = "18.875"
        row = compare("routes",times,pairs,2)["effects"][0]
        self.assertEqual((row["less_miss"],row["faster_less_miss"]),(1,0))

    def test_pascal_groups(self):
        labels = [bands("pascal",r["case"],int(r["m"])) for r in read(COLEX.parent.parent/"pascal/cases.csv")]
        self.assertEqual([labels.count(k) for k in ("prior","boundary","new")],[16,10,25])

    def test_switch23_groups(self):
        cases = read(COLEX.parent.parent/"switch23/cases.csv")
        labels = [bands("switch23",r["case"],int(r["m"])) for r in cases]
        self.assertEqual([labels.count(k) for k in ("fixed","front","patch","spread")],[6,18,18,18])

    def test_trios_groups(self):
        cases = read(COLEX.parent.parent/"trios/cases.csv")
        labels = [bands("trios",r["case"],int(r["m"])) for r in cases]
        self.assertEqual(labels,[r["band"] for r in cases])
        self.assertEqual([labels.count(k) for k in ("prior","strips","twins","cross","linked")],[30,18,12,6,6])

    def test_groups(self):
        self.assertEqual(bands("biaxis","dual-union-32",1024),"designed")
        self.assertEqual(bands("biaxis","ragged-car-prime",1723),"external")
        self.assertEqual(bands("twins","twins-hidden-509",509),"new")
        self.assertEqual(bands("twins","strips-spike-509",509),"strips")
        self.assertEqual(bands("twins","tr-paint-sorted-257",257),"prior")
        self.assertEqual(bands("radii","radii-scatter2-4093",4093),"scatter2")
        for profile,band in (("front64","front"),("spread2","spread"),("all2","fixed"),("all3","fixed")):
            for family in ("rows23","streams23"):
                self.assertEqual(bands(family,f"rows23-{profile}-509",509),band)
        self.assertEqual(bands("rows23","tr-paint-rare-3840",3840),"prior")
        self.assertEqual(bands("layout","tr-paint-sorted-257",257),"small")
        self.assertEqual(bands("layout","tr-paint-full-3840",3840),"large")
        self.assertEqual(bands("layout","tr-front-4093x128",4093),"other128")
        self.assertEqual(bands("fast","tr-paint-shuffled-15360",15360),"15360")

    def test_constant_winner_and_held(self):
        pairs,times = {},{}
        for r in read(COLEX):
            c = r["case"]
            for s in ("","-turn"):
                a,b = "half"+s,"broom"+s
                pairs[c,a,b] = dict(result="held" if s else "faster",speed1="2",speed2="2")
                times[c,a] = dict(ns1=1,ns2=2)
                times[c,b] = dict(ns1=2,ns2=4)
        out = boundary(times,pairs,2)
        self.assertEqual(len(out["predictions"]),30)
        switch = [r for r in out["losses"] if r["group"]=="holdout" and r["rule"]=="switch"]
        self.assertEqual([r["hit"] for r in switch],[6,0])
        self.assertEqual([r["held"] for r in switch],[0,10])
        self.assertEqual([r["miss"] for r in switch],[4,0])
        self.assertEqual(switch[0]["max_loss1"],"1.000000")
        self.assertEqual(switch[0]["median_loss2"],"0.000000")


if __name__=="__main__":
    unittest.main()
