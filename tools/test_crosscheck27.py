import unittest

from crosscheck27 import compare, sums


class FileAndResident(unittest.TestCase):
    def setUp(self):
        self.checks = {((512,)*3, "v"): dict(sha256="aaa", checksum="013", different="12")}
        self.signatures = {"aaa": ("013", "537")}
        self.files = [dict(m=512, k=512, n=512, format="v", case="normal", version=27,
                           output_sha256="aaa", checksum="537", round=i,
                           different_from_rounded_fp64=12, encoded_bytes=200,
                           device_us=100+i) for i in range(6)]
        self.ram = [dict(m="512", k="512", n="512", method="v", request_bytes="224",
                         round=str(i), device_us="200", reps="2") for i in range(6)]

    def test_distinct_checksums(self):
        self.assertEqual(sums(bytes.fromhex("0100000000000080")), ("8000001f", "01000193"))
        with self.assertRaises(ValueError):
            list(compare(self.ram, self.checks, self.files, {"aaa": ("537", "013")}))

    def test_crosscheck(self):
        self.assertEqual(list(compare(self.ram, self.checks, self.files, self.signatures, "aaa")),
                         [("normal", "v", 200, 262144, 100., 102.5, "2.5000", "aaa")])
        with self.assertRaises(ValueError):
            list(compare(self.ram, self.checks, self.files, self.signatures, "bbb"))
        self.ram[4]["request_bytes"] = "225"
        with self.assertRaises(ValueError):
            list(compare(self.ram, self.checks, self.files, self.signatures))

    def test_detect_change_even_late(self):
        for key, value in (("output_sha256","bbb"), ("version",26), ("round",3),
                           ("different_from_rounded_fp64",0), ("checksum","012")):
            files = self.files[:-1] + [dict(self.files[-1], **{key:value})]
            with self.subTest(key=key), self.assertRaises(ValueError):
                list(compare(self.ram, self.checks, files, self.signatures))


if __name__ == "__main__":
    unittest.main()
