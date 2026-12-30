"""Secondary endpoints for the Zero table, routing, scan and plane experiments."""
from argparse import ArgumentParser
from collections import Counter
from statistics import median
from fractions import Fraction
from functools import cache

from analyze import BASE, FOCUS, SETUP_FAMILIES, fmt, run
from build_probe import ROOT, event0, require, INTEGRATED, LANE_TRIALS, RECIPE_FAMILIES
from row_compact import read
from row_order import output

COLEX = ROOT/"results/row-order/boundary/cases.csv"


def by_name(rows, keys):
    d = {tuple(r[k] for k in keys):r for r in rows}
    require(len(d)==len(rows),"duplicate record")
    return d


def nums(row, key, count):
    return [float(row[key+str(i)]) for i in range(1,count+1)]


def values(key, xs):
    return {key+str(i):fmt(x) for i,x in enumerate(xs,1)}


@cache
def pascal_groups():
    return {r["case"]:r["group"] for r in read(ROOT/"results/row-order/pascal/cases.csv")}


CENSUS_BANDS = ("paint","strips","wide","cross","toggle-small","toggle-wide")


def recipe_prefix(family):
    if family=="emit":
        return "emit-"
    if family=="reclaim":
        return "reclaim-"
    if family in ("pairs512","compact512"):
        return "pairs512-"
    return "sprout-" if family in ("sprout","ribbon","thread","unfold") else "arbor-"


@cache
def onecol_groups(family):
    return {r["case"]:(r["band"],int(r["m"])) for r in read(ROOT/"results/row-order"/family/"cases.csv")}


