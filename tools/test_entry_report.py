import csv
from io import StringIO
import unittest

from armprobe import entry_report as er


class EntryTest(unittest.TestCase):
    def test_disassembly(self):
        for plain in (False, True):
            code = [0xe202c07f if plain else 0xe202c03f, 0xe08ff10c, 0xe1a00000]
            if plain:
                code.append(0xe1a00000)
            code.extend(er.s.SLOT*8)
            code.extend([0xe2522080, 0xaaffffb5] if plain else [0xe2922040, 0xbaffffb5])
            body = {4096+4*i: op for i, op in enumerate(code)}
            self.assertEqual(er.s.linked(body, plain), 4100)
            for index in range(8):
                broken = body.copy()
                broken[4108+4*plain+36*index] ^= 1
                with self.assertRaises(ValueError):
                    er.s.linked(broken, plain)

    def test_rebuild(self):
        for name, text in er.render(StringIO((er.DEFAULT/"unified.csv").read_text())).items():
            self.assertEqual((er.DEFAULT/name).read_text(), text)
        with (er.DEFAULT/"targets.csv").open() as f:
            rows = list(csv.DictReader(f))
        with (er.DEFAULT/"summary.csv").open() as f:
            for row in csv.DictReader(f):
                c = int(row["groups"]) if row["method"] in ("walk-8", "jump-walk") else 0
                self.assertEqual(int(row["residual"]), int(row["records"])-8*c)
        self.assertEqual(len(rows), 550)
        self.assertEqual(sum(int(r["target_count"]) for r in rows), 37656)

    def test_jump_damage(self):
        for key in ("rem3", "jump0", "jump2", "insns", "bcc", "checksum"):
            data = StringIO()
            out = csv.DictWriter(data, fieldnames=er.HEADER, lineterminator="\n")
            out.writeheader()
            with (er.DEFAULT/"unified.csv").open() as f:
                for r in csv.DictReader(f):
                    if r["case"] == "countedge-115" and r["method"] == "jump-walk":
                        r[key] = int(r[key])+1
                    out.writerow(r)
            with self.assertRaises(ValueError):
                er.read(StringIO(data.getvalue()))


if __name__ == "__main__":
    unittest.main()
