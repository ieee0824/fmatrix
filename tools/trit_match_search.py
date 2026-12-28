"""Optional one-thread search for matching and price witnesses. No solver trust on replay."""
from argparse import ArgumentParser
from collections import deque
import json
from math import ceil
from pathlib import Path

import highspy as hp
import numpy as np

from armprobe.report import require
from row_cuts import clusters, mincut_sets

EPS = 1e-7
SCALE = 1000000


def tree_cuts(n,network):
    # The extra vertex n is connected to each ordinary vertex by its
    # degree slack. Separate all odd fundamental cuts of a cut tree if
    # the inexpensive tests fail. The LP is small and the support sparse.
    adj = [[] for _ in range(n+1)]
    capacities = {}
    for (i,j),x in network.items():
        if x>EPS:
            adj[i].append(j)
            adj[j].append(i)
            capacities[i,j] = capacities[j,i] = x

    def split(s,t):
        cap = capacities.copy()
        while True:
            prev = {s:None}
            q = deque([s])
            while q and t not in prev:
                v = q.popleft()
                for u in adj[v]:
                    if u not in prev and cap[v,u]>EPS:
                        prev[u] = v
                        q.append(u)
            if t not in prev:
                return set(prev)
            v = t
            route = []
            while v!=s:
                route.append((prev[v],v))
                v = prev[v]
            change = min(cap[e] for e in route)
            for u,v in route:
                cap[u,v] -= change
                cap[v,u] += change

    parent = [n]*(n+1)
    for s in range(n):
        t = parent[s]
        side = split(s,t)
        for v in side:
            if v!=s and v!=n and parent[v]==t:
                parent[v] = s
        if t!=n and parent[t] in side:
            parent[s],parent[t] = parent[t],s
    children = [[] for _ in range(n+1)]
    for i in range(n):
        children[parent[i]].append(i)
    for i in range(n):
        nodes = [i]
        for v in nodes:
            nodes.extend(children[v])
        yield tuple(sorted(nodes))


def odd_candidates(n,support):
    # The degree and odd-set inequalities need only be sufficient to
    # produce a tight dual witness. No cut is assumed to be exhaustive.
    def violated(s):
        if len(s)<3 or len(s)%2==0:
            return False
        part = set(s)
        return sum(x for (a,b),x in support.items() if a in part and b in part)>len(s)//2+EPS
    quick = {s for s in clusters(n,support) if violated(s)}
    if quick:
        return sorted(quick)
    network = dict(support)
    degree = [0.]*n
    for (a,b),x in support.items():
        degree[a] += x
        degree[b] += x
    for i,d in enumerate(degree):
        network[i,n] = max(0.,1-d)
    rooted = {s for s in mincut_sets(n,network,1.) if violated(s)}
    return sorted(rooted or {s for s in tree_cuts(n,network) if violated(s)})


def witness(n,gains,penalty):
    keys = [e for e,w in gains.items() if 4*w>penalty]
    if not keys:
        return dict(pairs=[],vertex=[0]*n,odd=[],scale=1)
    h = hp.Highs()
    for name,value in (("output_flag",False),("threads",1),("random_seed",0),
                       ("presolve","off"),("solver","simplex"),("simplex_strategy",1)):
        h.setOptionValue(name,value)
    h.setMaximize()
    d = len(keys)
    cost = np.array([4*gains[e]-penalty for e in keys],float)
    ind = np.array(keys,np.int32).flatten()
    h.addRows(n,np.full(n,-hp.kHighsInf),np.ones(n),0,np.zeros(n,np.int32),[],[])
    h.addCols(d,cost,np.zeros(d),np.full(d,hp.kHighsInf),2*d,
              np.arange(0,2*d,2,dtype=np.int32),ind,np.ones(2*d))
    rows = {}
    for _ in range(500):
        h.run()
        require(h.getModelStatus()==hp.HighsModelStatus.kOptimal,"matching LP")
        sol = h.getSolution()
        support = {e:x for e,x in zip(keys,sol.col_value,strict=True) if x>EPS}
        if all(x>1-EPS for x in support.values()):
            dual = [max(0,ceil(x*SCALE)) for x in sol.row_dual]
            odd = [(list(s),dual[i]) for s,i in rows.items() if dual[i]]
            # Round upwards and repair tiny deficits. The verifier uses
            # only integer arithmetic, and rejects slack of a whole unit.
            vertex = dual[:n]
            slack = dict.fromkeys(keys,0)
            for s,p in odd:
                for i,a in enumerate(s):
                    for b in s[i+1:]:
                        if (a,b) in slack:
                            slack[a,b] += p
            for (a,b),u in slack.items():
                delta = SCALE*(4*gains[a,b]-penalty)-u-vertex[a]-vertex[b]
                if delta>0:
                    vertex[a] += delta
            return dict(pairs=[list(e) for e in support],vertex=vertex,odd=odd,scale=SCALE)
        extra = [s for s in odd_candidates(n,support) if s not in rows]
        require(extra,"fractional solution without a separating odd set")
        for s in extra:
            part = set(s)
            members = [k for k,(a,b) in enumerate(keys) if a in part and b in part]
            rows[s] = n+len(rows)
            h.addRow(-hp.kHighsInf,len(s)//2,len(members),np.array(members,np.int32),np.ones(len(members)))
    raise RuntimeError("matching cut budget")


def main(folder):
    from trit_match_cert import frames,validate,encode,verify_bound
    folder.mkdir(exist_ok=True,parents=True)
    for key,record in frames():
        name = folder/(key+".json")
        if name.exists():
            old = json.loads(name.read_text())
            require(old["graph"]==record,"saved graph")
            validate(old)
            continue
        job = dict(graph=record)
        gains = encode(record)[0]
        for p in (11,13):
            proof = witness(128,gains,p)
            verify_bound(gains,p,proof)
            job[str(p)] = proof
        score = validate(job)
        print(key,score["greedy"],score["optimal"],flush=True)
        with name.open("x") as f:
            json.dump(job,f,separators=(",",":"))
            f.write("\n")


if __name__=="__main__":
    cli = ArgumentParser(description=__doc__)
    cli.add_argument("destination",type=Path)
    main(cli.parse_args().destination)