def bands(family, case, m):
    if family in ("onecol","guardcol"):
        panel = onecol_groups(family).get(case)
        require(panel is not None and (not m or m==panel[1]),"single-column panel")
        return panel[0]
    if family in ("signbands","passes","seams","lanes","bytepasses","reflected","reflectbatch","trifold","shift48",*LANE_TRIALS):
        if family in ("reflected","reflectbatch"):
            from row_reflected_arm import KINDS, SIZES
        elif family=="shift48":
            from row_signbands_plan import KINDS
            from row_shift48_arm import SIZES
        elif family=="trifold":
            from row_signbands_plan import KINDS
            from row_trifold_arm import SIZES
        elif family=="bytepasses":
            from row_bytepasses_arm import KINDS, SIZES
        else:
            from row_signbands_plan import KINDS, SIZES
        parts=case.split("-")
        require(len(parts)==3 and parts[0]=="signbands" and parts[1] in KINDS and
                any(str(n)==parts[2] and (not m or m==n) for n in SIZES),"sign band")
        return parts[1]
    if family=="bipolar":
        from trit_bipolar import KINDS, SIZES
        parts = case.split("-")
        require(len(parts)==3 and parts[0]=="bipolar" and parts[1] in ("sign",*KINDS),"sign input")
        targets = (509,4093) if parts[1]=="sign" else SIZES
        require(any(str(n)==parts[2] and (not m or m==n) for n in targets),"sign input size")
        return parts[1]
    if family in ("gray","narrow"):
        return bands("book" if case.startswith("book-") else "hold",case,m)
    if family=="hold":
        require(case.startswith("hold-"),"hold prefix")
        parts = case.split("-")[1:]
        if parts[0] in ("fac","pix") and len(parts)==2 and parts[1] in ("0","1"):
            require(not m or m==500,"multiple length")
            return "multiple"
        if len(parts)==3 and parts[1] in ("0","1"):
            if parts[0]=="spoken" and parts[2] in ("0","1","2","3","4"):
                require(not m or m==3119,"spoken length")
                return "spoken"
            if parts[0]=="letters" and parts[2] in ("0","1"):
                require(not m or m==2952,"letters length")
                return "letters"
        if len(parts)==2 and parts[0] in ("width42","width43","latent","copies"):
            require(parts[1] in ("257","1021","4096") and (not m or int(parts[1])==m),"synthetic length")
            return "width" if parts[0].startswith("width") else parts[0]
        raise ValueError("unknown signed validation panel")
    if family=="book":
        require(case.startswith("book-"),"book prefix")
        return bands("trit","trit-"+case[5:],m)
    if family=="splice":
        require(case.startswith("splice-"),"splice prefix")
        return bands("trit","trit-"+case[7:],m)
    if family=="trit":
        if case.startswith("trit-corpus-"):
            return "difference"
        for label in ("light","middle","uniform","sign","group","echo"):
            if case in ("trit-"+label+"-509","trit-"+label+"-4093") and (not m or case.endswith("-"+str(m))):
                return label
        raise ValueError("unknown ternary input")
    if family=="transfer":
        for key,label in (("fac","multiple"),("pix","multiple"),("isolet","spoken"),("letters","letters"),
                          ("width","width"),("mixed","mixed")):
            if case.startswith("transfer-"+key+"-"):
                return label
        raise ValueError("unknown transfer input")
    if family=="position":
        for label in ("original","near","far"):
            if case.startswith("position-"+label+"-"):
                return label
        raise ValueError("unknown physical row order")
    if family=="gate":
        for label in ("flat","ramp","four","five"):
            if case.startswith("gate-"+label+"-"):
                return label
        raise ValueError("unknown gate partition")
    if family in RECIPE_FAMILIES:
        prefix = recipe_prefix(family)
        if not case.startswith(prefix):
            raise ValueError("missing "+prefix+" prefix")
        for name in ("few","cloud","iid"):
            if case.startswith(prefix+"held-"+name+"-"):
                return name
        return bands("alternating",case[len(prefix):],m)
    if family in ("turns","overlap","shifts","circuit"):
        for name in ("dots","holes","mixed","reverse"):
            if case.startswith("turns-"+name+"-"):
                return name
        return bands("alternating",case,m)
    if family=="alternating":
        for group in ("piece8","piece4","piece2","piece1"):
            if case.startswith("alternating-"+group+"-"):
                return group
        if case.startswith(("corpus-","a32-columns-")):
            return bands("a32",case,m)
        raise ValueError("unknown alternating case")
    if family in ("octets",*INTEGRATED):
        if case.startswith("octets-four-"):
            return "four"
        if case.startswith("octets-random-"):
            return "random"
        if case.startswith(("corpus-","a32-columns-")):
            return bands("a32",case,m)
        raise ValueError("unknown octets case")
    if family=="a32":
        if case.startswith("a32-columns-"):
            return "columns"
        if case.startswith("a32-coverage-"):
            return "coverage"
        return bands("hot",case,m)
    if family=="hot":
        if case.startswith("corpus-"):
            return "public"
        if case.startswith("votes-"):
            return "edge"
        if case.startswith("hot-interior-"):
            return "interior"
        raise ValueError("unknown frequent dictionary case")
    if family=="paths":
        for label in ("64","256"):
            if case.startswith("paths-g"+label+"-"):
                return "copies"+label
        if case.startswith(("corpus-","tags-")):
            return bands("tags",case,m)
        raise ValueError("unknown paths case")
    if family=="tags":
        if case.startswith("corpus-"):
            return "public"
        if case.startswith(("grid-","anchor-triples-","anchor-mixed-","suffixes-")):
            return "prior"
        if case.startswith("anchor-g") and "-s86-" in case:
            return "outside"
        if case.startswith("tags-") and case.endswith(("-boundary","-flip")):
            return case.split("-")[-1]
        raise ValueError("unknown tags case")
    if family=="duo":
        if case.startswith("margin-"):
            return bands("margin",case,m)
        if case.startswith("grid-"):
            return "grid-"+bands("grid",case,m)
        raise ValueError("unknown duo case")
    if family=="anchor":
        if case.startswith("anchor-g"):
            gap = int(case.split("-")[2][1:])
            require(gap in (0,1,32,85,86),"unknown anchor gap")
            return "tight" if gap==0 else ("outside" if gap==86 else "near")
        for prefix,group in (("corpus-","public"),("trap-","prior"),("suffixes-","prior"),("grid-","grid"),
                             ("anchor-triples-","triples"),("anchor-mixed-","mixed")):
            if case.startswith(prefix):
                return group
        raise ValueError("unknown anchor case")
    if family=="margin":
        tag = case.split("-")[1] if case.startswith("margin-") else None
        require(tag in ("q28","q38","q136","parity"),"unknown grid support")
        return tag
    if family=="ledge":
        prefix,kind,value = case.split("-")
        require(prefix=="ledge","unknown width case")
        if kind in ("mnist","fashion","kmnist"):
            require(value in tuple(map(str,range(48,129,8))) and (not m or int(m)==10000),"unknown image width")
        else:
            require(kind in ("clash","inverse","uniform") and value in tuple(map(str,range(4,10)))
                    and (not m or int(m)==4096),"unknown dictionary count")
        return kind
    if family=="varied":
        labels = {"tic":958,"mushroom":8124,"nursery":12960,"connect":4096,
                  "car":1728,"balance":625,"chess":3196}
        prefix,kind,tile = case.split("-")
        if (prefix,kind)==("corpus","uci"):
            require(tile in labels and (not m or int(m)==labels[tile]),"unknown UCI panel")
        else:
            require((prefix,kind) in (("corpus","mnist"),("varied","fashion"),("varied","kmnist")) and
                    tile in tuple(map(str,range(7))) and (not m or int(m)==10000),"unknown full image panel")
        return kind
    if family=="shade":
        if not case.startswith("shade-"):
            return bands("gap",case,m)
        valid = {"fashion": ("0-10000","1-2048","3-1024","5-2048"),
                 "kmnist": ("0-4096","3-1024","4-1024","5-2048")}
        prefix,kind,tile,size = case.split("-")
        require(prefix=="shade" and tile+"-"+size in valid.get(kind,()) and
                (not m or str(m)==size),"unknown held image shape")
        return kind
    if family=="gap":
        if not case.startswith("gap-"):
            return bands("nine",case,m)
        prefix,kind,size = case.split("-")
        require(prefix=="gap" and kind in ("clash","inverse","uniform","spread") and
                size in ("1021","4096","12289") and (not m or str(m)==size),"unknown scratch placement fixture")
        return kind
    if family=="nine":
        if case in ("corpus-mnist-2","corpus-mnist-3","corpus-mnist-4"):
            require(not m or int(m)==10000,"MNIST panel size")
            return "public"
        prefix,kind,size = case.split("-")
        sizes = ("1021","4096","12931")
        if kind in ("fixed","full"):
            sizes += ("257","258","259","260")
        require(prefix=="nine" and kind in ("fixed","full","added","mixed") and size in sizes and
                (not m or str(m)==size),"unknown nine-table fixture")
        return kind
    if family=="bundle":
        if case.startswith("corpus-") or case.startswith("relay-sparse-"):
            return bands("relay",case,m)
        prefix,kind,size = case.split("-")
        require(prefix=="bundle" and kind in ("edge","release","many","mixed","full") and
                size in ("513","1023","4099") and (not m or str(m)==size),"unknown bundle fixture")
        return kind
    if family=="relay":
        if case.startswith("corpus-"):
            return "public"
        prefix,kind,size = case.split("-")
        require(prefix=="relay" and kind in ("single","joint","sparse","crowded","none") and
                size in ("512","1021","4096") and (not m or str(m)==size),"unknown relay fixture")
        return kind
    if family=="slots":
        if case.startswith("slots-"):
            _,g,size = case.split("-")
            require(g in ("03","05","06","07","08","09","10") and size in ("257","4096") and
                    (not m or str(m)==size),"unknown timing fixture")
            return "short" if size=="257" else "long"
        return bands("regscan",case,m)
    if family=="regscan":
        if case.startswith("regscan-"):
            require(case in (f"regscan-{i:02}" for i in range(1,17)),"unknown width")
            return "width"
        for prefix,label in (("corpus-","public"),("trap-","trap"),("suffixes-","suffix")):
            if case.startswith(prefix):
                return label
        raise ValueError("unknown regscan case")
    if family=="shorten":
        return bands("jump",case,m)
    if family=="affine":
        shape = case.split("-")[1] if case.startswith("affine-") else None
        require(shape in ("linear","one","scattered","opposite","aligned","constant","missing","limit","burst","overlap","low","high","heavy") and (not m or case==f"affine-{shape}-{m}"),"unknown affine trial")
        return shape
    if family=="jump":
        for prefix,label in (("corpus-","public"),("trap-","trap"),("suffixes-","suffix")):
            if case.startswith(prefix):
                return label
        shape = bands("splitvote",case,m)
        return "independent" if shape in ("clean","all4","burst","heavy") else "dependent"
    if family=="splitvote":
        shape = case.split("-")[1] if case.startswith("splitvote-") else None
        require(shape in ("clean","all4","repeat","scramble","missing","plus","minus","mixed","uneven","burst","heavy"),"unknown split trial")
        return shape
    if family=="pairvote":
        shape = case.split("-")[1] if case.startswith("pairvote-") else None
        require(shape in ("clean","two","early","three","pilot","all2","all4","burst","heavy"),"unknown pair trial")
        return shape
    if family in ("mend","panel32"):
        shape = case.split("-")[1] if case.startswith("mend-") else None
        require(shape in ("clean","add","remove","both","two","three","early"),"unknown correction")
        return shape
    if family in ("grid","found"):
        shape = case.split("-")[1] if case.startswith("grid-") else None
        require(shape in ("general","parity"),"unknown construction")
        return shape
    if family=="votes":
        for profile in ("after","before"):
            if case.startswith("votes-"+profile+"-"):
                return profile
        return bands("suffixes",case,m)
    if family in ("suffixes","peel"):
        for prefix,group in (("corpus-","public"),("trap-prefix-","trap"),("trap-reverse-","reverse"),
                             ("suffixes-local-","local"),("suffixes-plane-","plane")):
            if case.startswith(prefix):
                return group
        raise ValueError("unknown suffix case")
    if family=="bases":
        if case.startswith(("tr-paint-","strips-","twins-")):
            return "prior"
        require(case.startswith("bases-"),"unknown base case")
        profile = case.split("-")[1]
        require(profile in ("empty","full","near","half","stair","locked"),"unknown base profile")
        return "split" if profile in ("full","stair","locked") else "kept"
    if family=="pairtrap":
        if case.startswith("trap-prefix-"):
            return "trap"
        if case.startswith("trap-reverse-"):
            return "reverse"
        require(case.startswith("corpus-"),"unknown pairtrap case")
        return "wide" if case in ("corpus-uci-mushroom","corpus-uci-connect","corpus-uci-chess",
                                  "corpus-mnist-0","corpus-mnist-5") else "other"
    if family=="corpus128":
        if case.startswith("corpus-uci-"):
            return "uci"
        require(case.startswith("corpus-mnist-"),"unknown corpus")
        return "tail" if case=="corpus-mnist-6" else "image"
    if family=="hinge" and case.startswith("twins-"):
        return "twins"
    if family in ("hop","rotor","hinge"):
        return {"tr":"prior","trios":"linked","strips":"strips","hop":"random"}[case.partition("-")[0]]
    if family=="census":
        if case.startswith("census-"):
            return "toggle-small" if case.split("-")[1] in ("6","7") else "toggle-wide"
        if case.startswith(("trios-three-","trios-four-")):
            return "cross"
        if case.startswith(("trios-linked-","trios-loose-")):
            return "wide"
        if case.startswith("tr-paint-"):
            return "paint"
        require(case.startswith("strips-"),"census case")
        return "strips"
    if family in ("switch23","stage23"):
        profile = case.split("-")[1].rstrip("0123456789")
        require(profile in ("all","front","patch","spread"),"switch23 case")
        return "fixed" if profile=="all" else profile
    if family=="trios":
        if case.startswith("trios-"):
            return "cross" if case.startswith(("trios-four-","trios-three-")) else "linked"
        return case.split("-")[0] if case.startswith(("strips-","twins-")) else "prior"
    if family=="biaxis":
        return "designed" if case.startswith("dual-") else "external"
    if family=="twins":
        return "new" if case.startswith("twins-") else "strips" if case.startswith("strips-") else "prior"
    if family=="pascal":
        return pascal_groups()[case]
    if family=="radii":
        return case.split("-")[1]
    if family in ("rows23","streams23"):
        if case.startswith("tr-paint-"):
            return "prior"
        profile = case.split("-")[1]
        if profile in ("all2","all3"):
            return "fixed"
        require(profile.startswith(("front","spread")),"unknown profile")
        return "front" if profile.startswith("front") else "spread"
    if family=="strips":
        return "new" if case.startswith("strips-") else "prior"
    if family=="layout":
        if not case.startswith("tr-paint-"):
            return "other128"
        return "large" if m>=3840 else "small"
    if family=="fast":
        return str(m)
    return "all"


