import struct
import unittest

from armprobe import columns


class PublicCases(unittest.TestCase):
    def test_disjoint_rows_and_transpose(self):
        rows = [(0, 255, 127), (21, 40, 128), (50, 60, 70), (255, 240, 128)]
        for w, want in [(1, [0, -1, 0]), (2, [0, -2, -1]), (4, [0, -8, -4])]:
            a, x = columns.public_pair(rows, "mnist", w, 1, 3, 2)
            self.assertEqual(a, want)
            self.assertEqual(x, [-78, 127, -68, 112, -58, 0])
        with self.assertRaises(ValueError):
            columns.public_pair(rows, "mnist", 4, 3, 3, 2)
        a, x = columns.public_pair([(1, -1), (0, 0), (-1, 1)], "chess", 2, 1, 2, 2)
        self.assertEqual(a, [1, -1])
        self.assertEqual(x, [0, -1, 0, 1])

    def test_guest_payload(self):
        case = columns.Case(4, 3, 7, 4, "edges")
        data = case.encode(["U", "d"])
        self.assertEqual(struct.unpack_from("<6I", data), (len(data), 3, 7, 4, 4, 2))
        self.assertEqual(struct.unpack_from("<4i", data, len(data)-48), (7168, -7112, 56, 0))

    def test_suite(self):
        cases = columns.suites("public")
        self.assertEqual(len({c.name for c in cases}), 18)
        for c in cases:
            self.assertLessEqual(len(c.methods(None)), 32)
            self.assertEqual("V" in c.methods(None), c.n == 1)


if __name__ == "__main__":
    unittest.main()
