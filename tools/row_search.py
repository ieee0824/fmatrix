"""Optional off-line search. Only integer proofs and actual schedules leave this tool."""
import argparse
import csv
import json
from pathlib import Path
import time

import highspy as hp
import numpy as np

import row_certify as cert
import row_cuts as cuts
from armprobe.report import require


class Model:
    def __init__(self, n, arcs, symmetric, integer=False):
        self.n = n
        self.arcs = arcs
        self.symmetric = symmetric
        self.rows = n if symmetric else 2*n
        self.active = {}
        self.inside = [[] for _ in range(n)]
        self.columns = {}
        for k, (u, v, _) in enumerate(arcs):
            self.inside[u].append((v, k))
            self.columns.setdefault((min(u, v), max(u, v)), []).append(k)
        self.h = h = hp.Highs()
        h.setOptionValue("output_flag", False)
        h.setOptionValue("threads", 1)
        h.setOptionValue("random_seed", 0)
        if integer:
            h.setOptionValue("mip_rel_gap", 0.)
        else:
            h.setOptionValue("presolve", "off")
            h.setOptionValue("solver", "simplex")
            h.setOptionValue("simplex_strategy", 1)
        h.setMaximize()
        d = len(arcs)
        ind = np.array([(a, b if symmetric else b+n) for a, b, _ in arcs], np.int32).flatten()
        cost = np.array([w for _, _, w in arcs], float)
        h.addRows(self.rows, np.full(self.rows, -hp.kHighsInf),
                  np.full(self.rows, 2 if symmetric else 1), 0, np.zeros(self.rows, np.int32), [], [])
        h.addCols(d, cost, np.zeros(d), np.full(d, 1 if integer else hp.kHighsInf),
                  2*d, 2*np.arange(d, dtype=np.int32), ind, np.ones(2*d))
        if integer:
            h.changeColsIntegrality(d, np.arange(d, dtype=np.int32), np.ones(d, np.uint8))

    def add(self, rows):
        for nodes, odd in sorted(set(rows)-self.active.keys()):
            labels = set(nodes)
            indices = [i for u in nodes for v, i in self.inside[u] if v in labels]
            for key in odd:
                indices.extend(self.columns.get(key, ()))
            rhs = len(nodes) + (len(odd)//2 if odd else -1)
            self.active[nodes, odd] = self.h.getNumRow()
            status = self.h.addRow(-hp.kHighsInf, rhs, len(indices),
                                   np.asarray(indices, np.int32), np.ones(len(indices)))
            require(status == hp.HighsStatus.kOk, "cut rejected")

    def proof(self, sol):
        dual = [max(0, round(v * cert.SCALE)) for v in sol.row_dual]
        odd = [(s, crossing, dual[i]) for (s, crossing), i in self.active.items() if crossing and dual[i]]
        return dict(price=dual[:self.n], odd=odd)

    def relax(self):
        for _ in range(500):
            self.h.run()
            require(self.h.getModelStatus() == hp.HighsModelStatus.kOptimal, "LP failed")
            sol = self.h.getSolution()
            weights = cuts.pairs(sol.col_value, self.arcs)
            add = {(s, ()) for s in cuts.quick(self.n, weights)} - self.active.keys()
            if not add:
                add = {(s, ()) for s in cuts.fractional(self.n, weights)} - self.active.keys()
                add.update(set(cuts.blossoms(self.n, weights))-self.active.keys())
            if not add:
                return sol
            self.add(add)
        raise RuntimeError("too many rounds of cuts")

    def order(self, sol):
        # With a fractional solution, take only the integral paths and cycles.
        # The final schedule is always rescored on the full, original problem.
        adj = [[] for _ in range(self.n)]
        head = [True]*self.n
        for val, (u, v, _) in zip(sol.col_value, self.arcs, strict=True):
            if val >= 1-cuts.EPS:
                adj[u].append(v)
                head[v] = False
                if self.symmetric:
                    adj[v].append(u)
        if self.symmetric:
            head = [len(v) <= 1 for v in adj]
        seen = set()
        seq = []
        for u in sorted(range(self.n), key=lambda v: not head[v]):
            while u not in seen:
                seen.add(u)
                seq.append(u)
                u = next((v for v in adj[u] if v not in seen), u)
        return seq


class Problem:
    def __init__(self, name, inputs, rows, discount=0, multiplier=1):
        self.name = name
        self.inputs = inputs
        self.groups = cert.index(rows)
        self.d = [multiplier*len(r)-discount for r in self.groups]
        self.total = sum(self.d)
        self.pairs = [(u, v, multiplier*d) for u, v, d in cert.edges(self.groups)
                      if self.d[v] > multiplier*d]
        self.unit = cert.lattice(self.d, self.pairs)
        self.n = len(self.d)
        self.symmetric = min(self.d) == max(self.d)
        self.arc = []
        self.gain = {}
        for u, v, d in self.pairs:
            for a, b in ((u, v), (v, u)):
                if self.d[b] > d:
                    self.gain[a, b] = self.d[b]-d
                    if not self.symmetric or a < b:
                        self.arc.append((a, b, self.d[b]-d))

    def bound(self, proof):
        value = cert.lower_bound(self.d, self.pairs, proof["price"], proof.get("odd", ()))
        return cert.round_up(value, self.total, self.unit)

    def cost(self, seq):
        require(sorted(seq) == list(range(self.n)), "lost a row")
        return self.total - sum(self.gain.get((i, j), 0) for i, j in zip(seq, seq[1:]))


def run(data, folder, timeout):
    start = time.monotonic()
    path = folder/(data.name+".json")
    model = Model(data.n, data.arc, data.symmetric)
    sol = model.relax()
    proof = model.proof(sol)
    low = data.bound(proof)
    lp = data.total - model.h.getObjectiveValue()
    seq = model.order(sol)
    if path.exists():
        saved = json.loads(path.read_text())
        require(saved["inputs"] == data.inputs and saved["case"] == data.name, "wrong cached witness")
        if data.bound(saved) > low:
            low = data.bound(saved)
            proof = dict(price=saved["price"], odd=saved.get("odd", []))
        if data.cost(saved["seq"]) < data.cost(seq):
            seq = saved["seq"]
    upper = data.cost(seq)

    def store():
        require(low <= upper, "certificate error")
        record = dict(case=data.name, inputs=data.inputs, seq=seq, **proof)
        path.write_text(json.dumps(record, separators=(",", ":"))+"\n")

    def log(*args):
        print(data.name, *args, low, upper, "seconds", round(time.monotonic()-start, 2), flush=True)

    store()
    log("relaxed", round(lp, 5), "constraints", len(model.active), "odd", len(proof["odd"]))
    if low == upper or not timeout:
        return
    active = set(model.active)
    for gap in (0.001, data.unit+.001, 2*data.unit+.001, 10.001):
        # Reduced costs only guide the search for feasible schedules. They never
        # justify deleting an edge in the independent lower-bound verifier.
        subset = [e for e, price in zip(data.arc, sol.col_dual, strict=True) if price >= -gap]
        mip = Model(data.n, subset, data.symmetric, integer=True)
        if not data.symmetric:
            active.update(((u, v), ()) for (u, v), cols in mip.columns.items() if len(cols) == 2)
        mip.add(active)
        end = time.monotonic() + timeout
        for i in range(80):
            remain = end - time.monotonic()
            if remain < .05:
                break
            mip.h.setOptionValue("time_limit", remain)
            mip.h.run()
            result = mip.h.getSolution()
            if not result.value_valid:
                break
            order = mip.order(result)
            cost = data.cost(order)
            if cost < upper:
                upper, seq = cost, order
                store()
                if upper == low:
                    log("exact", gap, i)
                    return
            weights = cuts.pairs(result.col_value, subset)
            todo = {(s, ()) for s in cuts.quick(data.n, weights)} - active
            if not todo:
                break
            mip.add(todo)
            active.update(todo)
        log("mip", gap, "arcs", len(subset))


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cert.ROOT/"build"/"row-proofs")
    p.add_argument("--seconds", type=float, default=10., help="MIP time per reduced-cost level")
    p.add_argument("--simple", action="store_true", help="only nonempty graphs already solved in Go")
    p.add_argument("names", nargs="*")
    args = p.parse_args()
    args.dir.mkdir(exist_ok=True, parents=True)
    with (cert.REPORT/"plans.csv").open() as f:
        pending = {r["case"] for r in csv.DictReader(f) if int(r["edges"]) and
                   (not args.simple or r["lower"] == r["free"])}
    if args.names:
        require(set(args.names) <= pending, "unrecognized unresolved problem")
        pending = set(args.names)
    for r, rows, _, _ in cert.cases():
        if r["case"] in pending:
            run(Problem(r["case"], r["inputs"], rows), args.dir, args.seconds)


if __name__ == "__main__":
    main()
