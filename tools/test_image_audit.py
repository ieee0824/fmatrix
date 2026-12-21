"""Re-audit the archived products and reject specific changes to their logs."""
from contextlib import redirect_stderr
from io import StringIO
from pathlib import Path
import unittest
from unittest.mock import patch

from controls import records
from image_audit import audit


class ImageAudit(unittest.TestCase):
    def check(self):
        with redirect_stderr(StringIO()):
            return list(audit(Path("results"), "pi-v23"))

    def test_complete(self):
        self.assertEqual(len(self.check()), 10)

    def test_mismatched_input(self):
        def changed(path):
            data = records(path)
            if path.name == "pi-v23-tiles.csv":
                for row in data:
                    if row["method"] == "pair8-full":
                        row["crc"] = "cafe8899"
            return data
        with patch("image_audit.records", changed):
            with self.assertRaisesRegex(ValueError, "mismatched bytes"):
                self.check()

    def test_incorrect_model(self):
        def changed(path):
            data = records(path)
            if path.name == "image-work.csv":
                data[0]["pair_bytes"] = 1
            return data
        with patch("image_audit.records", changed):
            with self.assertRaisesRegex(ValueError, "model size mismatch"):
                self.check()


if __name__ == "__main__":
    unittest.main()
