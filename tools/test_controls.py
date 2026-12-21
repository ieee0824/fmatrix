"""Offline checks of the long-run comparison against recorded board data."""
from contextlib import redirect_stdout
from io import StringIO
from pathlib import Path
import unittest

from controls import records, report


class Controls(unittest.TestCase):
    def setUp(self):
        def read(stem):
            return records(Path("results") / f"pi-v14-{stem}.csv")
        self.before, self.sweep, self.after = map(read, ("ref-before", "xl", "ref-after"))

    def check(self):
        buf = StringIO()
        with redirect_stdout(buf):
            report(self.before, self.sweep, self.after)
        return buf.getvalue()

    def test_complete(self):
        self.assertIn("trials=48 reversed_pairs=6", self.check())

    def test_order(self):
        a, b = self.sweep[4:6]
        a["method"], b["method"] = b["method"], a["method"]
        with self.assertRaisesRegex(ValueError, "order not reversed"):
            self.check()

    def test_reference(self):
        for row in self.after:
            row["crc"] = "efffffff"
        with self.assertRaisesRegex(ValueError, "reference mismatch"):
            self.check()

    def test_incomplete(self):
        del self.sweep[-4:]
        with self.assertRaisesRegex(ValueError, "incomplete sweep"):
            self.check()


if __name__ == "__main__":
    unittest.main()
