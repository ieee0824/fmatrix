"""Audit paired timings from the single-thread PMM1 register and panel studies."""
import argparse
import csv
from datetime import datetime
from math import sqrt
from pathlib import Path
from statistics import median

import chain_native as cn
import single
from armprobe.report import require

COMPARISONS = (("renamed", "serial"), ("staged", "renamed"), ("paired", "staged"),
               ("ahead", "paired"), ("staged", "serial"), ("paired", "serial"),
               ("ahead", "serial"))


def references(mode):
    if mode=="base8":
        return (("base-8","index-12"),("base-8","split-12"),("base-8","frame-8"),
                ("split-12","index-12"),("frame-8","index-12"))
    if mode=="frames":
        return (("frame-4","index-12"),("frame-4","words-8"),("frame-8","index-12"),
                ("frame-8","words-8"),("frame-8","frame-4"),("index-12","words-8"))
    if mode=="octets":
        return (("index-12","index-16"),("words-8","words-4"),("index-16","words-8"),
                ("index-12","words-8"),("index-12","words-4"))
    if mode=="pairs":
        return (tuple(("local-pairs",ref) for ref in ("dense","csr","csr3","local-chain","zip-words8"))+
                tuple(("first-local-pairs","first-"+ref) for ref in cn.PANEL[:-1])+
                (("local-chain","dense"),("zip-words8","local-chain")))
    if mode=="cells":
        return tuple((a,b) for a in ("vote-one","vote-16","vote-4")
                     for b in ("zip-four","local-chain","dense","csr3","zip-words","zip-eight","zip-words8")) + (
            ("vote-4","vote-16"),("vote-4","vote-one"),("vote-16","vote-one"),
            ("zip-four","local-chain"),("zip-eight","zip-four"),("zip-words","zip-four"),
            ("zip-words8","zip-words"),("zip-words8","zip-eight"),("zip-words8","local-chain"),
            ("zip-words8","dense"),("zip-words8","csr3"),("zip-eight","local-chain"),
            ("zip-four","dense"),("zip-four","csr3"),("csr3","dense"))
    if mode == "zip":
        return (("zip-four","local-chain"),("zip-words","local-chain"),
                ("zip-four","zip-words"),("zip-eight","zip-four"),("zip-eight","local-chain"),
                ("zip-four","dense"),("zip-four","csr"),("zip-four","csr3"),
                ("zip-four","local-cover"),("csr3","csr"),("csr3","dense"),
                ("local-chain","dense"),("local-chain","csr3"),("local-cover","dense"))
    if mode == "confirm":
        return (("serial-chain","serial-two"),("local-chain","local-two"),
                ("local-chain","serial-chain"),("local-two","serial-two"),
                ("local-chain","dense"),("local-chain","csr"),("local-chain","sgemm"),
                ("cover-generic","local-chain"),("local-cover","cover-generic"),
                ("local-cover","local-chain"),("local-cover","local-two"),
                ("local-cover","dense"),("local-cover","csr"),("local-cover","sgemm"))
    if mode == "core":
        return COMPARISONS
    if mode == "issue":
        return COMPARISONS+(("stride","staged"),("paired","stride"),("scaled","paired"),
                            ("split","scaled"),("extract","split"),("scaled","serial"),
                            ("split","serial"),("extract","serial"))
    return ([("local-chain", x) for x in cn.methods(mode) if x != "local-chain"] +
            [("local-chain-bytes", "local-two-bytes"), ("local-two", "dense")])


