"""Exact integer feature matrices. Attribution and transformations in experiments/2026-12-25-mixbag.md."""
import argparse
from array import array
from hashlib import sha256
from io import BytesIO
from pathlib import Path
from random import Random
import subprocess
from zipfile import ZipFile

if __package__:
    from . import product_cases as pc
else:
    import product_cases as pc


ROOT = Path(__file__).resolve().parents[2]/"build"
PUBLIC = "https://archive.ics.uci.edu/static/public/"
LINKS = {
    "pendigits": ("81/pen+based+recognition+of+handwritten+digits.zip",
                  "1e02bea023613c2b11c9492f6f34caf975420455934f3527d270cee9a1f03b64"),
    "semeion": ("178/semeion+handwritten+digit.zip",
                "6fb091394714cddda5751d4e1c2781ab094e7cf15de07917fb40e581f19efc75"),
}
OPTICAL = "6ebb3d2fee246a4e99363262ddf8a00a3c41bee6014c373ed9d9216ba7f651b8"
SHAPES = {"optdigits": (1797, 64, 16), "pendigits": (3498, 16, 100), "semeion": (1593, 256, 1)}


def raw(name, download):
    if name == "optdigits":
        data = (ROOT/"optdigits.tes").read_bytes()
        if sha256(data).hexdigest() != OPTICAL:
            raise ValueError("run sh tools/optdigits.sh")
        return data
    path = ROOT/"rightmost-inputs"/(name+".zip")
    url, checksum = LINKS[name]
    if path.is_file():
        data = path.read_bytes()
    elif download:
        data = subprocess.check_output(["curl", "--fail", "--silent", "--show-error", "--location",
                                        "--proto", "=https", "--max-time", "60", "--max-filesize",
                                        "5000000", PUBLIC+url])
    else:
        raise FileNotFoundError("run python3 tools/armprobe/digit_sources.py --download")
    if sha256(data).hexdigest() != checksum:
        raise ValueError("wrong UCI archive "+name)
    if download and not path.exists():
        path.parent.mkdir(parents=True, exist_ok=True)
        with path.open("xb") as f:
            f.write(data)
    with ZipFile(BytesIO(data)) as archive:
        return archive.read("pendigits.tes" if name == "pendigits" else "semeion.data")


def features(name, download):
    m, k, top = SHAPES[name]
    lines = raw(name, download).splitlines()
    if len(lines) != m:
        raise ValueError("wrong height")
    a = array("b")
    for line in lines:
        if name == "semeion":
            fields = line.split()
            if len(fields) != k+10 or sum(map(int, fields[k:])) != 1:
                raise ValueError("bad label")
            values = [{b"0.0000": 0, b"1.0000": 1}[v] for v in fields[:k]]
        else:
            values = list(map(int, line.split(b",")))
            if len(values) != k+1 or not 0 <= values.pop() <= 9:
                raise ValueError("bad record")
        if min(values) < 0 or max(values) > top:
            raise ValueError("bad feature")
        a.extend(values)
    return a


def problems(download=False):
    for name, (m, k, _) in SHAPES.items():
        a = features(name, download)
        b = array("b", Random(421133+m).randbytes(4*k))
        yield pc.Problem("uci-"+name, m, k, 4, a, b)
        width = (m+3) & ~3
        at = array("b", [0])*(width*k)
        for j in range(k):
            at[j*width:j*width+m] = a[j::k]
        bt = array("b", Random(891073+m).randbytes(4*m))
        bt.extend([0]*(4*(width-m)))
        yield pc.Problem("uci-"+name+"-t", k, width, 4, at, bt)


if __name__ == "__main__":
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--download", action="store_true")
    args = p.parse_args()
    for q in problems(args.download):
        print(q.case, q.m, q.k, len(q.a)-q.a.count(0))
