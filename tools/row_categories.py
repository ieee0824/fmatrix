"""Convert four pinned UCI archives into twelve disjoint sample groups.

The command-line --download flag is the only path that uses the network.
No labels or source rows are included in the tracked experiment reports.
"""
import argparse
from array import array
from dataclasses import dataclass
import hashlib
import io
from random import Random
import subprocess
import zipfile

from armprobe.product_cases import Problem, frame
from armprobe.report import require
from row_order import BUILD

SEED = 20261226


@dataclass(frozen=True)
class Dataset:
    name: str
    number: int
    archive: str
    member: str
    digest: str
    records: int
    features: int
    first_label: bool = False

    @property
    def url(self):
        return f"https://archive.ics.uci.edu/static/public/{self.number}/{self.archive}.zip"

    @property
    def path(self):
        return BUILD/f"uci-{self.name}.zip"

    def data(self, download=False):
        if download and not self.path.exists():
            blob = subprocess.run(["curl", "--fail", "--silent", "--show-error", "--location",
                                   "--proto", "=https", "--max-time", "55", "--max-filesize", "1500000",
                                   self.url], check=True, stdout=subprocess.PIPE).stdout
        else:
            if not self.path.exists():
                raise FileNotFoundError(f"{self.path} missing, run tools/row_categories.py --download")
            blob = self.path.read_bytes()
        require(hashlib.sha256(blob).hexdigest() == self.digest, self.name+": changed UCI archive")
        if download and not self.path.exists():
            self.path.parent.mkdir(exist_ok=True)
            self.path.write_bytes(blob)
        with zipfile.ZipFile(io.BytesIO(blob)) as z:
            rows = z.read(self.member)
        if self.member.endswith(".Z"):
            rows = subprocess.run(["gzip", "-dc"], input=rows, check=True, stdout=subprocess.PIPE).stdout
        parsed = [r.split(b",") for r in rows.splitlines() if r]
        require(len(parsed) == self.records and all(len(r) == self.features+1 for r in parsed),
                self.name+": invalid rows")
        return [r[1:] if self.first_label else r[:-1] for r in parsed]


DATA = (
    Dataset("tic", 101, "tic%2Btac%2Btoe%2Bendgame", "tic-tac-toe.data",
            "c615fcd01bc23ab99daa36bbc30d897d53f7d3e151257880cada888c5451a586", 958, 9),
    Dataset("mushroom", 73, "mushroom", "agaricus-lepiota.data",
            "face32f32647e0d939f6233f36dd30dd5d619ae9f3f9b8e10bea4ac7e1f60b1a", 8124, 22, True),
    Dataset("nursery", 76, "nursery", "nursery.data",
            "914780f5e3050895216cb91f9e4a1408f3c0813b5854d5a6d6c601c2882091dd", 12960, 8),
    Dataset("connect", 26, "connect%2B4", "connect-4.data.Z",
            "81cc51ce1556f1f927bf0d6f3f16f61e277bb8647c5a49426d272b792a30a205", 67557, 42),
)


def matrices(dataset):
    rows = dataset.data()
    start, features = 0, []
    for column in zip(*rows, strict=True):
        values = sorted(set(column))
        features.append({value: start+i for i, value in enumerate(values)})
        start += len(values)
    width = (start+3) & ~3
    b = array("b", Random(SEED+dataset.number).randbytes(4*width))
    draw = Random(SEED+dataset.number).sample(range(512, dataset.records), 384)
    groups = (list(range(512)), sorted(draw[:128]), sorted(draw[128:]))
    require(len(set().union(*groups)) == 896, "overlapping row samples")
    for group in groups:
        m = len(group)
        shuffled = group.copy()
        Random(SEED+1000*dataset.number+m).shuffle(shuffled)
        original = None
        for layout, indices in (("sorted", group), ("shuffle", shuffled)):
            name = f"{dataset.name}-{m}-{layout}"
            a = array("b", [0])*(width*m)
            for i, source in enumerate(indices):
                for f, v in zip(features, rows[source], strict=True):
                    a[i*width+f[v]] = 1
            require(a.count(1) == m*dataset.features, name+": categorical encoding")
            problem = Problem(name, m, width, 4, a, b)
            buf, inputs, answer = frame(problem)
            # Multiples of 128 rows have no answer padding.
            order = sorted(range(m), key=indices.__getitem__)
            outputs = buf[-16*m:]
            by_index = b"".join(outputs[16*i:16*(i+1)] for i in order)
            if original is None:
                original = by_index
            require(original == by_index, name+": permutation changed the product")
            meta = dict(suite="categorical", case=name, dataset=dataset.name, layout=layout, m=m, k=width,
                        features=dataset.features, nnz=m*dataset.features, inputs=inputs, answer=answer,
                        sorted_answer=hashlib.sha256(by_index).hexdigest())
            yield meta, problem, buf


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--download", action="store_true")
    args = parser.parse_args()
    for ds in DATA:
        if args.download:
            ds.data(download=True)
        samples = list(matrices(ds))
        print(ds.name, len(samples), "products,", samples[0][0]["k"], "columns,", ds.digest)