def load(folder, mode):
    jobs = cn.schedule(mode)
    require((folder/"plan.csv").read_text() == cn.csv_text(jobs), "changed process schedule")
    known = cn.archive(mode)
    orders = cn.cell_reference() if mode=="cells" else None
    with (folder/"raw.csv").open() as stream:
        data = list(csv.DictReader(stream))
    group = single.collect(data)
    require(len(group) == len(jobs), "incomplete process set")
    blocksize = 2*cn.pairs(mode)*len(cn.methods(mode))
    require(len(data)==len(jobs)*blocksize, "wrong row count")
    verified = {}
    previous = None
    for i, job in enumerate(jobs):
        name, window, order = job["case"], job["window"], str(job["order_seed"])
        key = name, "", order, "", ""
        require(key in group, "missing invocation")
        block = group[key]
        require(len(block)==2*cn.pairs(mode) and set(block[0, 0]) == set(cn.methods(mode)), "incomplete methods")
        counts = set()
        for pos, r in enumerate(data[i*blocksize:(i+1)*blocksize]):
            method = r["method"]
            require((r["order_seed"],r["mode"],r["case"],int(r["window"]),r["goarch"]) ==
                    (order, mode, name, window, "arm64"), "wrong timing block")
            at, index = divmod(pos, len(cn.methods(mode)))
            require((int(r["pair"]),int(r["pass"]),int(r["position"])) ==
                    (*divmod(at, 2), index), "mistimed pass")
            stamp = datetime.fromisoformat(r["start"])
            require(previous is None or stamp > previous, "time order")
            previous = stamp
            template = {"sgemm":"dense","serial-chain":"local-chain","serial-two":"local-two",
                        "cover-generic":"local-cover","csr3":"csr"}.get(method,method)
            if mode=="pairs":
                template = template.removeprefix("first-")
            if method.startswith(("zip-","vote-")):
                template = "local-chain"
            base = known[name]["local-chain" if mode in ("core","issue") else template]
            require(all(r[k]==base[k] for k in ("m","k","n","inputs","answer")), "guest input identity")
            require(int(r["products"]) == (16 if mode=="rotate" else 1), "wrong product count")
            left = 4*int(base["m"])*int(base["k"]) if method=="sgemm" else int(base["retained_B"])
            if method == "csr3":
                left -= int(base["nnz"])
            work = -1 if method=="sgemm" else int(base["work_B"])//2
            if mode=="pairs":
                left,work,_ = cn.panel_reference(known[name],method)
            if mode in ("octets","frames","base8"):
                require(int(r["groups"])==int(base["groups8" if mode=="octets" else "groups"]),
                        "incorrect group count")
            if orders is not None:
                expected = 0
                if method in cn.CELLS[3:]:
                    cell = cn.cell_record(orders,name,method)
                    require(cell["inputs"]==base["inputs"] and cell["answer"]==base["answer"],
                            "cell trial identity")
                    expected = int(cell["groups"])
                    left = int(cell["retained_B"])
                require(int(r["groups"])==expected,"wrong per-format group count")
            require((int(r["left_B"]),int(r["work_B"]))==(left,work), "wrong plan or workspace")
            require(int(r["cpu_ns"]) > 0 and int(r["thread_ns"]) > 0 and
                    r["probe_reps"]==block[0,0][method]["probe_reps"], "CPU or probe missing")
            cap = int(r["cap"])
            allocating = mode=="first" or method.startswith("first-")
            require((allocating and cap>=int(r["reps"])) or
                    (not allocating and cap==0), "invalid allocation cap")
            counts.add(0 if orders is not None or mode in ("frames","base8") else int(r["groups"]))
        require(len(counts)==1, "different exception counts")
        count = counts.pop()
        if mode=="octets":
            require(count==int(base["groups8"]),"wrong octet count")
        elif mode in ("core","issue"):
            # Every row has at most three leftovers in one segment.
            require(0 <= int(known[name]["local-chain"]["records"])-4*count <= 3*int(base["m"]),
                    "impossible number of sparse groups")
        else:
            require(count==0, "unexpected group counter")
        verified.setdefault(name, []).append(block)
    require(set(verified)==set(known) and all(len(v)==cn.WINDOWS for v in verified.values()),
            "incomplete cases")
    return verified


def admissible(rows, percent, spread):
    for r in rows:
        wall = int(r["wall_ns"])
        for k in ("cpu_ns","thread_ns"):
            if 100*abs(int(r[k])-wall) > percent*wall:
                return False
    probes = [v for r in rows for v in single.probes(r)]
    return 100*max(probes) <= (100+spread)*min(probes)


def ns(r):
    return single.ns(r)/int(r["products"])


