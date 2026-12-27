"""Build-only controls. Both encoders must match every byte in the original plan."""
from armprobe.report import require
import row_recut

ROOT = row_recut.ROOT/"compact"
ORIGINAL = ("unit-many", "unit-two", "many", "low3", "pair2", "pair3")
NAMES = ORIGINAL+tuple("bits-"+label for label in ORIGINAL)
LIST_NAMES = NAMES+tuple("list-"+label for label in ORIGINAL)
archive = row_recut.archive


def underlying(label):
    return label.removeprefix("setup-").removeprefix("bits-").removeprefix("list-")


def cap(label, row):
    return row_recut.cap(underlying(label), row)


class Pack:
    NAMES = tuple("setup-"+label for label in NAMES)
    PAIRS = [("setup-bits-"+label, "setup-"+label) for label in ORIGINAL]

    @classmethod
    def check_plans(cls, refs, actual):
        require(refs.keys() == actual.keys() and len(actual) == 60, "compact plan roster")
        for name, r in refs.items():
            sizes = row_recut.costs(r)
            expected = {label: sizes[underlying(label)] for label in cls.NAMES}
            require(actual[name] == expected, f"{name}: {actual[name]} != {expected}")


class ListPack(Pack):
    NAMES = tuple("setup-"+label for label in LIST_NAMES)
    PAIRS = [("setup-list-"+label, "setup-"+prefix+label)
             for label in ORIGINAL for prefix in ("", "bits-")]
