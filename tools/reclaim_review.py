"""Audit 1-based in-place extra pairs on and off their training left.

No timer, machine access, raw model weights or mutation of the saved inputs.
Each bit in a Python integer is one row. Slot zero is the untouched origin.
"""
import argparse
from collections import Counter, defaultdict
from hashlib import sha256
from itertools import chain, combinations, islice, product
from struct import iter_unpack

from pair_ceiling import BITS, RAW, cases, decode
from pairs512_review import contrast, p4


PREFIX_SHA = "48a438a13582ee2b4e921214d84c09b38d61cdde7042673cef87175fe25b4861"


def raw_columns(frame, m):
    table = bytes([48, 49])+bytes([63])*254
    return [int(frame[64+j:64+128*m:128].translate(table)[::-1], 2)
            for j in range(128)]


def flip_planes(cols, center, m):
    full = (1 << m)-1
    return [v ^ (full if center >> j & 1 else 0) for j, v in enumerate(cols)]


def original(diff, base):
    old = [0]+list(diff)
    for a, b in base:
        u = old[a] & old[b]
        old[a] ^= u
        old[b] ^= u
        old.append(u)
    return old


def supports(base):
    masks = [0]+[1 << j for j in range(128)]
    for a, b in base:
        assert 1 <= a < b < len(masks) and not masks[a] & masks[b]
        masks.append(masks[a] | masks[b])
    return masks


def valid_layout(masks, commands):
    """Conditions on the *program*. Different left operands need a data check."""
    if not (129 <= len(masks) <= 256) or (commands and len(masks) != 256):
        return False
    written = set()
    for x, y, z in commands:
        if not (1 <= x < y < len(masks) and 1 <= z < len(masks)):
            return False
        if not written.isdisjoint((x,y,z)) or masks[x] & masks[y]:
            return False
        written.add(z)
    return True


def assignment(old, edges):
    remaining, hits = list(old), []
    for x, y in edges:
        u = remaining[x] & remaining[y]
        hits.append(u)
        remaining[x] ^= u
        remaining[y] ^= u
    return remaining, hits


def schedule(old, edges, allow_miss=False):
    """Use only old occurrence totals and the q per accepted pair.

    On a new input, explicitly drop every zero-use command before trying a new
    destination. The caller must not reuse a dead operand as a future source.
    """
    _, hits = assignment(old, edges)
    if not allow_miss:
        assert all(hits)
    free = sum(1 << j for j in range(1, len(old)) if not old[j])
    freq = [mask.bit_count() for mask in old]
    commands = []
    for (x, y), hit in zip(edges, hits, strict=True):
        q = hit.bit_count()
        if not q:
            continue
        for j in x, y:
            freq[j] -= q
            assert freq[j] >= 0
            if not freq[j]:
                free |= 1 << j
        if not free:
            break
        bit = free & -free
        free ^= bit
        commands.append((x, y, bit.bit_length()-1))
    return commands


def certified(old, commands):
    """Keep the ordinary assignment independent of physical writes.

    bad[i] is the full row set conflicting with write i. A first failure
    at i still permits the preceding i instructions on that same operand.
    """
    remaining, hits = assignment(old, [(x,y) for x,y,_ in commands])
    bad = [remaining[z] for _,_,z in commands]
    first = next((i for i,v in enumerate(bad) if v), len(commands))
    missing = 0
    for m in bad:
        missing |= m
    return first, missing, hits, bad


def physical(old, commands):
    """Check the destructive update, including a pre-write and post-consume test."""
    masks = old.copy()
    errors, hits = [], []
    for x, y, z in commands:
        both = masks[x] & masks[y]
        before = masks[z] ^ (both if z in (x, y) else 0)
        masks[x] ^= both
        masks[y] ^= both
        assert before == masks[z]
        errors.append(masks[z])
        hits.append(both)
        masks[z] = both
    return masks, errors, hits


