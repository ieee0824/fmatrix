"""Fetch seven fixed public BF16 slices. Never import or execute model code."""
from hashlib import sha256
import json
from pathlib import Path
import subprocess
import tempfile

ROOT = Path(__file__).resolve().parents[1]
OUTPUT = ROOT/"build"/"weight-samples"
URL = ("https://huggingface.co/sbintuitions/sarashina2.2-0.5b-instruct-v0.1/"
       "resolve/e4b9aacc3f644893d0179847946ef6c58d868f29/model-00001-of-00001.safetensors")
SIZE = 1586121792
HEAD = 25152
HEADER_SHA256 = "5bb0b10d9f7302a4cb3cca003637ec1b91d1c456afed66e7c057ab01a137824d"


def read_range(start, length):
    if start < 0 or length <= 0 or start+length > SIZE or length > 384*4480*2:
        raise ValueError("invalid range")
    end = start+length-1
    with tempfile.NamedTemporaryFile(dir=OUTPUT) as f:
        command = ["curl", "-q", "-fsSL", "--proto", "=https", "--max-time", "90",
                   "--retry", "2", "--max-filesize", str(length), "--range", f"{start}-{end}",
                   "-o", f.name, "-w", "%{http_code} %header{content-range}", URL]
        status = subprocess.run(command, check=True, text=True, stdout=subprocess.PIPE).stdout
        if status.strip().lower() != f"206 bytes {start}-{end}/{SIZE}":
            raise ValueError("server did not return exactly the requested byte range")
        data = f.read()
    if len(data) != length:
        raise ValueError("incomplete slice")
    return data


def selection(header):
    if len(header) != HEAD or sha256(header).hexdigest() != HEADER_SHA256:
        raise ValueError("unexpected safetensors header")
    if int.from_bytes(header[:8], "little") != HEAD-8:
        raise ValueError("unexpected header length")
    entries = json.loads(header[8:])
    want = [("head", "lm_head.weight", 102400, 1280)]
    for i in (0, 11, 23):
        want += [(f"q{i}", f"model.layers.{i}.self_attn.q_proj.weight", 1280, 1280),
                 (f"down{i}", f"model.layers.{i}.mlp.down_proj.weight", 1280, 4480)]
    for name, key, rows, columns in want:
        v = entries[key]
        start, end = v["data_offsets"]
        if (v["dtype"] != "BF16" or v["shape"] != [rows, columns]
                or end-start != 2*rows*columns):
            raise ValueError("unexpected tensor shape or type")
        yield name, key, columns, HEAD+start, 2*384*columns


def main():
    OUTPUT.mkdir(parents=True, exist_ok=True)
    manifest = json.loads((ROOT/"internal"/"fixture"/"weight_samples.json").read_text())
    if set(manifest) != {"head", "q0", "q11", "q23", "down0", "down11", "down23"}:
        raise ValueError("unexpected sample labels")
    if all((OUTPUT/(name+".bf16")).exists() for name in manifest):
        for name, v in manifest.items():
            if sha256((OUTPUT/(name+".bf16")).read_bytes()).hexdigest() != v["sha256"]:
                raise ValueError("existing bytes differ for "+name)
        print("All seven pinned BF16 samples are already present.")
        return
    for name, key, columns, start, length in selection(read_range(0, HEAD)):
        part = manifest[name]
        if (key, columns, start, length) != (part["tensor"], part["columns"],
                                             part["offset"], part["bytes"]):
            raise ValueError("manifest differs from pinned header")
        dest = OUTPUT/(name+".bf16")
        payload = dest.read_bytes() if dest.exists() else read_range(start, length)
        if sha256(payload).hexdigest() != part["sha256"]:
            raise ValueError("unexpected slice hash for "+name)
        if not dest.exists():
            with dest.open("xb") as f:
                f.write(payload)
        print(name, length, "bytes verified")


if __name__ == "__main__":
    main()