def measure(blocks, method, ref, *, include_thread=False, decide=False):
    times, bases, ratios, window_speed, passed, strict, stable_windows = [], [], [], [], [], [], set()
    passes = [[], []]
    thread = []
    for w, block in enumerate(blocks):
        local = []
        for i in range(len(block)//2):
            a,b = ([block[i,d][k] for d in (0,1)] for k in (method,ref))
            t,u = sqrt(ns(a[0])*ns(a[1])),sqrt(ns(b[0])*ns(b[1]))
            times.append(t)
            bases.append(u)
            ratios.append(u/t)
            def cpu(r):
                return int(r["thread_ns"])/int(r["reps"])/int(r["products"])
            thread.append(sqrt(cpu(b[0])*cpu(b[1])/(cpu(a[0])*cpu(a[1]))))
            local.append(u/t)
            for d in (0,1):
                passes[d].append(ns(b[d])/ns(a[d]))
            if admissible(a+b,5,10):
                passed.append(u/t)
                stable_windows.add(w)
            if admissible(a+b,2,5):
                strict.append(u/t)
        window_speed.append(median(local))
    enough = len(passed) >= 12 and len(stable_windows)==cn.WINDOWS
    def fmt(v):
        return f"{v:.8f}"
    x,y = blocks[0][0,0][method], blocks[0][0,0][ref]
    extra = {"thread_speed":fmt(median(thread))} if include_thread or x.get("mode") in cn.LONG else {}
    if decide:
        # Apply the registered rule before rounding any exported ratios.
        decision = "insufficient"
        if enough:
            core = (median(ratios), median(passed), median(thread))
            orders = window_speed + [median(p) for p in passes]
            if min(core) >= 1.05 and min(orders) > 1:
                decision = "faster"
            elif max(core) <= 1/1.05 and max(orders) < 1:
                decision = "slower"
            else:
                decision = "inconclusive"
        extra["decision"] = decision
    return dict(method=method, reference=ref, groups=x["groups"], **extra,
                left_B=x["left_B"], ref_left_B=y["left_B"], work_B=x["work_B"], ref_work_B=y["work_B"],
                time_ns=f"{median(times):.3f}",ref_ns=f"{median(bases):.3f}",speed=fmt(median(ratios)),
                min_window=fmt(min(window_speed)),max_window=fmt(max(window_speed)),
                forward=fmt(median(passes[0])),reverse=fmt(median(passes[1])),
                passed=len(passed),windows=len(stable_windows),enough=int(enough),
                stable=fmt(median(passed)) if passed else "NA",
                strict_n=len(strict),strict=fmt(median(strict)) if strict else "NA",
                **{f"window_{w}":fmt(speed) for w, speed in enumerate(window_speed)})


def aggregate(rows, mode="core", *, include_thread=False):
    supported = [r for r in rows if int(r["enough"])]
    def avg(records, key):
        values = [float(r[key]) for r in records if r[key]!="NA"]
        return f"{median(values):.8f}" if values else "NA"
    extra = {"thread_speed":avg(rows,"thread_speed")} if include_thread or mode in cn.LONG else {}
    return dict(cases=len(rows),speed=avg(rows,"speed"),**extra,
                wins=sum(float(r["speed"])>1 for r in rows),
                all_windows_faster=sum(float(r["min_window"])>1 for r in rows),
                min_speed=f'{min(float(r["speed"]) for r in rows):.8f}',
                max_speed=f'{max(float(r["speed"]) for r in rows):.8f}',
                supported=len(supported),stable_speed=avg(supported,"stable"),
                stable_wins=sum(float(r["stable"])>1 for r in supported),
                passed_pairs=sum(int(r["passed"]) for r in rows),
                total_pairs=len(rows)*cn.pairs(mode)*cn.WINDOWS,strict_speed=avg(rows,"strict"),
                strict_pairs=sum(int(r["strict_n"]) for r in rows),
                forward=avg(rows,"forward"),reverse=avg(rows,"reverse"))


def zip_traffic(known):
    """Requested payload only, excluding B creation and cache effects."""
    for name, data in sorted(known.items()):
        r = data["local-chain"]
        m,k,n,z,d,e,h,j,t = (int(r[field]) for field in
            ("m","k","n","nnz","dense_pairs","records","extra","mixed","loop_insns"))
        require(n==4 and d%8==0, "one right panel required")
        d //= 8
        # 38*G + 11*(E-4*G) = 11*E-6*G in the ARMv6 audit.
        groups, rem = divmod(54*d+11*e+12*j+10*h-t,6)
        singles = e-4*groups
        require(rem==0 and groups>=0 and 0<=singles<=3*m*((k+8191)//8192), "sparse group count")
        size = 4*(m*((k+8191)//8192)+h+j+e)+16*d
        require(int(r["retained_B"])==size, "left storage")
        yield dict(suite=r["suite"],case=name,nnz=z,dense_blocks=d,exceptions=e,
                   groups_of_four=groups,tail_records=singles,left_B=size,
                   csr3_left_B=3*z+4*m*((k+65535)//65536),table_B=int(r["table_B"])//2,
                   old_rhs_load_B=64*d+16*e,zip_rhs_load_B=64*d+8*e,csr3_rhs_load_B=4*z,
                   old_sdot=4*d+e,zip_sdot=4*d+2*groups+singles,
                   row_insn_delta=4*d-2*e,choice="zip-four" if e>2*d else "local-chain")


def zip_policy(rows, traffic):
    """Apply the untuned choice to each case before taking any medians."""
    choices = {r["case"]:r["choice"] for r in traffic}
    for r in rows:
        if (r["method"],r["reference"]) != ("zip-four","local-chain"):
            continue
        which = choices[r["case"]]
        use_zip = which=="zip-four"
        speed = float(r["speed"])
        chosen = speed if use_zip else 1.0
        stable = float(r["stable"]) if r["enough"] else None
        yield dict(suite=r["suite"],case=r["case"],choice=which,
                   zip_speed=r["speed"],choice_speed=f"{chosen:.8f}",
                   overhead_pct=f"{100*(max(speed,1.0)/chosen-1):.6f}",
                   faster=int((speed>=1 if use_zip else speed<=1)),
                   stable_choice_speed=("NA" if stable is None else
                                        f"{(stable if use_zip else 1):.8f}"))


def reuse_costs(rows):
    """Compare first + (n-1)*fresh using separate marginal medians.

    This is an estimate for repetitions of the same input, not a timed
    series. A zero first/last pair denotes no strict win. Zero last
    alone denotes a win for every subsequent positive n.
    """
    data = {(r["case"],r["method"],r["reference"]):r for r in rows}
    for r in rows:
        if r["method"]!="first-local-pairs":
            continue
        base = r["reference"].removeprefix("first-")
        fresh = data[r["case"],"local-pairs",base]
        def ps(v):
            # Input strings contain exactly three decimal places in ns.
            return int(v.replace(".",""))
        extra = ps(r["time_ns"])-ps(r["ref_ns"])
        saving = ps(fresh["ref_ns"])-ps(fresh["time_ns"])
        if saving>0:
            lo,hi = max(1,2+extra//saving),0
        elif extra>=0:
            lo,hi = 0,0
        elif saving==0:
            lo,hi = 1,0
        else:
            lo,hi = 1,1+(extra+1)//saving
        yield dict(suite=r["suite"],case=r["case"],reference=base,
                   first_ns=r["time_ns"],first_ref_ns=r["ref_ns"],fresh_ns=fresh["time_ns"],
                   fresh_ref_ns=fresh["ref_ns"],first_speed=r["speed"],fresh_speed=fresh["speed"],
                   first_win=lo,last_win=hi,both_supported=int(int(r["enough"]) and int(fresh["enough"])))


def render(folder, mode):
    cases = load(folder, mode)
    known = cn.archive(mode)
    def family(name):
        suite = known[name]["dense"]["suite"]
        return suite+"-shuffle" if suite!="shuffle" and name.endswith("-shuffle") else suite
    suites = sorted({family(name) for name in cases})
    rows, grouped = [], []
    for method, ref in references(mode):
        for suite in suites:
            selected = [dict(suite=suite, case=name, **measure(blocks,method,ref))
                        for name,blocks in sorted(cases.items()) if family(name)==suite]
            rows.extend(selected)
            grouped.append(dict(suite=suite,method=method,reference=ref,**aggregate(selected,mode)))
    files = {"paired.csv":cn.csv_text(rows),"groups.csv":cn.csv_text(grouped)}
    if mode=="pairs":
        files["reuse.csv"] = cn.csv_text(list(reuse_costs(rows)))
    if mode=="zip":
        traffic = list(zip_traffic(known))
        files["traffic.csv"] = cn.csv_text(traffic)
        files["policy.csv"] = cn.csv_text(list(zip_policy(rows, traffic)))
    return files


def main():
    p = argparse.ArgumentParser(description=__doc__)
    p.add_argument("--dir", type=Path, default=cn.OUT)
    p.add_argument("--modes", nargs="+", choices=cn.ALL_MODES, default=cn.ALL_MODES)
    p.add_argument("--check", action="store_true")
    args = p.parse_args()
    for mode in args.modes:
        folder = args.dir/mode
        for name,text in render(folder, mode).items():
            if args.check:
                require((folder/name).read_text()==text,f"stale {folder/name}")
            else:
                (folder/name).write_text(text)


if __name__ == "__main__":
    main()