def check_assignment(old, commands):
    first, conflict, hits, errors = certified(old, commands)
    masked, bad, actual = physical(old, commands)
    assert actual == hits and bad == errors
    before = sum(x.bit_count() for x in old)
    after = sum(x.bit_count() for x in masked)
    assert before-after == sum(x.bit_count() for x in hits+bad)
    if not conflict:
        # Decode every use of a physical destination, down to the original
        # old terms, including all selectors not produced by an addition.
        restored = masked.copy()
        for x, y, z in reversed(commands):
            parent = restored[z]
            restored[z] = 0
            assert not (restored[x] | restored[y]) & parent
            restored[x] |= parent
            restored[y] |= parent
        assert old == restored and first == len(commands)
    return masked, first, conflict, hits


def singletons(base, support, commands):
    """One binary input row for each old ID, including every written slot."""
    cols = [0]*128
    for j, mask in enumerate(support[1:]):
        while mask:
            bit = mask & -mask
            cols[bit.bit_length()-1] |= 1 << j
            mask ^= bit
    old = original(cols,base)
    assert old == [0]+[1 << j for j in range(len(support)-1)]
    _, _, hits, bad = certified(old, commands)
    assert not any(hits)
    assert bad == [1 << (z-1) for _,_,z in commands]


def transfer(old, commands):
    """Three policies on a new left, using no new candidate search."""
    _, first, conflict, hits = check_assignment(old, commands)
    prefix = commands[:first]
    _, _, miss, saved_prefix = check_assignment(old, prefix)
    assert not miss
    fixed_edges = [(x,y) for x,y,_ in commands]
    moved = schedule(old, fixed_edges, allow_miss=True)
    _, _, miss, saved_moved = check_assignment(old, moved)
    assert not miss
    counts = lambda values: sum(x.bit_count() for x in values)
    candidates = [x for x in hits if x]
    assert saved_moved == candidates[:len(moved)]
    assert counts(saved_prefix) <= counts(saved_moved) <= counts(hits)
    return Counter(cases=1, failures=int(bool(conflict)), bad_rows=conflict.bit_count(),
                   first=first, empty=int(first == 0), queries=len(commands),
                   missed=sum(not x for x in hits), original=counts(old),
                   ideal=counts(hits), prefix=counts(saved_prefix),
                   remap=counts(saved_moved), remap_full=int(counts(hits)==counts(saved_moved)))


def measure_blocks(old, commands, m, final):
    """Go/ARM block semantics. The miss path checks z, but need not store zero."""
    counts = Counter()
    if not commands:
        return counts
    for i in range(0, m, 32):
        local = [(x >> i) & 0xffffffff for x in old]
        for x, y, z in commands:
            use = local[x] & local[y]
            local[x] ^= use
            local[y] ^= use
            assert not local[z]
            if use:
                local[z] = use
                counts["hits"] += 1
        assert all(v == (p >> i) & 0xffffffff for v,p in zip(local,final,strict=True))
        counts["last"] += int(bool(use))
        counts["blocks"] += 1
        counts["tests"] += len(commands)
    counts["verify_scan"] = (7*counts["blocks"]+11*counts["tests"]
                             +5*counts["hits"]+counts["last"])
    return counts


