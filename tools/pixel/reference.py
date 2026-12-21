"""Build an instrumented copy of only the reviewed CPU reference in build/.

The sibling project can keep training. Its build system, tests, native code,
data loaders and CLI are not run. Only fixed, finished checkpoints are used.
"""
import argparse
from hashlib import sha256
from pathlib import Path
import os
import subprocess

ROOT = Path(__file__).resolve().parents[2]
HERE = ROOT / "tools/pixel"
OUT = ROOT / "build/_pixel"
FILES = {
    "train/model": "698ff1576d68310a232cfb49d99f74ec81168ee041bad9e7acc3a48c200da8c8",
    "train/ops": "023fe6e7ecdb698ac338ddaedf4f454aa7abc37f9918f768df9064443b71ce3c",
    "train/pixel": "c0c010a871e2a9bd690d6bf51cdc3eb07c3722501f7206840685367552cc15cc",
    "train/pixel_generate": "55d0279a2ceeebe2e0179e4e62c5a5c33390975e3bd72929ca1353c5424f8a49",
    "train/pixel_lora": "ec027ef8ca2be6248fb2c7e19aacddd72030ced6b922eb33b4c90c71272bb1e8",
    "prepare/model": "6c3b14e066b7683d3d95179f49690906d4c7b72252b9c0ae7ed6285e2a944028",
}
MODELS = {
    "dev": ("New-42", "13ee51f1c5983d45fe0a5d4d9f91100502c055e03e96b9a56d781ecd80de3854"),
    "check": ("Again-77", "81f529454a727fb1e14f93015492b3b654dd071e912266b1a212ca238fbb2adc"),
}
META = "60655c414d3e4ddce11aabce7c972d00d2eff0c59dbf04ec6aeff6a7a646335b"


def read(path, expected):
    b = path.read_bytes()
    if sha256(b).hexdigest() != expected:
        raise ValueError(f"{path.name} changed. Review source and pin a new revision before use")
    return b


def build(project, strict=False):
    def source(name):
        data = read(project / "internal" / (name + ".go"), FILES[name])
        return data.decode().replace("package train", "package main", 1)

    (OUT / "prepare").mkdir(parents=True, exist_ok=True)
    reader = source("prepare/model")
    reader = reader[reader.index("type layout struct"):reader.index("func appendFP(")]
    (OUT / "prepare/model.go").write_text('''package prepare
import ("encoding/binary"; "encoding/json"; "fmt"; "math"; "os"; "slices"; "strings")
''' + reader)
    model = source("train/model").split("func (m *model) forward(")[0]
    (OUT / "model.go").write_text(model.replace("github.com/ieee0824/pi-llm/internal/prepare",
                                               "fmatrix/build/_pixel/prepare"))
    src = source("train/pixel_generate")
    src = src[:src.index("func (d *pixelDecoder) generate(")] + src[src.index("func loadPixel("):src.index("func Pixel(")]
    for key in ("math/rand/v2", "path/filepath", "slices", "strings", "time"):
        src = src.replace('"' + key + '"', "")
    (OUT / "pixel_generate.go").write_text(src)
    (OUT / "pixel_lora.go").write_text(source("train/pixel_lora"))
    pixel = source("train/pixel")
    pixel = pixel.replace("return m.emb.part(z[0]*m.d, m.d)",
                          "if lookup != nil { return lookup(z[0]) }; return m.emb.part(z[0]*m.d, m.d)")
    (OUT / "pixel.go").write_text(pixel)
    ops = source("train/ops")
    if strict:
        # Match ARM1176's separate multiply/add roundings. Keep a separate
        # unmodified build for the comparison with native pi-llm semantics.
        for old, new in [
            ("v += x * b[i]", "v += float32(x * b[i])"),
            ("y[i] += v * k", "y[i] += float32(v * k)"),
            ("a.x[i]*c - a.x[i+1]*s", "float32(a.x[i]*c) - float32(a.x[i+1]*s)"),
            ("a.x[i]*s + a.x[i+1]*c", "float32(a.x[i]*s) + float32(a.x[i+1]*c)"),
        ]:
            if ops.count(old)!=1:
                raise ValueError("unexpected FP32 order")
            ops=ops.replace(old,new)
    anchor = "func (t *tape) linear(w, a vec) vec {"
    ops = ops.replace(anchor, anchor + """
    if project != nil { if b:=project(w,a); b.x != nil { return b } }""")
    anchor = "b := alloc(len(w.x) / d)"
    if ops.count(anchor) != 1:
        raise ValueError("could not instrument linear result")
    ops = ops.replace(anchor, anchor + "\n    if trackLinear != nil { trackLinear(w,a,b) }")
    anchor = "t.push(func() {\n\t\tfor j := range d / h {"
    if ops.count(anchor) != 1:
        raise ValueError("could not instrument attention")
    ops = ops.replace(anchor, "if attentionLog!=nil {attentionLog(q,cache,h,weights)}\n\t" + anchor)
    (OUT / "ops.go").write_text(ops)
    for src in sorted(HERE.glob("*.go.txt")):
        (OUT / src.stem).write_bytes(src.read_bytes())
    subprocess.run(["go", "build", "-buildvcs=false", "-o", OUT / "reference", "./build/_pixel"],
                   cwd=ROOT, check=True)


def main():
    ap = argparse.ArgumentParser(description=__doc__)
    ap.add_argument("--strict", action="store_true", help="disable FP32 contraction in dot, axpy and rotary products")
    ap.add_argument("--project", type=Path, default=ROOT.parent / "pi-llm")
    ap.add_argument("split", choices=MODELS)
    ap.add_argument("command", nargs="?", default="capture")
    ap.add_argument("args", nargs=argparse.REMAINDER)
    args = ap.parse_args()
    os.umask(0o077)
    project = args.project.resolve()
    name, digest = MODELS[args.split]
    path = project / "build/more-prose" / name
    read(path.with_suffix(".json"), META)
    read(path.with_suffix(".safetensors"), digest)
    build(project,args.strict)
    subprocess.run([OUT / "reference", args.command, args.split, path, *args.args],
                   check=True, cwd=ROOT)


if __name__ == "__main__":
    main()
