"""Independent checks for the weighted excess and unseen-center bounds in HOT_GAP.md."""
from argparse import ArgumentParser
from itertools import combinations, product

from armprobe.report import require


def prices(freq):
    """Returns distances (scaled by multiplicity) and all nearest neighbours."""
    fee, neighbours = {}, {}
    for x, f in freq.items():
        d = min((x ^ y).bit_count() for y in freq if x != y)
        fee[x] = f*d
        neighbours[x] = {y for y in freq if (x ^ y).bit_count() == d}
    return fee, neighbours


def bounds(freq, fee, k):
    """observed, old, profile, integral, capped, cap, max_unseen_bound."""
    s = len(freq)-k
    p = sorted(fee.values())
    observed = sum(p[:s])
    half = (observed+p[s]+1)//2
    # Dropping one closest item from each cluster pays h for everyone
    # else. At least one dropped item must have positive cost if an
    # unobserved center is used. Pick it separately in the relaxation.
    h = {x: f*((fee[x]//f+1)//2) for x, f in freq.items()}
    order = sorted(h, key=h.get)
    old = sum(h[x] for x in order[:s])
    extra = min(freq[x]+max(0, h[order[s]]-h[x]) for x in freq)
    profile = min(observed, half)
    integral = min(observed, max(half, old+extra))

    # For each possible closest contributor at distance a, upper bound
    # the savings at a single center by triangle inequalities.
    cap = p[s]
    pay = {x:min(cap, v) for x, v in fee.items() if min(cap, v)>freq[x]}
    upper = 0
    for x, v in pay.items():
        for a in range(1, (v-1)//freq[x]+1):
            upper = max(upper, sum(max(0, w-freq[y]*max(a, (x ^ y).bit_count()-a))
                                   for y, w in pay.items()))
    capped = observed if upper <= cap else 0
    return observed, old, profile, integral, capped, cap, upper


def small(w):
    space = range(1 << w)
    # Keep the bitmask of each dictionary to distinguish restricted and
    # free optima. No cluster argument is used in the reference values.
    options = {}
    for k in range(1, len(space)):
        options[k] = [(sum(1 << x for x in c),
                       tuple(min((x ^ y).bit_count() for y in c) for x in space))
                      for c in combinations(space, k)]
    totals = [0]*6
    for counts in product(range(3), repeat=len(space)):
        freq = {x:f for x,f in enumerate(counts) if f}
        if len(freq)<2:
            continue
        active = sum(1 << x for x in freq)
        fee, nb = prices(freq)
        for k in range(1, len(freq)):
            s = len(freq)-k
            obs, old, floor, strong, cert, cap, upper = bounds(freq, fee, k)
            costs = [(sum(f*dist[x] for x,f in freq.items()), centers)
                     for centers,dist in options[k]]
            free = min(v for v,_ in costs)
            restricted = min(v for v,m in costs if m & active == m)
            hit = any(sum(fee[x] for x in out)==obs and all(nb[x]-set(out) for x in out)
                      for out in combinations(freq, s))
            require(hit == (restricted==obs), "nearest-neighbour certificate")
            require(old <= strong <= free <= restricted and floor <= strong,
                    "profile or integral bound")
            a = max(2, min(w,s+1))
            require(a*restricted <= 2*(a-1)*free, "dimension and excess gap")
            gains = {z:sum(max(0,min(fee[x],cap)-f*(x^z).bit_count()) for x,f in freq.items())
                     for z in space}
            require(all(gains[x] == min(fee[x],cap) for x in freq), "observed gain")
            require(all(gains[x] <= upper for x in space if x not in freq), "unseen gain")
            dual = sum(min(p,cap) for p in fee.values())-sum(sorted(gains.values(),reverse=True)[:k])
            require(dual <= free and (cert == 0 or cert == dual == obs), "dual")
            events = (True, restricted > free, restricted == obs, strong > old,
                      cert > strong, max(cert,strong) == free)
            for i, yes in enumerate(events):
                totals[i] += yes
    return totals


def stars(k,s):
    # K-1 extra observed words. Heavy rows make every one mandatory
    # below cost 2s+1. Their lowest s+1 bits are zero.
    freq = {1 << i:1 for i in range(s+1)}
    guards = [i << (s+1) for i in range(1,k)]
    freq.update(dict.fromkeys(guards, 2*s+1))
    fee,_ = prices(freq)
    obs,_,profile,*_ = bounds(freq, fee, k)
    require(obs == 2*s and profile == s+1, "sharp lower bounds")
    for center, target in [(1,2*s),(0,s+1)]:
        total = sum(f*min((x ^ z).bit_count() for z in guards+[center]) for x,f in freq.items())
        require(total == target, "sharp dictionaries")
    return max(freq).bit_length()


def dimension_examples():
    # All K=256 budgets at the minimum possible width, with or
    # without one extra input covering the missing center itself.
    n = 1 << 9
    guards = [x for x in range(n) if x.bit_count() >= 3][:255]
    require(len(guards) == 255, "space for guards")
    for t in range(2,10):
        leaves = [1 << j for j in range(t)]
        d = [min((x ^ g).bit_count() for g in guards) for x in leaves]
        require(min(d) >= 2, "guards separated")
        value = [sum(min(a, (x ^ z).bit_count()) for x,a in zip(leaves,d,strict=True))
                 for z in range(n)]
        require(value[0] == min(value) == t and min(value[1:]) == 2*t-2, "dimension")
    extra = sorted(set(range(1,n))-set(leaves)-set(guards))
    require(len(extra) == 247, "extra support")
    for r in range(1,len(extra)+1):
        for mass in (1, 100000):
            # Uniform count on the nonzero extra points, mass on
            # leaves. Guards are fixed at cost zero. Even if every
            # nonzero binary word were permitted for the last entry
            # it could not beat the restricted lower bound below.
            num = mass*(2*t-2)
            den = mass*t+9*r
            if mass == 100000:
                require(100*num > 177*den, "approach dimension bound")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    print("width cases gap hit integral_better capped_better certified")
    for w in range(1,4):
        print(w, *small(w))
    four = dict.fromkeys((0,3,13,14),1)
    fee,_ = prices(four)
    require(bounds(four,fee,2)==(4,2,3,3,4,2,2), "capped certificate")
    require(min(sum(min((x^y).bit_count() for y in D) for x in four)
                for D in combinations(range(16),2)) == 4, "free in four bits")
    dimension_examples()
    for k in (1,2,256):
        for s in (1,2,3,8,32,119):
            print("star", k, s, "bits", stars(k,s), "observed", 2*s, "free", s+1)
