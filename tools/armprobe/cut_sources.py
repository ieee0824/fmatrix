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


OFFERS = {
    "662_bus": (662, 2474, "2b2874313dcbf2bd7d37e5ccd0f47bcebaa9cac84d15d9129b71d831c06516e1"),
    "nos5": (468, 5172, "dd67e906b0392cfbbe5a01a1f1a569c50875cbf88249a31721fb87519666a342"),
    "nos7": (729, 4617, "c5d8d99bf4b54ee45e2f45d78530e3787f2e9670c000a68ad986a3b923e9e5ae"),
    "bcsstk11": (1473, 34241, "a07b1e4eef8bab0632f5ce9630883d05c8677971e11bfa8951d8be92862d0f7d"),
    "bcsstm11": (1473, 1473, "ca5e8e0fa0120713a055e57b4c80d9432e06cf6b0e42fada115444444deffb03"),
}


def contents(name, download, files=FILES):
    path = hb.ROOT/(name+".tar.gz")
    if path.exists():
        data = path.read_bytes()
    elif download:
        data = subprocess.check_output(["curl", "--fail", "--silent", "--location", "--show-error",
                                        "--proto", "=https", "--max-time", "60", "--max-filesize",
                                        "2097152", hb.HB+path.name])
    else:
        suffix = " --offers" if files is OFFERS else ""
        raise FileNotFoundError("run python3 tools/armprobe/cut_sources.py --download"+suffix)
    if sha256(data).hexdigest() != files[name][2]:
        raise ValueError("wrong archive "+name)
    if download and not path.exists():
        path.parent.mkdir(exist_ok=True, parents=True)
        with path.open("xb") as f:
            f.write(data)
    return data


def signed(name, download=False, files=FILES):
    m, expected, _ = files[name]
    k = (m+3) & ~3
    a = array("b", [0])*(m*k)
    with tarfile.open(fileobj=io.BytesIO(contents(name, download, files)), mode="r:gz") as archive:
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


def problems(download=False, files=FILES):
    for name in files:
        p = signed(name, download, files)
        a = array("b", map(abs, p.a))
        yield hb.pc.Problem(p.case[:-4]+"binary", p.m, p.k, 4, a, p.b)
        yield p


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--download", action="store_true")
    parser.add_argument("--offers", action="store_true")
    args = parser.parse_args()
    for case in problems(args.download, OFFERS if args.offers else FILES):
        print(case.case, case.m, case.k, len(case.a)-case.a.count(0), sha256(case.a).hexdigest())