def lists_from_columns(planes, m):
    result = [bytearray() for _ in range(m)]
    for j, plane in enumerate(planes):
        for i, byte in enumerate(plane.to_bytes((m+7)//8, "little")):
            for k in BITS[byte]:
                result[8*i+k].append(j)
    return result


def verify_value(frame, m, center, base, commands, final):
    """Replay the right table writes using the actual signed four-column answer."""
    pack = lambda r: sum(x << (20*i) for i,x in enumerate(r))
    at = 64+128*m
    right = [pack(row) for row in iter_unpack("<4b",frame[at:at+512])]
    bias = sum(x for j,x in enumerate(right) if center >> j & 1)
    table = [bias]+[-x if center >> j & 1 else x for j,x in enumerate(right)]
    for x,y in base:
        table.append(table[x]+table[y])
    for x,y,z in commands:
        table[z] = table[x]+table[y]
    rows = lists_from_columns(final,m)
    wanted = frame[at+512:at+512+16*m]
    for row, ref in zip(rows, iter_unpack("<4i",wanted),strict=True):
        assert bias+sum(table[j] for j in row) == pack(ref)
    return rows


def pair_contrast(widths):
    four, p4_bytes = p4(widths)
    c = contrast(widths)
    p3 = four+c["delta"]
    top3 = p3-c["short_top"]
    top4 = four-c["short_top"]-c["N2"]
    top4_bytes = p4_bytes+2*c["short_top"]-c["N2"]
    assert top3-top4 == 1+c["entry"]+c["read"]
    assert p4_bytes+c["size"]-top4_bytes == 4*c["read"]+widths.count(3)
    return Counter(four=four, three=p3, top3=top3, top4=top4, btop4=top4_bytes,
                   b4=p4_bytes, b3=p4_bytes+c["size"], entry=c["entry"],
                   words=c["read"], two=c["N2"], short=c["short_top"])


def table_cost(n):
    """Aligned bytecode. Excludes the branch which skips an empty program."""
    return 0 if not n else 13+35*(n//4)+(0,12,21,29)[n%4]


def check():
    # Singleton and overlap cases from exhaustive masks on four abstract IDs.
    checked = 0
    for z in (1,2,3,4):
        second = [v for v in range(1,5) if v != z][:2]
        for dest in (v for v in range(1,5) if v != z):
            code = [(1,2,z), (*second,dest)]
            for planes in product(range(4),repeat=4):
                old = [0]+list(planes)
                check_assignment(old,code)
                transfer(old,code)
                checked += 1
    # Examples that violate a structural invariant, independently of their hits.
    masks = supports([(1,j) for j in range(2,129)])
    assert valid_layout(masks, [(1,2,1),(3,4,2)])
    for program in ([(0,2,1)],[(2,2,4)],[(3,2,1)],[(1,2,0)],[(1,2,256)],
                    [(1,129,4)],[(1,2,1),(1,3,4)],[(1,2,1),(3,4,1)]):
        assert not valid_layout(masks, program)
    print("checked", checked, "abstract row-mask programs and the layout guards")


def bad_example():
    # 127 disjoint-in-time pairs occupy the whole old dictionary. Their two
    # columns are present only on their own 13 copies, so order is immaterial.
    base = list(islice(combinations(range(111,129), 2), 127))
    seed = [edge for edge in base for _ in range(13)]
    train = [(1,2),(3,)]*11+[(1,2)]+seed
    other = [(1,3),(2,)]*11+[(1,2)]+seed
    assert Counter(chain.from_iterable(train)) == Counter(chain.from_iterable(other))
    assert list(map(len,train)) == list(map(len,other))
    assert 2*max(Counter(chain.from_iterable(train)).values()) < len(train)
    offers = Counter(e for row in train for e in combinations(row,2))
    assert set(e for e,n in offers.items() if n==13)==set(base)
    assert [e for e,n in offers.items() if n==12]==[(1,2)]
    def convert(rows):
        cols = [0]*128
        for i, row in enumerate(rows):
            for j in row:
                cols[j-1] |= 1 << i
        return original(cols,base)
    a,b = convert(train), convert(other)
    code = schedule(a,[(1,2)])
    assert code == [(1,2,1)] and valid_layout(supports(base),code)
    s,_,bad,u = check_assignment(a,code)
    t,_,error,v = check_assignment(b,code)
    assert not bad and error.bit_count()==11 and u[0].bit_count()==12 and v[0].bit_count()==1
    assert list(map(len,lists_from_columns(s,len(train)))) == list(map(len,lists_from_columns(t,len(train))))
    # A dormant destination is not allowed, even when no operands coincide.
    miss = physical([0,0,0,1], [(1,2,3)])[1]
    assert miss == [1]
    print("same columns and widths, wrong output on 11 of", len(train), "rows")


def release_times(old, commands):
    """s[j] = earliest write to old slot j, or n+1 for a lasting old term."""
    live = old.copy()
    release = [0 if not p else len(commands)+1 for p in live]
    release[0] = len(commands)+1
    for i,(x,y,z) in enumerate(commands, 1):
        both = live[x] & live[y]
        assert both
        for j in x,y:
            live[j] ^= both
            if not live[j]:
                release[j] = i
        assert release[z] <= i
    return release


def line_plan(release, n, offset):
    """Minimize or maximize distinct 32 B lines read after table construction.

    Initial table entries remain in their own locations. Only destination
    choices may change. Offset counts 8 B slots before table[0] in its line.
    """
    line = [(j+offset)//4 for j in range(len(release))]
    mandatory = {line[j] for j,t in enumerate(release) if t>n}
    buckets = defaultdict(list)
    for j,t in enumerate(release):
        if t <= n:
            buckets[line[j]].append(t)
    optional = set(buckets)-mandatory
    start = sorted((t,j) for j,t in enumerate(release) if t<=n)
    # An optional line can provide only the number of slots released so far.
    # These are independent relaxations for each prefix. Take the strongest.
    extra_min = waste = 0
    for i in range(1, n+1):
        ready = Counter(line[j] for t,j in start if t <= i)
        shortage = i-sum(ready[j] for j in mandatory)
        limits = sorted((ready[j] for j in optional if ready[j]), reverse=True)
        waste = max(waste, i-len(limits))
        k = 0
        while shortage > 0:
            shortage -= limits[k]
            k += 1
        extra_min = max(k, extra_min)

    def place(maximize):
        active = set(mandatory)
        left, order = iter(start), []
        head = next(left, None)
        free = set()
        for i in range(1,n+1):
            while head and head[0] <= i:
                free.add(head[1])
                head = next(left, None)
            if maximize:
                j = min(free, key=lambda z:(line[z] in active,z))
            else:
                j = min(free, key=lambda z:(line[z] not in active,
                         -len(buckets[line[z]]),sorted(buckets[line[z]]),z))
            active.add(line[j])
            order.append(j)
            free.remove(j)
        return len(active), order

    least, tight = place(False)
    most, spread = place(True)
    assert least >= len(mandatory)+extra_min
    assert most == len(mandatory)+n-waste
    return len(mandatory)+extra_min, least, most, tight, spread



def check_lines():
    """Small matchings of destinations to release times, including both gaps."""
    from random import Random
    rng = Random(910512)
    # Valid release sequences. Each edge can be realized by a row containing
    # only those two IDs. The second example also ends with old slot 2 alive.
    examples = [
        ([(6,7),(7,9),(4,5),(5,8),(4,8),(1,8),(8,10)], (),
         [8,6,0,0,5,4,1,2,7,2,7,0], (2,3,2)),
        ([(8,9),(4,5),(4,6),(5,7),(1,2),(3,10)], (2,),
         [7,5,7,6,3,4,3,4,1,1,6,0], (2,3,3))
    ]

    def independent(release, n, offset):
        # Every possible set of occupied outputs after each step.
        possible = {0}
        for i in range(1,n+1):
            possible = {mask | 1 << j for mask in possible for j,t in enumerate(release)
                        if t <= i and not mask >> j & 1}
        counts = [len({(j+offset)//4 for j,t in enumerate(release) if t>n or mask>>j&1})
                  for mask in possible]
        low, near, far, *_ = line_plan(release,n,offset)
        assert low <= min(counts) <= near
        assert far == max(counts)
        return low, near, min(counts)

    for edges,single,expected,bounds in examples:
        old = [0]*12
        for i,pair in enumerate(edges):
            for j in pair:
                old[j] |= 1 << i
        for j in single:
            old[j] |= 1 << len(edges)
        code = schedule(old,edges)
        releases = release_times(old,code)
        assert releases == expected
        assert independent(releases,len(edges),0) == bounds
    checked = 0
    for _ in range(400):
        cap = rng.randint(3,12)
        n = rng.randint(1,cap-1)
        release = [n+1]+[rng.randint(0,n+1) for _ in range(cap-1)]
        # Make it schedulable, without assuming a particular graph.
        earliest = sorted(range(1,cap),key=release.__getitem__)[:n]
        for i,j in enumerate(earliest,1):
            release[j] = min(release[j],i)
        independent(release,n,rng.randrange(4))
        checked += 1
    print("checked", checked, "release sequences and both line counterexamples")


def layouts(old, commands, final):
    n = len(commands)
    times = release_times(old, commands)
    kept = sum(t>n for t in times)
    assert sum(bool(p) for p in final)+1 == kept+n
    result = Counter(active_before=1+sum(bool(x) for x in old), active=kept+n,
                     permanent=kept, alias=sum(z in (x,y) for x,y,z in commands))
    for skew in range(4):
        low, close, far, packed, scattered = line_plan(times,n,skew)
        live = {(j+skew)//4 for j,v in enumerate(final) if j==0 or v}
        assert low <= len(live) <= far
        for ordering, expected in ((packed,close),(scattered,far)):
            program = [(x,y,z) for (x,y,_),z in zip(commands,ordering,strict=True)]
            check, _, bad, _ = check_assignment(old, program)
            assert not bad and len({(j+skew)//4 for j,p in enumerate(check) if not j or p})==expected
        result.update(layouts=1, certified=int(low==close), gap=close-low)
        if not skew:
            result.update(lower=low, near=close, actual=len(live), far=far)
    return result


def load_frame(row, reference):
    m = int(row["m"])
    source = (RAW/(row["case"]+".pmm1")).read_bytes()
    offset = 64+128*m+512+((16*m+31)&~31)
    book = source[offset:offset+4*272]
    assert sha256(book).hexdigest() == row["recipe_sha"]
    assert sha256(source[64+128*m+512:64+128*m+512+16*m]).hexdigest()==row["answer"]
    center = int.from_bytes(book[546:562], "little")
    base = [(a+1,b+1) for a,b in iter_unpack("BB",book[562:562+2*book[544]])]
    data = raw_columns(source,m)
    old = original(flip_planes(data,center,m),base)
    original_cols, edges, *_ = decode(row, reference)
    assert old[1:] == original_cols
    return source, base, center, data, old, [(a+1,b+1) for a,b in edges]



def phase_charge(hist):
    """16-bit positions. Same per-row and per-group price as phase_values()."""
    groups = sum((c+255)//256 for c in hist.values())
    assert groups <= 255
    return (13 if groups else 0)+sum(
        c*((5,15,20,24)[t] if t<4 else 10+4*t+(t+3)//4)
        + ((c+255)//256)*(15 if t==0 else 12 if t<=3 else 13)
        for t,c in hist.items())


def frozen_dp(old, commands, m, brute=False):
    """Fixed physical writes, any new left. Charge only valid assigned rows.

    Between two stops k < j, emit precisely rows with deadlines in [k,j)
    at k. A final sentinel H+1 does not consume a command. The DP solves
    this latest-admissible policy, not arbitrary row packing.
    """
    from reclaim_limit import row_masks
    n = len(commands)
    allrows = (1 << m)-1
    assert 0 < m <= 32640
    _, conflicts, hits, bad = certified(old,commands)
    left, bins = allrows, []
    for mask in bad:
        bins.append(left & mask)
        left &= ~mask
    bins.append(left)
    assert left == (allrows ^ conflicts)
    # Table calls start on a 4-byte boundary. Each fragment can carry
    # its own padding. A two-stage stop is always 0 and H.
    # Do not throw away unpopulated deadlines: a nearby intermediate
    # stop can alter the group mix or instruction count at residue 1..3.
    nodes = list(range(n+2))
    widths = row_masks(old, allrows)
    cost, saved, used = {}, {}, {}
    inf = 10**16
    best = [(0,0,())]+[(inf,0,())]*(n+1)
    for k in nodes[:-1]:
        hist = Counter()
        for j in nodes[k+1:]:
            mask = bins[j-1]
            if mask:
                for t,v in widths.items():
                    if mask & v:
                        hist[t] += (mask & v).bit_count()
            charge = phase_charge(hist)
            cost[k,j] = charge+(table_cost(j-k) if j<=n else 0)
            saved[k,j] = sum(t*c for t,c in hist.items())
            used[k,j] = bool(charge)
            total,stages,path = best[k]
            cand = total+cost[k,j],stages+int(bool(charge)),path+(j,)
            if cand < best[j]:
                best[j] = cand
        if k<n:
            hybrid = defaultdict(int)
            for t,v in widths.items():
                if v & hits[k]:
                    assert t >= 1
                    hybrid[t-1] |= v & hits[k]
                if v & ~hits[k]:
                    hybrid[t] |= v & ~hits[k]
            widths = hybrid

    def evaluate(selected):
        path = (0,)+tuple(selected)+(n+1,)
        arcs = list(zip(path,path[1:]))
        return (sum(cost[i,j] for i,j in arcs),
                sum(used[i,j] for i,j in arcs),
                sum(saved[i,j] for i,j in arcs))

    value, stages, path = best[-1]
    assert path[-1] == n+1
    dynamic = evaluate(path[:-1])
    assert dynamic[:2] == (value,stages)
    if brute:
        assert n <= 10
        assert dynamic[:2] == min(evaluate([j+1 for j in range(n) if 1<<j & b])[:2]
                                  for b in range(1<<n))

    # Re-read the actual group, using only physical IDs available at its
    # chosen stop. Expand them and recover the old logical items row-wise.
    state = list(old)
    completed = 0
    total = 0
    start = 0
    for stop in path:
        rows = sum(bins[start:stop])
        assert not rows & completed
        completed |= rows
        masks = [x&rows for x in state]
        total += sum(v.bit_count() for v in masks)
        for x,y,z in reversed(commands[:start]):
            u = masks[z]
            masks[z] = 0
            assert not u & (masks[x]|masks[y])
            masks[x] |= u
            masks[y] |= u
        assert masks == [x&rows for x in old]
        for x,y,z in commands[start:stop]:
            u = state[x] & state[y]
            state[x] ^= u
            state[y] ^= u
            assert not (state[z] & ~completed)
            state[z] = u
        start = stop
    assert total == dynamic[2] and completed == allrows
    original = sum(x.bit_count() for x in old)
    old_cost = evaluate([])
    two = evaluate([n] if n else [])
    every = evaluate(range(1,n+1))
    assert old_cost[2] == original and dynamic[0] <= min(two[0],every[0],old_cost[0])
    return Counter(zero=old_cost[0],two=two[0],every=every[0],dp=dynamic[0],
                   two_gain=original-two[2],every_gain=original-every[2],
                   dp_gain=original-dynamic[2],two_stages=two[1],stages=stages,
                   dp_win=int(dynamic[0]<two[0]),two_loss=int(two[0]>old_cost[0]))


def test_transfer_dp():
    # All 32 subsets of these old terms, including rows with several
    # independent deadlines. No restriction to a seed that trained them.
    old = [0]+[sum((i>>j & 1)<<i for i in range(32)) for j in range(5)]
    tests = 0
    for z in (1,2,5):
        for other in (3,4):
            cmds = [(1,2,z),(3,4,other)]
            frozen_dp(old,cmds,32,True)
            tests += 1
    # Six independent merges and a mix of distinct and overlapping
    # deadline sets. Compare all possible stop sets with the DP.
    state = [0]+[sum(((i*i+37*j+i*j)>>j & 1)<<i for i in range(101))
                 for j in range(1,13)]
    for bits in range(64):
        cmds = [(1+2*j,2+2*j,1+2*j+(bits>>j&1)) for j in range(6)]
        frozen_dp(state,cmds,101,True)
        tests += 1
    print("frozen-dp",tests)


def changed_inputs(row, cols, center, base, program, stages=False):
    """Change exactly one bit in each row, rotate columns, or borrow matching cases."""
    name = row["source"]
    m = int(row["m"])
    toggles = [0]*128
    for i in range(m):
        toggles[(17*i+3)%128] |= 1 << i
    variants = {"one": [x^t for x,t in zip(cols,toggles)], "rotate": cols[-1:]+cols[:-1]}
    if name.startswith(("corpus-mnist-","a32-columns-")):
        other = ("a32-columns-" if name.startswith("corpus-") else "corpus-mnist-")+name[-1]
        other_frame = (RAW/f"pairs512-{other}.pmm1").read_bytes()
        variants["borrow"] = raw_columns(other_frame,m)
    for tag,target in variants.items():
        old = original(flip_planes(target,center,m), base)
        result = transfer(old,program)
        if stages:
            result.update(frozen_dp(old,program,m))
        yield tag, result


def fixtures(verbose, stages=False):
    import csv
    from pathlib import Path
    directory = Path(__file__).resolve().parents[1]/"results/row-order/reclaim"
    with (directory/"programs.csv").open() as stream:
        frozen = {r["source"]:r for r in csv.DictReader(stream)}
    digest = sha256()
    groups, run, before, after, alloc, changed = [defaultdict(Counter) for _ in range(6)]
    for row, reference in cases():
        key = row["case"]
        ref = frozen[key]
        m = int(row["m"])
        frame, base, center, cols, old, edges = load_frame(row,reference)
        support = supports(base)
        program = schedule(old,edges)
        assert valid_layout(support,program)
        n = len(program)
        packed = bytes(chain.from_iterable(program))
        assert packed.hex()==ref["hex"] and n==int(ref["count"])
        digest.update(packed)
        singletons(base,support,program)
        final, first, conflict, hits = check_assignment(old,program)
        assert first==n and not conflict and all(v.bit_count()>=11 for v in hits)
        raw = lists_from_columns(old,m)
        output = verify_value(frame,m,center,base,program,final)
        old_widths = bytes(map(len,raw))
        new_widths = bytes(map(len,output))
        assert sum(old_widths)==int(ref["before"]) and sum(new_widths)==int(ref["after"])
        old_cost = pair_contrast(old_widths)
        new_cost = pair_contrast(new_widths)
        stats = Counter(cases=1,m=m,active=int(n>0),pairs=n,total=sum(old_widths),
                        reused=sum(new_widths), right=table_cost(n), padding=4*((3*n+3)//4))
        layout = layouts(old,program,final)
        block = measure_blocks(old,program,m,final)
        band = row["band"]
        if band.startswith("piece"):
            band = "pieces"
        elif band not in ("public","columns"):
            band = "other"
        for tag in (band,"all"):
            groups[tag].update(stats)
            run[tag].update(block)
            alloc[tag].update(layout)
            before[tag].update(old_cost)
            after[tag].update(new_cost)
        if n:
            for action, result in changed_inputs(row,cols,center,base,program,stages):
                result.update(m=m)
                changed[action].update(result)
                if verbose:
                    print("transfer",action,key,dict(result))
        if verbose:
            print("program",key,n,sha256(packed).hexdigest(),dict(layout))
    print("program-sha256", digest.hexdigest())
    assert digest.hexdigest()==PREFIX_SHA
    for tag in groups:
        print(tag, "cases",dict(groups[tag]))
        print(tag, "masks",dict(run[tag]))
        print(tag, "old",dict(before[tag]))
        print(tag, "new",dict(after[tag]))
        print(tag, "slots",dict(alloc[tag]))
    for action,result in changed.items():
        print("transfer",action,dict(result))


if __name__ == "__main__":
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    parser.add_argument("--fixtures", action="store_true")
    parser.add_argument("--verbose", action="store_true")
    parser.add_argument("--stages", action="store_true")
    options = parser.parse_args()
    if options.check or not options.fixtures:
        check()
        bad_example()
        check_lines()
        test_transfer_dp()
    if options.fixtures:
        fixtures(options.verbose, options.stages)
