"""Binary and sign-only controls from four Harwell-Boeing problems."""
import argparse
from array import array
from decimal import Decimal
from hashlib import sha256
import io
from random import Random
import subprocess
import tarfile

if __package__:
    from . import right_corpus as hb
else:
    import right_corpus as hb

FILES = {
    "494_bus": (494, 1666, "9b2d33c6fe52ee5b4980da1a2d2b78201924a36714234757677fa5c829c483ca"),
    "1138_bus": (1138, 4054, "c746097ff48303b4eeb170cd010283c8eb3d8e8f212132cd91d22228c42c28c2"),
    "bcsstk13": (2003, 83883, "8a100114d7a05226b82fe5107018ebe021c4f3fe5dd600022d744d00dab3572b"),
    "bcsstk14": (1806, 63454, "c991b4801adde149520d18969cf57dc2ed4c1ded7b147f6631f6c9edb2ec84ba"),
}


def contents(name, download):
    path = hb.ROOT/(name+".tar.gz")
    if path.exists():
        data = path.read_bytes()
    elif download:
        data = subprocess.check_output(["curl", "--fail", "--silent", "--location", "--show-error",
                                        "--proto", "=https", "--max-time", "60", "--max-filesize",
                                        "2097152", hb.HB+path.name])
    else:
        raise FileNotFoundError("run python3 tools/armprobe/cut_sources.py --download")
    if sha256(data).hexdigest() != FILES[name][2]:
        raise ValueError("wrong archive "+name)
    if download and not path.exists():
        path.parent.mkdir(exist_ok=True, parents=True)
        with path.open("xb") as f:
            f.write(data)
    return data


def signed(name, download=False):
    m, expected, _ = FILES[name]
    k = (m+3) & ~3
    a = array("b", [0])*(m*k)
    with tarfile.open(fileobj=io.BytesIO(contents(name, download)), mode="r:gz") as archive:
        with archive.extractfile(f"{name}/{name}.mtx") as stream:
            if stream.readline().split() != b"%%MatrixMarket matrix coordinate real symmetric".split():
                raise ValueError("matrix type")
            lines = (s.split() for s in stream if not s.startswith(b"%"))
            height, width, count = map(int, next(lines))
            if (height, width) != (m, m):
                raise ValueError("matrix dimensions")
            for x, y, raw in lines:
                i, j, v = int(x)-1, int(y)-1, Decimal(raw.decode("ascii"))
                if not (0 <= j <= i < m and v.is_finite() and v and a[i*k+j] == 0):
                    raise ValueError("duplicate, zero, nonfinite or invalid coordinate")
                a[i*k+j] = a[j*k+i] = 1 if v > 0 else -1
                count -= 1
            if count or len(a)-a.count(0) != expected:
                raise ValueError("matrix count")
    b = array("b", Random(404310+m).randbytes(4*m))
    b.extend([0]*(4*(k-m)))
    return hb.pc.Problem(name.replace("_", "-")+"-sign", m, k, 4, a, b)


def problems(download=False):
    for name in FILES:
        p = signed(name, download)
        a = array("b", map(abs, p.a))
        yield hb.pc.Problem(p.case[:-4]+"binary", p.m, p.k, 4, a, p.b)
        yield p


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--download", action="store_true")
    for case in problems(parser.parse_args().download):
        print(case.case, case.m, case.k, len(case.a)-case.a.count(0), sha256(case.a).hexdigest())
