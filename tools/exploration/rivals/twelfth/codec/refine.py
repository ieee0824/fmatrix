"""Stronger necessary overlap constraints, with a checkable short certificate."""
from collections import Counter
from bound import W4, enumerate_profiles, data


def domains(count, cap, options, profile, reverse, over):
    own = range(4)
    forced = [sum(1<<j for j,x in enumerate(reverse) if not x&i) for i in range(16)]
    out = [set() for _ in range(16)]
    for mask in range(1,16):
        if not count[mask]:
            continue
        rows = [i for i in own if mask >> i & 1]
        charge = sum(count[j] for i in rows for j in range(1,16) if not j & profile[i])
        budget = sum(cap[i] for i in rows)
        extra = [j for j in range(1,16) if all(j & profile[i] for i in rows)]
        for choice in options[mask]:
            if choice & forced[mask] != forced[mask]:
                continue
            if len(rows)==1 and choice.bit_count() < profile[rows[0]].bit_count():
                continue
            demand = charge + sum(count[j] for j in extra if not j & choice)
            lost = over*sum((choice & profile[i]).bit_count() for i in rows)
            if demand+lost <= budget:
                out[mask].add(choice)
    return out


def tighten(count, left, right):
    changed = True
    while changed:
        changed = False
        for src, dst in ((left,right),(right,left)):
            for i, row in enumerate(src):
                if count[i]:
                    witness = sum(1<<j for j,other in enumerate(dst)
                                  if count[j] and not any(x & i for x in other))
                    for p in tuple(row):
                        if any(witness>>j & 1 and not p & j for j in range(1,16)):
                            row.remove(p)
                            changed = True
                    if not row:
                        return False
    return True


def dual(count, cap, choices, over):
    used = [i for i,c in enumerate(count) if c]
    for where in (1,2,4,8,15,3,5,6,9,10,12,7,11,13,14):
        cost = [0]*16
        for i in used:
            cost[i] = count[i]*min((p & where).bit_count() for p in choices[i])
        available = sum(c for j,c in enumerate(cap) if where>>j & 1)
        for owners in range(16):
            lower = (over*where.bit_count()*owners.bit_count() +
                     sum(cost[i] for i in used if not owners & i))
            if lower > available:
                return where,owners,lower,available
    return None


def refine(w=W4, over=8):
    count,cap,opts,good = enumerate_profiles(w,over)
    result, results, example = Counter(), [], {}
    for _,_,_,_,m,n in good:
        left = domains(count,cap,opts,m,n,over)
        right = domains(count,cap,opts,n,m,over)
        if not tighten(count,left,right):
            result["empty domain"] += 1
            continue
        if any(m[i] not in left[1<<i] or n[i] not in right[1<<i] for i in range(4)):
            result["lost representative"] += 1
            continue
        d = dual(count,cap,left,over) or dual(count,cap,right,over)
        if d:
            result["dual"] += 1
            example.setdefault("dual",(m,n,d))
            continue
        result["remaining"] += 1
        results.append((m,n,left,right))
    print("refined",dict(result),"example",example)
    if results:
        print("first remaining",results[0])
    return results


if __name__ == "__main__":
    refine()
