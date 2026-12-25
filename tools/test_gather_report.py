import csv
from io import StringIO
import unittest

from armprobe import gather_report as gr


class GatherTest(unittest.TestCase):
    def test_rebuild(self):
        with (gr.DEFAULT/"unified.csv").open() as stream:
            files = gr.render(stream)
        for name, value in files.items():
            self.assertEqual(value, (gr.DEFAULT/name).read_text())

    def test_match(self):
        raw = (gr.DEFAULT/"unified.csv").read_text()
        for col in ("arena_B", "work_read_B", "retained_B", "checksum", "classes"):
            lines = raw.splitlines()
            j = gr.fr.HEADER.index(col)
            for i, line in enumerate(lines):
                if ",gather-words," in line and ",main-03-0384-00," in line:
                    fields = line.split(",")
                    fields[j] = str(int(fields[j])+1)
                    lines[i] = ",".join(fields)
            with self.assertRaises(ValueError):
                gr.render(StringIO("\n".join(lines)))

    def test_inputs(self):
        with (gr.DEFAULT/"summary.csv").open() as f:
            rows = list(csv.DictReader(f))
        self.assertEqual(sum(int(x["m"])*8 for x in rows), 961344)
        self.assertEqual(len(rows), 492)


if __name__ == "__main__":
    unittest.main()
