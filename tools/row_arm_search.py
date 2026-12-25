"""Find certificates for the A32 objective. Optional highspy, never used by the verifier."""
import argparse
import json
from pathlib import Path

from armprobe.report import require
import row_certify as cert
import row_search as rs
from row_branch import Search


def prove(data, ref, path, limit):
    # Warm start with the separately certified reference optimum. If only its
    # price is suboptimal, look for another order without discarding this one.
    baseline = dict(case=data.name, inputs=data.inputs, price=[0]*data.n, seq=ref["seq"])
    if path.exists():
        prior = json.loads(path.read_text())
        require((prior["case"], prior["inputs"]) == (data.name, data.inputs), "stale record")
        if data.cost(prior["seq"]) < data.cost(baseline["seq"]):
            baseline["seq"] = prior["seq"]
    path.write_text(json.dumps(baseline, separators=(",", ":"))+"\n")
    rs.run(data, path.parent, 0.)
    record = json.loads(path.read_text())
    value = data.bound(record)
    if data.cost(record["seq"]) > value:
        search = Search(data, record, limit, 6 if data.symmetric else 16)
        proof = search.visit()
        record["seq"] = search.seq
        if value < search.goal:
            branch, leaves, depth = cert.branch_bound(data.d, data.pairs, proof)
            value = cert.round_up(branch, data.total, data.unit)
            record["branches"] = proof
            print(data.name, "leaves", leaves, "depth", depth, flush=True)
    require(value == data.cost(record["seq"]), "proof incomplete")
    path.write_text(json.dumps(record, separators=(",", ":"))+"\n")
    print(data.name, "exact", value, "from ref", data.cost(ref["seq"]), flush=True)


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cert.ROOT/"build"/"row-arm")
    p.add_argument("--limit", type=int, default=500)
    p.add_argument("names", nargs="*")
    args = p.parse_args()
    folder = args.dir/"certificates"
    folder.mkdir(exist_ok=True, parents=True)
    for r, rows, _, _ in cert.cases():
        name = r["case"]
        if args.names and name not in args.names:
            continue
        if max(map(len, rows)) > 257:
            continue
        data = rs.Problem(name, r["inputs"], rows, discount=1)
        if not data.pairs:
            continue
        ref = json.loads((cert.PROOFS/(name+".json")).read_text())
        require(ref["inputs"] == r["inputs"], "wrong reference input")
        prove(data, ref, folder/(name+".json"), args.limit)


if __name__ == "__main__":
    main()
