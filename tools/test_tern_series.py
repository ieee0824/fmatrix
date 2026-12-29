import unittest

from tern_series import aggregate, calculate, classify, contrasts, matched


class TernSeriesTests(unittest.TestCase):
    def test_all_clocks_and_rejections(self):
        self.assertEqual(classify(True, [1.05, 1.1]), "held")
        self.assertEqual(classify(True, [1/1.05, 0.8]), "held")
        self.assertEqual(classify(True, [1.06, 1.1]), "faster")
        self.assertEqual(classify(True, [0.92, 0.94]), "slower")
        self.assertEqual(classify(False, []), "insufficient")
        def run(*observations):
            data = {("mul", "case", 128, 128, 1, "auto", "dense"): observations}
            detail, stats = aggregate(data)
            self.assertEqual(stats[0][detail[0]["result"]], 1)
            return detail[0]
        a = dict(raw=[1.2]*3, clean=[1.2]*3, pairs=3, a_ns=1, b_ns=1.2)
        self.assertEqual(run(a, a, a)["result"], "faster")
        self.assertEqual(run(a, dict(a, clean=[1.2, 1.2, 0.93]), a)["result"], "held")
        rejected = run(a, dict(a, pairs=1), a)
        self.assertEqual(rejected["raw"], "1.200000")
        self.assertEqual(rejected["clean"], "")
        self.assertEqual(rejected["result"], "insufficient")
        self.assertEqual(run(a, dict(a, pairs=0, clean=[]))["result"], "insufficient")

    def test_comparators(self):
        self.assertIn("auto/vec8", contrasts("streaming", 1))
        self.assertNotIn("auto/vec8", contrasts("streaming", 4))
        self.assertIn("auto/four", contrasts("lanes", 2))
        self.assertIn("carry/pinned", contrasts("carry", 1, 128))
        self.assertIn("carry/vec8", contrasts("carrylong", 1, 1024))
        self.assertIn("carry/span", contrasts("carrylong", 4, 384))
        self.assertNotIn("carry/balanced", contrasts("carrylong", 2, 256))
        self.assertIn("twin/short", contrasts("wing",6,128))
        self.assertIn("over84/short", contrasts("wingtail",8,1024))
        self.assertNotIn("six/carry", contrasts("wing",8,128))
        self.assertIn("b48/added", contrasts("sum2",2,384))
        self.assertNotIn("b48/added", contrasts("sum2",2,416))
        self.assertIn("added/direct", contrasts("sum2",2,416))
        from tern_product import shape_methods
        from tern_load import comparisons
        for suite,m,k,n in (("radix",240,128,1),("radix",241,1024,2),("radix",4800,384,1),
                            ("radwide",19,128,4),("radwide",240,65408,6),("radwide",80,1024,8)):
            names=shape_methods(suite,m,k,n)
            tests=list(comparisons(suite,n,k,names))
            self.assertEqual(len(tests),len(set((a,b) for a,b,_ in tests)))
            for a,_,refs in tests:
                self.assertIn(a,names)
                self.assertNotIn(a,refs)
                self.assertTrue(set(refs)<=names)
            if suite=="radix":
                self.assertIn("look30/sh30",contrasts(suite,n,k))
                self.assertIn(("sh30","all8"),[(a,b) for a,b,_ in tests])
            else:
                self.assertIn("look/shift",contrasts(suite,n,k))
                self.assertIn(("look","best8"),[(a,b) for a,b,_ in tests])
        self.assertIn("b48/pinned", contrasts("strips",1,128))
        self.assertIn("f40/vec8", contrasts("strips",1,1024))
        self.assertIn("s30/tile8", contrasts("strips",2,128))
        self.assertIn("o40/f40", contrasts("stripedge",2,12288))
        self.assertNotIn("o40/f40", contrasts("strips",2,1024))
        self.assertNotIn("b48/balanced", contrasts("strips",2,1024))
        self.assertIn("balanced",shape_methods("radix",3840,128,1))
        with self.assertRaises(ValueError):
            shape_methods("radix",4800,128,2)
        with self.assertRaises(ValueError):
            contrasts("invalid", 1)

    def test_matched_shapes(self):
        observations = {}
        for cid, raw, clean, pairs in [("a",0.2,0.3,1), ("b",1.1,1.2,2), ("c",1.2,1.3,4)]:
            observations["mul",cid,128,128,1,"auto","dense"] = [
                dict(raw=[raw]*3, clean=[clean]*3, pairs=pairs, a_ns=1, b_ns=raw)]
        line, = matched(*aggregate(observations))
        self.assertEqual((line["cases"],line["matched_cases"]),(3,2))
        self.assertEqual((line["all_wall"],line["matched_wall"],line["clean_wall"]),
                         ("1.100000","1.150000","1.250000"))

    def test_nine_panels(self):
        from tern_product import shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        for suite,m,k,n in (("nine",18,128,1),("nine",35,1024,2),("nine",720,65408,1),
                            ("nine4",144,1664,4),("nine4",719,128,4),("nine4",432,17408,4)):
            names = shape_methods(suite,m,k,n)
            rules = list(comparisons(suite,n,k,names))
            seen = {(a,b) for a,b,_ in rules}
            self.assertEqual(len(rules),len(seen))
            for a,_,refs in rules:
                self.assertIn(a,names)
                self.assertNotIn(a,refs)
                self.assertTrue(set(refs)<=names)
            self.assertIn(("same9","nine18"),seen)
            self.assertIn(("nine18","pair") if n==4 else ("nine36","all8"),seen)
            self.assertTrue(set(SUITES[suite])<=seen)
        self.assertNotIn(("pair","best8"),[(a,b) for a,b,_ in
            comparisons("spans",4,128,shape_methods("spans",16,128,4))])
        for args in (("nine4",720,128,1),("nine",720,128,4),("nine",17,128,2),("nine",720,64,1)):
            with self.assertRaises(ValueError):
                shape_methods(*args)

    def test_cover(self):
        from tern_product import shape_methods, SCHEDULES
        from tern_load import comparisons
        from tern_payback import SUITES
        for suite,widths in (("cover",(1,2)),("cover4",(4,))):
            shapes=0
            for m in (*range(72,90),*range(720,738),18,19,21,25,35,36,37,51,53,61,62,63,64,65,67,239):
                for k in (128,1024,4096,65408):
                    for n in widths:
                        try:
                            group=shape_methods(suite,m,k,n)
                        except ValueError:
                            continue
                        shapes+=1
                        rules=list(comparisons(suite,n,k,group))
                        seen={(a,b) for a,b,_ in rules}
                        self.assertEqual(len(seen),len(rules))
                        self.assertIn(("copycover","cover"),seen)
                        self.assertIn(("cover","nine18" if n==4 else "nine36"),seen)
                        self.assertTrue(set(SUITES[suite])<=seen)
                        for a,_,refs in rules:
                            self.assertIn(a,group)
                            self.assertNotIn(a,refs)
                            self.assertTrue(set(refs)<=group)
            self.assertEqual(shapes,SCHEDULES[suite][0])
        for shape in (("cover",35,1024,4),("cover4",35,1024,1),("cover",90,128,2),("cover4",80,512,4)):
            with self.assertRaises(ValueError):
                shape_methods(*shape)

    def test_fringe(self):
        from tern_product import SCHEDULES, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        sizes = [(m,k) for m in range(1,5) for k in (128,256,2048,8192,65408)]
        sizes += [(m,k) for m in range(36,54) for k in (128,256,2048,8192)]
        sizes += [(m,2048) for m in range(720,738)]
        sizes += [(144+r,65408) for r in (0,1,2,3,4,7,9,16,17)]
        for suite, widths in (("fringe",(1,2)), ("fringe4",(4,))):
            self.assertEqual(len(set(sizes))*len(widths),SCHEDULES[suite][0])
            for m,k in sizes:
                for n in widths:
                    group = shape_methods(suite,m,k,n)
                    pairs = list(comparisons(suite,n,k,group))
                    seen = {(a,b) for a,b,_ in pairs}
                    self.assertEqual(len(seen),len(pairs))
                    self.assertTrue(set(SUITES[suite])<=seen)
                    self.assertIn(("copyfringe","fringe"),seen)
                    for a,_,refs in pairs:
                        self.assertIn(a,group)
                        self.assertNotIn(a,refs)
                        self.assertTrue(set(refs)<=group)
        for shape in (("fringe",1,128,4),("fringe4",36,128,1),("fringe",5,128,2),
                      ("fringe",36,65408,1),("fringe4",149,65408,4),("fringe4",720,8192,4)):
            with self.assertRaises(ValueError):
                shape_methods(*shape)

    def test_linear_profile(self):
        import csv
        import tempfile
        from pathlib import Path
        from tern_product import SCHEDULES, linear_profile, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        profile = linear_profile()
        self.assertEqual(len(profile), SCHEDULES["linear"][0])
        records = [row for _,row in profile.values()]
        for row in records:
            m,k,n = (int(row[h]) for h in ("m","k","n"))
            roster = shape_methods("linear",m,k,n)
            self.assertEqual(len(roster),15)
            pairs = list(comparisons("linear",n,k,roster))
            seen = {(a,b) for a,b,_ in pairs}
            self.assertEqual(len(seen),len(pairs))
            self.assertTrue(set(SUITES["linear"])<=seen)
            for a,_,refs in pairs:
                self.assertIn(a,roster)
                self.assertNotIn(a,refs)
                self.assertTrue(set(refs)<=roster)
        for dims in ((10,128,4),(90,128,1),(10,512,2)):
            with self.assertRaises(ValueError):
                shape_methods("linear",*dims)
        with tempfile.TemporaryDirectory() as d:
            f = Path(d)/"profile.csv"
            for field in ("runs","eligible","mask_B","scanned","payload_B","seed","case","sha256"):
                with f.open("w") as out:
                    w = csv.DictWriter(out, fieldnames=list(records[0]))
                    w.writeheader()
                    w.writerow(dict(records[0], **{field:"-1"}))
                    w.writerows(records[1:])
                with self.assertRaises(ValueError):
                    linear_profile(f)

    def test_routing_profile(self):
        import csv
        import tempfile
        from pathlib import Path
        from tern_product import SCHEDULES, routing_profile, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        profile = routing_profile()
        self.assertEqual(len(profile), SCHEDULES["routing"][0])
        records = [row for _,row in profile.values()]
        for row in records:
            m,k,n = (int(row[h]) for h in ("m","k","n"))
            roster = shape_methods("routing",m,k,n)
            self.assertEqual(len(roster),20)
            pairs = list(comparisons("routing",n,k,roster))
            seen = {(a,b) for a,b,_ in pairs}
            self.assertEqual(len(seen),len(pairs))
            self.assertTrue(set(SUITES["routing"])<=seen)
            for a,_,refs in pairs:
                self.assertIn(a,roster)
                self.assertNotIn(a,refs)
                self.assertTrue(set(refs)<=roster)
        for dims in ((10,128,4),(90,128,1),(10,512,2)):
            with self.assertRaises(ValueError):
                shape_methods("routing",*dims)
        with tempfile.TemporaryDirectory() as d:
            f = Path(d)/"profile.csv"
            for field in ("groups","eligible","oriented","changed","nnz","exceptions","status","runs","scanned","vector_B",
                          "used","original_reads","indexed_reads","indexedall_reads","lookup_reads","indexed_B","indexedall_B",
                          "orient_B","repair_B","csr_B","linear_B","payload_B","seed","case","sha256"):
                with f.open("w") as out:
                    w = csv.DictWriter(out, fieldnames=list(records[0]))
                    w.writeheader()
                    w.writerow(dict(records[0], **{field:"-1"}))
                    w.writerows(records[1:])
                with self.assertRaises(ValueError):
                    routing_profile(f)

    def test_rescue_profile(self):
        import csv
        import tempfile
        from pathlib import Path
        from tern_product import SCHEDULES, rescue_profile, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        profile = rescue_profile()
        self.assertEqual(len(profile), SCHEDULES["rescue"][0])
        records = [row for _,row in profile.values()]
        for row in records:
            m,k,n = (int(row[h]) for h in ("m","k","n"))
            roster = shape_methods("rescue",m,k,n)
            self.assertEqual(len(roster),17)
            pairs = list(comparisons("rescue",n,k,roster))
            seen = {(a,b) for a,b,_ in pairs}
            self.assertEqual(len(seen),len(pairs))
            self.assertTrue(set(SUITES["rescue"])<=seen)
            for a,_,refs in pairs:
                self.assertIn(a,roster)
                self.assertNotIn(a,refs)
                self.assertTrue(set(refs)<=roster)
        for dims in ((10,128,4),(90,128,1),(10,512,2)):
            with self.assertRaises(ValueError):
                shape_methods("rescue",*dims)
        with tempfile.TemporaryDirectory() as d:
            f = Path(d)/"profile.csv"
            for field in ("groups","eligible","oriented","changed","nnz","exceptions","events","fallback",
                          "orient_B","repair_B","csr_B","linear_B","payload_B","seed","case","sha256"):
                with f.open("w") as out:
                    w = csv.DictWriter(out, fieldnames=list(records[0]))
                    w.writeheader()
                    w.writerow(dict(records[0], **{field:"-1"}))
                    w.writerows(records[1:])
                with self.assertRaises(ValueError):
                    rescue_profile(f)

    def test_together(self):
        from tern_product import SCHEDULES, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        sizes = [(m,k) for m in range(1,18) for k in (128,512,2048,8192,65408)]
        sizes += [(m,k) for m in range(36,54) for k in (2048,8192)]
        sizes += [(144+r,65408) for r in (0,3,4,5,7,8,9,11,12,13,16,17)]
        sizes += [(720+r,2048) for r in (0,4,5,8,9,12,13,16,17)]
        for suite, widths in (("together",(1,2)), ("together4",(4,))):
            self.assertEqual(len(set(sizes))*len(widths),SCHEDULES[suite][0])
            for m,k in sizes:
                for n in widths:
                    group = shape_methods(suite,m,k,n)
                    pairs = list(comparisons(suite,n,k,group))
                    seen = {(a,b) for a,b,_ in pairs}
                    self.assertEqual(len(seen),len(pairs))
                    self.assertTrue(set(SUITES[suite])<=seen)
                    self.assertIn(("copytogether","together"),seen)
                    for a,_,refs in pairs:
                        self.assertIn(a,group)
                        self.assertNotIn(a,refs)
                        self.assertTrue(set(refs)<=group)
        for shape in (("together",1,128,4),("together4",36,2048,1),("together",5,256,2),
                      ("together",36,65408,1),("together4",145,65408,4),("together4",720,8192,4)):
            with self.assertRaises(ValueError):
                shape_methods(*shape)

        from collections import Counter
        from tern_groups import bands
        counts = Counter(b for m,k in sizes for n in (1,2,4) for b in bands("together",m,k,n))
        self.assertEqual((counts["all"],counts["shared"],counts["long-shared"],counts["split"]),
                         (426,321,243,49))
        self.assertEqual((counts["long-side"],counts["long-bulk"],counts["single"],counts["bulk-only"]),
                         (117,126,93,12))

    def test_edgerule(self):
        from collections import Counter
        from tern_product import EDGE_BLOCKS, SCHEDULES, edge_reader, shape_methods
        from tern_load import comparisons
        from tern_payback import SUITES
        chosen = Counter()
        for suite, widths in (("edgerule",(1,2)), ("edgerule4",(4,))):
            found = set()
            for start,k in EDGE_BLOCKS:
                for m in range(start,start+18):
                    for n in widths:
                        found.add((m,k,n))
                        group = shape_methods(suite,m,k,n)
                        pairs = list(comparisons(suite,n,k,group))
                        seen = {(a,b) for a,b,_ in pairs}
                        self.assertEqual(len(seen),len(pairs))
                        self.assertTrue(set(SUITES[suite])<=seen)
                        self.assertIn(("route","nine18" if n==4 else "nine36"),seen)
                        for a,_,refs in pairs:
                            self.assertIn(a,group)
                            self.assertNotIn(a,refs)
                            self.assertTrue(set(refs)<=group)
                        chosen[n] += edge_reader(m,k,n)=="cover"
            self.assertEqual(len(found),SCHEDULES[suite][0])
        self.assertEqual(chosen,{1:56, 2:41, 4:56})
        for shape in (("edgerule",36,384,4),("edgerule4",36,384,1),("edgerule",54,384,2)):
            with self.assertRaises(ValueError):
                shape_methods(*shape)

    def test_trials(self):
        for suite in ("lanes", "tails", "repeat", "streaming", "duets", "spans", "edge3", "carry", "carrylong", "wing", "wingtail", "strips", "stripedge", "sum2", "radix", "radwide", "nine", "nine4", "cover", "cover4", "edgerule", "edgerule4", "fringe", "fringe4", "together", "together4", "linear", "rescue", "routing", "patch"):
            with self.subTest(suite=suite):
                calculate(suite, True)


if __name__ == "__main__":
    unittest.main()
