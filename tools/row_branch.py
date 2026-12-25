"""Search for checkable branch certificates on unresolved row-order problems."""
import argparse
import json
from pathlib import Path

import highspy as hp
import numpy as np

from armprobe.report import require
from row_search import Model, Problem
import row_certify as cert
import row_cuts as cuts


class Search:
    def __init__(self, data, record, limit, shortlist):
        self.data = data
        self.model = Model(data.n, data.arc, data.symmetric)
        self.h = self.model.h
        self.seq = record["seq"]
        self.goal = data.cost(self.seq)
        self.limit = limit
        self.shortlist = shortlist
        self.rows = {}
        self.visits = 0

    def fix(self, edge, state):
        # The sum of both directed columns is a single 0-or-1 edge variable.
        if edge not in self.rows:
            ind = self.model.columns[edge]
            self.rows[edge] = self.h.getNumRow()
            status = self.h.addRow(-hp.kHighsInf, hp.kHighsInf, len(ind),
                                   np.array(ind, np.int32), np.ones(len(ind)))
            require(status == hp.HighsStatus.kOk, "failed to add branch")
        a, b = (0., 1.) if state is None else (float(state), float(state))
        self.h.changeRowBounds(self.rows[edge], a, b)

    def choose(self, frac, bound):
        # Strong branching is just a search heuristic. The two child proofs
        # cover all possibilities regardless of any numerical estimate here.
        best, target = -1., None
        for edge in sorted(frac, key=lambda e: abs(.5-frac[e]))[:self.shortlist]:
            scores = []
            for state in (0, 1):
                self.fix(edge, state)
                self.h.run()
                val = self.goal
                if self.h.getModelStatus() == hp.HighsModelStatus.kOptimal:
                    val = self.data.total - self.h.getObjectiveValue()
                scores.append(min(self.goal-self.data.unit+.01, val))
            self.fix(edge, None)
            score = (max(0., scores[0]-bound)+.005)*(max(0., scores[1]-bound)+.005)
            if score > best:
                best, target = score, edge
            if min(scores) > self.goal-self.data.unit+1e-5:
                break
        require(target is not None, "no fractional edge to branch on")
        return target

    def visit(self, forced=(), banned=()):
        self.visits += 1
        require(self.visits <= self.limit, "branch limit reached")
        data = self.data
        sol = self.model.relax()
        bound = data.total - self.h.getObjectiveValue()
        weights = cuts.pairs(sol.col_value, self.model.arcs)
        frac = {e: v for e, v in weights.items() if cuts.EPS < v < 1-cuts.EPS}
        if not frac:
            seq = self.model.order(sol)
            value = data.cost(seq)
            if value < self.goal:
                self.goal, self.seq = value, seq
        if bound > self.goal-data.unit+1e-5 or not frac:
            proof = self.model.proof(sol)
            value = cert.lower_bound(data.d, data.pairs, proof["price"], proof["odd"], forced, banned)
            if cert.round_up(value, data.total, data.unit) >= self.goal:
                return proof
        edge = self.choose(frac, bound)
        self.fix(edge, 0)
        left = self.visit(forced, banned+(edge,))
        self.fix(edge, 1)
        right = self.visit(forced+(edge,), banned)
        self.fix(edge, None)
        return [list(edge), left, right]


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cert.ROOT/"build"/"row-proofs")
    p.add_argument("--limit", type=int, default=500)
    p.add_argument("names", nargs="*")
    args = p.parse_args()
    for r, rows, _, _ in cert.cases():
        name = r["case"]
        path = args.dir/(name+".json")
        if not path.exists() or args.names and name not in args.names:
            continue
        record = json.loads(path.read_text())
        require(record["case"] == name and record["inputs"] == r["inputs"], "wrong input")
        data = Problem(name, r["inputs"], rows)
        base = data.bound(record)
        if base == data.cost(record["seq"]):
            continue
        search = Search(data, record, args.limit, 6 if data.symmetric else 16)
        proof = search.visit()
        record["seq"] = search.seq
        if base < search.goal:
            value, leaves, depth = cert.branch_bound(data.d, data.pairs, proof)
            require(cert.round_up(value, data.total, data.unit) == search.goal, "incomplete tree")
            record["branches"] = proof
        else:
            require(base == search.goal, "invalid bound")
            leaves, depth = 0, 0
            record.pop("branches", None)
        print(name, search.goal, "leaves", leaves, "depth", depth, flush=True)
        path.write_text(json.dumps(record, separators=(",", ":"))+"\n")


if __name__ == "__main__":
    main()
