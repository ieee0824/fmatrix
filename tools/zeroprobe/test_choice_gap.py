import unittest

from choice_gap import compare


class ChoiceGap(unittest.TestCase):
    def test_compare_common_only(self):
        choices={
            ("a",2,32):("public",("slow","fast"),("new","slow","fast")),
            ("b",2,32):("public",("slow",),("new","slow")),
            ("c",2,32):("synthetic",(),("new",)),
            ("d",2,32):("synthetic",(),()),
        }
        times={("a","slow"):11000000,("a","fast"):8000000,("a","new"):7000000,
               ("b","slow"):4000000,("b","new"):6000000}
        rows={r["kind"]:r for r in compare(choices,times)}
        r=rows["all"]
        self.assertEqual((r["both"],r["neither"],r["new_only"]),(2,1,1))
        self.assertEqual((r["chosen_old_ms"],r["chosen_all_ms"]),("15.000000","13.000000"))
        self.assertEqual((r["available_improvement_ms"],r["choice_improvement_ms"]),
                         ("1.000000","1.000000"))
        self.assertEqual((r["faster_5"],r["slower_5"],r["best_faster_5"]),(1,1,1))
        self.assertEqual(rows["synthetic"]["total_improvement_ms"],"")
        self.assertEqual(rows["public"]["both"],2)

    def test_choice_can_reverse_sign(self):
        choices={("a",4,32):("public",("a",),("b","new","a"))}
        times={("a","a"):8_000_000,("a","b"):10_000_000,("a","new"):6_000_000}
        r=next(compare(choices,times))
        self.assertEqual((r["available_improvement_ms"],r["choice_improvement_ms"]),
                         ("2.000000","-4.000000"))
        self.assertEqual(r["total_improvement_ms"],"-2.000000")


if __name__=="__main__":
    unittest.main()
