import csv
from io import StringIO
import unittest

import chain_native as cn
import chain_native_report as report


def sample(wall=1000, pre=1000, post=1000):
    return dict(wall_ns=wall, cpu_ns=wall, thread_ns=wall, pre_ns=pre, post_ns=post,
                probe_reps=4, reps=1, products=1, left_B=8, work_B=16, groups=7)


class Native(unittest.TestCase):
    def test_thresholds(self):
        self.assertTrue(report.admissible([sample(post=1100),sample() | {"thread_ns":950}],5,10))
        self.assertFalse(report.admissible([sample(post=1101)],5,10))
        self.assertFalse(report.admissible([sample() | {"thread_ns":949}],5,10))
        self.assertFalse(report.admissible([sample() | {"cpu_ns":1051}],5,10))
        self.assertFalse(report.admissible([sample(1000, 1110, 1110),sample()],5,10))
        self.assertTrue(report.admissible([sample(),sample(1000, 1040, 1050)],2,5))

    def test_pair_and_window(self):
        blocks = [{(i,d):{"new":sample(4000 if d else 1000),"old":sample(3000)}
                   for i in range(cn.PAIRS) for d in (0,1)} for _ in range(cn.WINDOWS)]
        r = report.measure(blocks,"new","old")
        self.assertEqual(float(r["speed"]),1.5)
        self.assertEqual(float(r["forward"]),3)
        self.assertEqual(float(r["reverse"]),0.75)
        self.assertEqual((r["enough"],r["passed"]),(1,24))
        for pair in range(cn.PAIRS):
            blocks[0][pair,0]["old"]["cpu_ns"]=50
        r = report.measure(blocks,"new","old")
        self.assertEqual((r["enough"],r["passed"]),(0,18))
        self.assertEqual(float(r["speed"]),1.5)

    def test_independent_seeds(self):
        jobs=[job for mode in cn.ALL_MODES for job in cn.schedule(mode)]
        self.assertEqual(len(jobs), 480+38*4+50*4+5*66*4)
        self.assertEqual(len(set(job["order_seed"] for job in jobs)),len(jobs))
        for mode in cn.ALL_MODES:
            for w in range(cn.WINDOWS):
                self.assertEqual({j["case"] for j in jobs if j["mode"]==mode and j["window"]==w},
                                 set(cn.archive(mode)))

    def test_confirm_cases_and_controls(self):
        before, after = cn.archive(), cn.archive("confirm")
        self.assertEqual(len(after.keys() - before.keys()), 14)
        for name in before:
            for method, original in before[name].items():
                for k in ("inputs", "answer", "retained_B", "work_B"):
                    self.assertEqual(original[k], after[name][method][k])
        for mode in cn.ALL_MODES:
            compared = {t for pair in report.references(mode) for t in pair}
            self.assertEqual(compared, set(cn.methods(mode)))

    def test_policy_measures_time_loss(self):
        common = dict(suite="x",method="zip-four",reference="local-chain",
                      enough=0,stable="NA")
        rows = [dict(**common,case="a",speed="0.8"),dict(**common,case="b",speed="1.2")]
        plan = [dict(case="a",choice="zip-four"),dict(case="b",choice="local-chain")]
        a,b = report.zip_policy(rows,plan)
        self.assertEqual((a["faster"],b["faster"]),(0,0))
        self.assertAlmostEqual(float(a["overhead_pct"]),25)
        self.assertAlmostEqual(float(b["overhead_pct"]),20)
        self.assertEqual((a["stable_choice_speed"],b["stable_choice_speed"]),("NA","NA"))

    def test_replay_zip_and_check_traffic(self):
        folder = cn.OUT/"zip"
        results = report.render(folder,"zip")
        for name,text in results.items():
            self.assertEqual((folder/name).read_text(), text)
        def rows(file):
            return list(csv.DictReader(StringIO(results[file+".csv"])))
        archive = cn.archive("zip")
        traffic = {r["case"]:r for r in rows("traffic")}
        policy = {r["case"]:r for r in rows("policy")}
        self.assertEqual(archive.keys(), traffic.keys())
        self.assertEqual(archive.keys(), policy.keys())
        for name,record in traffic.items():
            z,g,e,d = (int(record[k]) for k in ("nnz","groups_of_four","exceptions","dense_blocks"))
            self.assertEqual(int(record["old_sdot"])-int(record["zip_sdot"]), 2*g)
            self.assertEqual(int(record["old_rhs_load_B"])-int(record["zip_rhs_load_B"]), 8*e)
            self.assertEqual(int(record["csr3_rhs_load_B"]), 4*z)
            self.assertEqual(int(record["csr3_left_B"]), int(archive[name]["csr"]["retained_B"])-z)
            self.assertEqual(policy[name]["choice"], "zip-four" if e>2*d else "local-chain")
            if name.startswith("slots-") and not name.endswith("-shuffle"):
                twin = archive[name+"-shuffle"]["local-chain"]
                old = archive[name]["local-chain"]
                self.assertEqual(old["answer"],twin["answer"])
                self.assertNotEqual(old["inputs"],twin["inputs"])
                self.assertEqual(old["nnz"],twin["nnz"])
                self.assertEqual(archive[name]["local-cover"]["retained_B"],
                                 archive[name+"-shuffle"]["local-cover"]["retained_B"])

    def test_cell_preflight(self):
        data = cn.cell_reference()
        for case in cn.archive("cells"):
            def line(method):
                r = cn.cell_record(data,case,method)
                return " ".join(map(str,[method,r["groups"],r["retained_B"],
                                        int(r["work_B"])//2,r["codes"]]))
            lines = [line(t) for t in cn.CELLS[3:]]
            cn.check_cells(lines,data,case)
            for changed in (lines[:-1],lines[:-1]+[lines[-1]+"1"],list(reversed(lines))):
                with self.assertRaises(ValueError):
                    cn.check_cells(changed,data,case)

    def test_cell_data(self):
        folder = cn.OUT/"cells"
        with (folder/"groups.csv").open() as f:
            groups = list(csv.DictReader(f))
        main = [r for r in groups if r["suite"]=="vote-high" and
                r["method"]=="vote-4" and r["reference"]=="zip-four"]
        self.assertEqual(len(main),1)
        self.assertEqual((int(main[0]["cases"]),int(main[0]["total_pairs"])),(8,576))
        self.assertEqual({r["method"] for r in groups}|{r["reference"] for r in groups},set(cn.CELLS))

    def test_public_preflight(self):
        for g in cn.archive("pairs").values():
            lines = [" ".join(map(str,[t,*cn.panel_reference(g,t)])) for t in cn.PUBLIC]
            cn.check_public(lines,g)
            with self.assertRaises(ValueError):
                cn.check_public(lines[::-1],g)
            self.assertLessEqual(int(g["local-pairs"]["retained_B"]),int(g["local-chain"]["retained_B"]))

    def test_first_reuse(self):
        # Build a range of ties, finite winning intervals and no-win cases.
        for extra in range(-5,6):
            for saving in range(-5,6):
                common = dict(suite="x",case="x",ref_ns="10.000",speed="1",enough=1)
                fresh = dict(**common,method="local-pairs",reference="dense",time_ns=f"{10-saving}.000")
                first = dict(**common,method="first-local-pairs",reference="first-dense",time_ns=f"{10+extra}.000")
                out, = report.reuse_costs([fresh,first])
                lo,hi = out["first_win"],out["last_win"]
                for n in (*range(1,10),100000):
                    self.assertEqual(bool(lo and lo<=n and (not hi or n<=hi)),extra<(n-1)*saving)

    def test_octet_preflight(self):
        for g in cn.archive("octets").values():
            lines = [" ".join(map(str,[name,g[name]["retained_B"],int(g[name]["work_B"])//2,
                                        g[name]["groups8"],g[name]["checksum"]])) for name in cn.OCTETS]
            cn.check_octets(lines,g)
            with self.assertRaises(ValueError):
                cn.check_octets(lines[:-1]+[lines[-1]+"0"],g)
            self.assertEqual(int(g["index-16"]["retained_B"])-int(g["index-12"]["retained_B"]),
                             4*int(g["index-12"]["groups8"]))

    def test_frame_preflight(self):
        for g in cn.archive("frames").values():
            lines = [" ".join(map(str,[name,g[name]["retained_B"],int(g[name]["work_B"])//2,
                                        g[name]["groups"],g[name]["checksum"]])) for name in cn.FRAMES]
            cn.check_octets(lines,g,"frames")
            with self.assertRaises(ValueError):
                cn.check_octets(lines[::-1],g,"frames")
            self.assertEqual(int(g["words-8"]["retained_B"])-int(g["frame-4"]["retained_B"]),
                             4*int(g["frame-4"]["groups"]))
            self.assertEqual(g["frame-4"]["checksum"],g["frame-8"]["checksum"])

    def test_base8_preflight(self):
        data = cn.archive("base8")
        self.assertEqual(len(data),66)
        for g in data.values():
            lines = [" ".join(map(str,[name,g[name]["retained_B"],int(g[name]["work_B"])//2,
                                        g[name]["groups"],g[name]["checksum"]])) for name in cn.BASE8]
            cn.check_octets(lines,g,"base8")
            with self.assertRaises(ValueError):
                cn.check_octets(lines[1:]+lines[:1],g,"base8")
            self.assertEqual(g["split-12"]["groups"],g["base-8"]["groups"])
            self.assertEqual(g["index-12"]["retained_B"],g["split-12"]["retained_B"])
            self.assertEqual(int(g["index-12"]["retained_B"])-int(g["base-8"]["retained_B"]),
                             4*int(g["base-8"]["groups"]))