def miss_counts(row,count,key="miss"):
    # A median of integer events is an integer or half-integer. Reversing
    # the six-decimal display is unambiguous even at 2,048 repetitions.
    scale = 2*int(row["reps"])
    result = []
    for x in nums(row,key,count):
        ticks = round(x*scale)
        require(0<scale<=4096 and abs(x*scale-ticks)<.003,key+" precision")
        result.append(Fraction(ticks,scale))
    return result


def compare(family, times, pairs, count):
    records, groups = [], []
    paired = set()
    candidate = None
    if family=="corpus128":
        plans = read(ROOT/"results/row-order"/family/"plans.csv")
        active = {r["case"]:int(r["groups"]) for r in plans if r["method"]=="active1"}
        require(set(active)=={c for c,_ in times} and all(1<=v<=16 for v in active.values()),"active groups")
    if family in ("strips","hinge"):
        plans = read(ROOT/"results/row-order"/family/"plans.csv")
        candidate = "pair" if family=="strips" else "join"
        paired = {r["case"] for r in plans if r["method"]==candidate and r["groups"]=="8"}
    for pair in FOCUS[family].split():
        a,b = pair.split("/")
        rows = []
        for (case,method,ref),p in pairs.items():
            if method!=a or ref!=b:
                continue
            x,y = times[case,a],times[case,b]
            m = int(x["m"])
            # First-use plans receive the same raw input. Count that once
            # plus everything allocated while preparing the plan, including
            # copies, padding and temporary arrays, plus the right table.
            def space(r):
                left = m*128+int(r["arena_B"]) if family in INTEGRATED else int(r["left_B"])
                return left+int(r["work_B"])
            ax,ay = nums(x,"miss",count),nums(y,"miss",count)
            # Evaluate the strict 95% criterion using raw event medians.
            # Ratios are display fields only, not used for classification.
            reduced = all(20*u<19*v for u,v in zip(miss_counts(x,count),miss_counts(y,count)))
            if event0(family)=="dep":
                less_dep = all(20*u<19*v for u,v in zip(miss_counts(x,count,"dep"),miss_counts(y,count,"dep")))
            if family in INTEGRATED:
                # The timed product already includes the plan construction.
                setup = saved = [None]*count
            else:
                setup = [v/u if u else None for u,v in zip(nums(x,"setup_us",count),nums(y,"setup_us",count))]
                saved = [v-u for u,v in zip(nums(x,"setup_us",count),nums(y,"setup_us",count))]
            paid = [p["first_win"+str(i)] for i in range(1,count+1)]
            rows.append(dict(case=case,band=bands(family,case,m),m=m,method=a,reference=b,
                             stored_and_work_B=space(x),reference_B=space(y),
                             **values("speed",nums(p,"speed",count)),result=p["result"],
                             **values("miss",ax),**values("ref_miss",ay),less_miss=int(reduced),
                             faster_less_miss=int(reduced and p["result"]=="faster"),
                             **values("setup_ratio",setup),**values("saved_us",saved),
                             first_win_all=max(map(int,paid)) if p["result"]=="faster" and all(paid) else ""))
            if event0(family)=="dep":
                rows[-1].update(**values("dep",nums(x,"dep",count)),
                                **values("ref_dep",nums(y,"dep",count)),less_dep=int(less_dep),
                                faster_less_dep=int(less_dep and p["result"]=="faster"))
        require(len(rows)==len({c for c,_ in times}),"incomplete pair "+pair)
        records.extend(rows)
        samples = {key:[r for r in rows if r["band"]==key] for key in dict.fromkeys(r["band"] for r in rows)}
        if family=="pairtrap":
            samples["public"] = [r for r in rows if r["band"] in ("wide","other")]
        if family=="corpus128":
            samples["no-empty"] = [r for r in rows if active[r["case"]]==16]
            samples["has-empty"] = [r for r in rows if active[r["case"]]<16]
            require(samples["no-empty"] and samples["has-empty"],"missing counterpart")
        if paired and a==candidate:
            for key,sample in list(samples.items()):
                part = [r for r in sample if r["case"] in paired]
                if part:
                    samples[key+"-eight"] = part
        if family in RECIPE_FAMILIES and family not in ("gate","position","transfer"):
            for name in ("uci","mnist"):
                samples[name] = [r for r in samples["public"] if r["case"].startswith(recipe_prefix(family)+"corpus-"+name+"-")]
                require(len(samples[name])==7,"arbor public group")
        for key,sample in samples.items():
            results = Counter(r["result"] for r in sample)
            def mid(name):
                for i in range(1,count+1):
                    col = name+str(i)
                    data = [float(r[col]) for r in sample if r[col]!=""]
                    yield median(data) if data else None
            groups.append(dict(band=key,method=a,reference=b,n=len(sample),
                               **values("speed",mid("speed")),faster=results["faster"],
                               slower=results["slower"],held=results["held"],
                               less_space=sum(r["stored_and_work_B"]<r["reference_B"] for r in sample),
                               less_miss=sum(r["less_miss"] for r in sample),
                               faster_less_miss=sum(r["faster_less_miss"] for r in sample),
                               **values("setup_ratio",mid("setup_ratio")),
                               **values("saved_us",mid("saved_us")),
                               paid_all=sum(r["first_win_all"]!="" for r in sample)))
            if event0(family)=="dep":
                groups[-1].update(less_dep=sum(r["less_dep"] for r in sample),
                                  faster_less_dep=sum(r["faster_less_dep"] for r in sample))
    return {"effects":records,"bands":groups}


