"""Exhaust the two analytically guaranteed alphabets without numeric B values."""

from itertools import combinations

def ensure(ok, message):
    if not ok:
        raise AssertionError(message)


def rooted():
    # Deterministic preorder with long nested chains and branch points
    # several levels below their ancestors. No child has size above 64.
    parent, last, masks = [0], [0]*256, [0]*256

    def descend(p, n, layer):
        if n == 0:
            return
        i = len(parent)
        parent.append(p)
        split = (n-1)//3 if layer % 3 != 1 else 0
        descend(i, split, layer+1)
        descend(i, n-1-split, layer+1)
        last[i] = len(parent)-1
        masks[i] = (1 << (last[i]+1))-(1 << i)

    descend(0, 64, 0)
    descend(0, 63, 0)
    unique = {m: j for j, m in enumerate(masks) if m.bit_count() == 1}
    nxt = 128
    for i in range(128):
        if 1 << i not in unique:
            unique[1 << i] = nxt
            masks[nxt] = 1 << i
            nxt += 1
    ensure(len(parent) == 128 and nxt <= 255 and masks[255] == 0, "table budget")
    return parent, last, masks, [unique[1 << i] for i in range(128)]


def slot_order(plus, minus):
    if len(minus) == 2:
        return minus[0], plus[0], minus[1]
    if minus:
        return plus[0], minus[0], plus[1] if len(plus) == 2 else 0
    middle, x, y = sorted(plus+[0]*(3-len(plus)))
    return x, middle, y


def check_words(parent, last, masks, single, star):
    count = overlap = empty = 0
    degrees = [0]+[1]*127
    for p in parent[1:]:
        degrees[p] += 1
    cases = [0, 0, 0]
    for width in range(4):
        for picks in combinations(range(0 if star else 1, 128), width):
            q = 0
            plus, minus = [], []
            for i in picks:
                if star:
                    plus.append(single[i])
                    q |= 1 << i
                else:
                    (minus if q >> parent[i] & 1 else plus).append(i)
                    q ^= masks[i]
            if star:
                # Sum degrees minus twice the selected internal edges.
                border = sum(degrees[i]-2*(i != 0 and q >> parent[i] & 1) for i in picks)
                overlap += 2*int(border <= 3)
            else:
                overlap += 2*int(min(q.bit_count(), 128-q.bit_count()) <= 3)
            x, b, y = slot_order(plus, minus)
            cases[len(minus)] += 2
            if not picks:
                empty += 1
            for h in (0, 1):
                a, c = min(x, y), max(x, y)
                if not h:
                    a, c = c, a
                elif not picks:
                    c = 255
                low, high = min(a, c), max(a, c)
                # Integer addition of the three power-of-two masks is
                # evaluated only after recording their plus/minus roles.
                mid, left, right = masks[b], masks[a], masks[c]
                if b > low:
                    ensure((left & right) & ~mid == 0 and mid & ~(left | right) == 0,
                           "subtracted set must include the intersection and stay inside the union")
                    decoded = left+right-mid
                elif b < low and high <= last[b]:
                    ensure((left & right) == 0 and (left | right) & ~mid == 0,
                           "two negatives must be inside one positive")
                    decoded = mid-left-right
                else:
                    ensure(not (left & right or left & mid or right & mid), "overlap")
                    decoded = left+mid+right
                ensure(decoded == q and int(a < c) == h, "wrong support or polarity")
                count += 1
    ensure(empty == 1, "empty")
    return count, overlap, cases


if __name__ == "__main__":
    tree, end, table, ids = rooted()
    a, overlap_a, kinds = check_words(tree, end, table, ids, False)
    b, overlap_b, _ = check_words(tree, end, table, ids, True)
    ensure(a == 683008 and b == 699266 and overlap_a == overlap_b and min(kinds) > 0,
           "alphabet count")
    print("tree", a, "star", b, "overlap", overlap_a, "union", a+b-overlap_a,
          "tree negative counts", *kinds)
