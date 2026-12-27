"""Build-only controls. Both encoders must match every byte in the original plan."""
from armprobe.report import require
import row_recut

ROOT = row_recut.ROOT/"compact"
ORIGINAL = ("unit-many", "unit-two", "many", "low3", "pair2", "pair3")
NAMES = ORIGINAL+tuple("bits-"+label for label in ORIGINAL)
archive = row_recut.archive


def cap(label, row):
    return row_recut.cap(label.removeprefix("setup-").removeprefix("bits-"), row)


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-bits-"+label, "setup-"+label) for label in ORIGINAL]

    @staticmethod
    def check_plans(refs, actual):
        require(refs.keys() == actual.keys() and len(actual) == 60, "compact plan roster")
        for name, r in refs.items():
            sizes = row_recut.costs(r)
            expected = {"setup-"+label: sizes[label.removeprefix("bits-")] for label in NAMES}
            require(actual[name] == expected, f"{name}: {actual[name]} != {expected}")