def boundary(times,pairs,count):
    shapes = read(COLEX)
    require(len(shapes)==15 and len({r["case"] for r in shapes})==15,"boundary roster")
    outcomes,losses = [],[]
    for mode in ("fixed","turn"):
        suffix = "" if mode=="fixed" else "-turn"
        for group,n in (("holdout",10),("repeat",5)):
            subset = [r for r in shapes if r["group"]==group]
            require(len(subset)==n,"incorrect division of shapes")
            results = Counter()
            penalties = {k:[[] for _ in range(count)] for k in ("switch","broom","half")}
            for r in subset:
                case,m = r["case"],int(r["m"])
                choice = "broom" if m<=1024 else "half"
                require(choice==r["predict"],"rule changed")
                a,b = "half"+suffix,"broom"+suffix
                p = pairs[case,a,b]
                faster = {"faster":"half","slower":"broom","held":"held"}[p["result"]]
                status = "held" if faster=="held" else "hit" if faster==choice else "miss"
                results[status] += 1
                row = dict(group=group,mode=mode,case=case,m=m,out_B=16*m,choice=choice,
                           winner=faster,status=status,**values("half_speed",nums(p,"speed",count)))
                for i in range(count):
                    ns = {k:float(times[case,k+suffix]["ns"+str(i+1)]) for k in ("half","broom")}
                    best = min(ns.values())
                    for method in penalties:
                        ratio = ns[choice if method=="switch" else method]/best-1
                        penalties[method][i].append(ratio)
                        row[method+"_loss"+str(i+1)] = fmt(ratio)
                outcomes.append(row)
            for method,loss in penalties.items():
                losses.append(dict(group=group,mode=mode,rule=method,n=n,
                                   hit=results["hit"] if method=="switch" else "",
                                   miss=results["miss"] if method=="switch" else "",
                                   held=results["held"] if method=="switch" else "",
                                   **values("median_loss",map(median,loss)),
                                   **values("max_loss",map(max,loss))))
    return {"predictions":outcomes,"losses":losses}


