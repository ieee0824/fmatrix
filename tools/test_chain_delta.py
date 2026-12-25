import unittest

from armprobe import chain_delta as cd


class Delta(unittest.TestCase):
    def test_replay(self):
        for path, text in cd.render().items():
            self.assertEqual(text, (cd.ROOT/path).read_text())

    def test_mutations(self):
        cases = cd.read("chain-runs", cd.ci.TOTALS)
        step = cd.read("chain-stream", cd.ci.TOTALS)
        for key, method, field in (
                (("chain", "main-08-0384-00"), "dense", "inputs"),
                (("chain", "main-08-0384-00"), "shared-two", "answer"),
                (("chain", "main-08-0384-00"), "local-chain", "extra"),
                (("shuffle", "main-08-0384-00-shuffle"), "local-chain", "read_B"),
                (("edgechain", "edgechain-16401"), "local-chain", "fresh_insns")):
            bad = step[key][method] | {field: 1 << 48}
            with self.assertRaises(ValueError):
                cd.compare(cases, step | {key: step[key] | {method: bad}}, segmented=True)