def setup_bands(rows,count,family="stage23"):
    keyed = by_name(rows,("case","method","reference"))
    all_cases = list(dict.fromkeys(k[0] for k in keyed))
    result = []
    for pair in FOCUS[family].split():
        a,b = pair.split("/")
        buckets = CENSUS_BANDS if family=="census" else ("fixed","front","patch","spread")
        if family=="pairtrap":
            buckets = ("public","wide","other","trap","reverse")
        if family in ("suffixes","peel"):
            buckets = ("public","trap","reverse","local","plane")
        if family=="position":
            buckets = ("original","near","far")
        elif family=="gate":
            buckets = ("flat","ramp","four","five")
        elif family=="transfer":
            buckets = ("multiple","spoken","letters","width","mixed")
        elif family in ("signbands","passes","seams","lanes","bytepasses","reflected","reflectbatch","trifold","shift48",*LANE_TRIALS):
            buckets = ("independent","eight","changes")
        elif family=="bipolar":
            buckets = ("sign","independent","eight","changes")
        elif family=="guardcol":
            buckets = ("source","stress")
        elif family in ("gray","narrow","onecol"):
            buckets = ("difference","light","middle","uniform","sign","group","echo",
                       "multiple","spoken","letters","width","latent","copies")
        elif family=="hold":
            buckets = ("multiple","spoken","letters","width","latent","copies")
        elif family in ("trit","splice","book"):
            buckets = ("difference","light","middle","uniform","sign","group","echo")
        elif family in RECIPE_FAMILIES:
            buckets = ("public","columns","piece8","piece4","piece2","piece1","few","cloud","iid")
        if family in ("turns","overlap","shifts","circuit"):
            buckets = ("public","columns","piece8","piece4","piece2","piece1","dots","holes","mixed","reverse")
        if family=="alternating":
            buckets = ("public","columns","piece8","piece4","piece2","piece1")
        if family=="octets":
            buckets = ("public","columns","four","random")
        if family=="a32":
            buckets = ("public","columns","edge","interior","coverage")
        if family=="hot":
            buckets = ("public","edge","interior")
        if family=="paths":
            buckets = ("public","boundary","flip","copies64","copies256")
        if family=="tags":
            buckets = ("public","prior","outside","boundary","flip")
        if family=="duo":
            buckets = ("q28","q38","q136","parity","grid-general","grid-parity")
        if family=="anchor":
            buckets = ("public","prior","grid","triples","mixed","tight","near","outside")
        if family=="margin":
            buckets = ("q28","q38","q136","parity")
        if family=="ledge":
            buckets = ("mnist","fashion","kmnist","clash","inverse","uniform")
        if family=="varied":
            buckets = ("uci","mnist","fashion","kmnist")
        if family=="shade":
            buckets = ("public","fixed","full","added","mixed","clash","inverse","uniform","spread","fashion","kmnist")
        if family=="gap":
            buckets = ("public","fixed","full","added","mixed","clash","inverse","uniform","spread")
        if family=="nine":
            buckets = ("public","fixed","full","added","mixed")
        if family=="bundle":
            buckets = ("public","sparse","edge","release","many","mixed","full")
        if family=="relay":
            buckets = ("public","single","joint","sparse","crowded","none")
        if family=="slots":
            buckets = ("public","trap","suffix","width","short","long")
        if family=="regscan":
            buckets = ("public","trap","suffix","width")
        if family=="shorten":
            buckets = ("public","trap","suffix","independent","dependent")
        if family=="affine":
            buckets = ("linear","one","scattered","opposite","aligned","constant","missing","limit","burst","overlap","low","high","heavy")
        if family=="jump":
            buckets = ("public","trap","suffix","independent","dependent")
        if family=="splitvote":
            buckets = ("clean","all4","repeat","scramble","missing","plus","minus","mixed","uneven","burst","heavy")
        if family=="pairvote":
            buckets = ("clean","two","early","three","pilot","all2","all4","burst","heavy")
        if family in ("mend","panel32"):
            buckets = ("clean","add","remove","both","two","three","early")
        if family in ("grid","found"):
            buckets = ("general","parity")
        if family=="votes":
            buckets = ("public","trap","reverse","local","plane","after","before")
        for group in ("all",*buckets):
            sample = [keyed[c,a,b] for c in all_cases if group=="all" or bands(family,c,0)==group
                      or group=="public" and c.startswith("corpus-")]
            require(sample,"empty setup group")
            def mid(k):
                vals = [float(r[k]) for r in sample if r[k]!=""]
                return median(vals) if len(vals)==len(sample) else None
            freq = Counter(r["result"] for r in sample)
            result.append(dict(band=group,method=a,reference=b,n=len(sample),
                               **values("speed",[mid("speed"+str(j)) for j in range(1,count+1)]),
                               faster=freq["faster"],slower=freq["slower"],held=freq["held"],
                               less_arena=sum(int(r["arena_B"])<int(r["reference_arena_B"]) for r in sample),
                               same_left=sum(int(r["left_B"])==int(r["reference_left_B"]) for r in sample)))
    require(len(keyed)==len(all_cases)*len(FOCUS[family].split()),"setup roster")
    return result


def main(family, check):
    folder = BASE/family
    cases,runs = run(family,True)
    times = by_name(read(folder/"timings.csv"),("case","method"))
    pairs = by_name(read(folder/"paired.csv"),("case","method","reference"))
    count = len(read(folder/"clock.csv"))
    result = compare(family,times,pairs,count)
    if family=="boundary":
        result.update(boundary(times,pairs,count))
    if family in SETUP_FAMILIES:
        result["setup_bands"] = setup_bands(read(folder/"setup_pairs.csv"),count,family)
    if family=="circuit":
        from reuse import CIRCUIT_TOTALS, report
        result.update(report(cases,runs,CIRCUIT_TOTALS,bands))
    if family=="shifts":
        from reuse import SHIFTS_TOTALS, report
        result.update(report(cases,runs,SHIFTS_TOTALS,bands))
    if family=="overlap":
        from reuse import OVERLAP_TOTALS, report
        result.update(report(cases,runs,OVERLAP_TOTALS,bands))
    if family=="guardcol":
        from reuse import GUARDCOL_TOTALS, report
        result.update(report(cases,runs,GUARDCOL_TOTALS,bands,free=("guard/dense","sample/dense","pick/dense")))
    if family=="onecol":
        from reuse import ONECOL_TOTALS, report
        result.update(report(cases,runs,ONECOL_TOTALS,bands))
    if family in ("reflected","reflectbatch"):
        from reuse import REFLECTED_TOTALS, report
        result.update(report(cases,runs,REFLECTED_TOTALS,bands))
    if family=="shift48":
        from reuse import SHIFT48_TOTALS, report
        result.update(report(cases,runs,SHIFT48_TOTALS,bands))
    if family=="trifold":
        from reuse import TRIFOLD_TOTALS, report
        result.update(report(cases,runs,TRIFOLD_TOTALS,bands))
    if family=="bytepasses":
        from reuse import BYTE_TOTALS, report
        result.update(report(cases,runs,BYTE_TOTALS,bands))
    if family in ("lanes","lanebatch"):
        from reuse import LANES_TOTALS, report
        result.update(report(cases,runs,LANES_TOTALS,bands))
    if family=="seams":
        from reuse import SEAMS_TOTALS, report
        result.update(report(cases,runs,SEAMS_TOTALS,bands))
    if family=="passes":
        from reuse import PASSES_TOTALS, report
        result.update(report(cases,runs,PASSES_TOTALS,bands))
    if family=="signbands":
        from reuse import SIGNBANDS_TOTALS, report
        result.update(report(cases,runs,SIGNBANDS_TOTALS,bands))
    if family=="bipolar":
        from reuse import BIPOLAR_TOTALS, report
        result.update(report(cases,runs,BIPOLAR_TOTALS,bands))
    if family=="narrow":
        from reuse import NARROW_TOTALS, report
        result.update(report(cases,runs,NARROW_TOTALS,bands))
    if family=="gray":
        from reuse import GRAY_TOTALS, report
        result.update(report(cases,runs,GRAY_TOTALS,bands))
    if family in ("book","hold"):
        from reuse import BOOK_TOTALS, report
        result.update(report(cases,runs,BOOK_TOTALS,bands))
    if family=="splice":
        from reuse import SPLICE_TOTALS, report
        result.update(report(cases,runs,SPLICE_TOTALS,bands))
    if family=="trit":
        from reuse import TRIT_TOTALS, report
        result.update(report(cases,runs,TRIT_TOTALS,bands))
    if family=="transfer":
        from reuse import TRANSFER_TOTALS, report
        result.update(report(cases,runs,TRANSFER_TOTALS,bands))
    if family=="emit":
        from reuse import EMIT_TOTALS, report
        result.update(report(cases,runs,EMIT_TOTALS,bands))
    if family=="unfold":
        from reuse import UNFOLD_TOTALS, report
        result.update(report(cases,runs,UNFOLD_TOTALS,bands))
    if family=="reclaim":
        from reuse import RECLAIM_TOTALS, report
        result.update(report(cases,runs,RECLAIM_TOTALS,bands))
    if family=="compact512":
        from reuse import COMPACT512_TOTALS, report
        result.update(report(cases,runs,COMPACT512_TOTALS,bands))
    if family=="position":
        from reuse import POSITION_TOTALS, report
        result.update(report(cases,runs,POSITION_TOTALS,bands))
    if family=="gate":
        from reuse import GATE_TOTALS, report
        result.update(report(cases,runs,GATE_TOTALS,bands))
    if family=="pairs512":
        from reuse import PAIRS512_TOTALS, report
        result.update(report(cases,runs,PAIRS512_TOTALS,bands))
    if family=="thread":
        from reuse import THREAD_TOTALS, report
        result.update(report(cases,runs,THREAD_TOTALS,bands))
    if family=="ribbon":
        from reuse import RIBBON_TOTALS, report
        result.update(report(cases,runs,RIBBON_TOTALS,bands))
    if family=="sprout":
        from reuse import SPROUT_TOTALS, report
        result.update(report(cases,runs,SPROUT_TOTALS,bands))
    if family=="quads":
        from reuse import QUADS_TOTALS, report
        result.update(report(cases,runs,QUADS_TOTALS,bands))
    if family=="tiles":
        from reuse import TILES_TOTALS, report
        result.update(report(cases,runs,TILES_TOTALS,bands))
    if family=="bias":
        from reuse import BIAS_TOTALS, report
        result.update(report(cases,runs,BIAS_TOTALS,bands))
    if family=="arbor":
        from reuse import ARBOR_TOTALS, report
        result.update(report(cases,runs,ARBOR_TOTALS,bands))
    if family=="turns":
        from reuse import TURNS_TOTALS, report
        result.update(report(cases,runs,TURNS_TOTALS,bands))
    if family=="alternating":
        from reuse import ALTERNATING_TOTALS, report
        result.update(report(cases,runs,ALTERNATING_TOTALS,bands))
    if family=="octets":
        from reuse import OCTET_TOTALS, report
        result.update(report(cases,runs,OCTET_TOTALS,bands,free=OCTET_TOTALS[:2]))
    if family in ("peel","grid","margin","anchor","duo","tags","paths","hot","a32","found","mend","panel32","pairvote","splitvote","jump","affine","shorten","regscan","slots","relay","bundle","nine","gap","shade","varied","ledge"):
        # Secondary calculation, selected after the first peel trial.
        # Charge preparation once on each side for every fixed pair.
        from reuse import report
        result.update(report(cases,runs,tuple(FOCUS[family].split()),bands))
    for name,rows in result.items():
        output(folder/(name+".csv"),rows,check)
        print(family,name,len(rows))


if __name__=="__main__":
    ap = ArgumentParser(description=__doc__)
    ap.add_argument("family",choices=("routes","fast","layout","biaxis","boundary","strips","rows23","radii","streams23","pascal","twins","trios","switch23","stage23","census","hop","rotor","hinge","corpus128","pairtrap","bases","suffixes","votes","peel","grid","margin","anchor","duo","tags","paths","hot","a32","found","mend","panel32","pairvote","splitvote","jump","affine","shorten","regscan","slots","relay","bundle","nine","gap","shade","varied","ledge","octets","alternating","opening","turns","braid","arbor","overlap","shifts","bias","tiles","quads","sprout","ribbon","thread","pairs512","gate","position","compact512","reclaim","unfold","emit","transfer","trit","splice","book","hold","gray","narrow","bipolar","onecol","guardcol","signbands","circuit","passes","seams","lanes","bytepasses","reflected","reflectbatch","trifold","shift48",*LANE_TRIALS))
    ap.add_argument("--check",action="store_true")
    args = ap.parse_args()
    main(args.family,args.check)
