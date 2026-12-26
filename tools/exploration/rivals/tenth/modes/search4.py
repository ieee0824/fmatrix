"""4×128 への細分化。各群に対応する右窓は512以下。"""
from random import Random
import sys
from search import S, F, W, K, by_s, forced, opts, members


def split4(rng):
    # 9の倍数以外の項目は1×6,4×1,12×2のみ。
    labels = [-1] * len(S)
    singles = [i for i,s in enumerate(S) if W[s] == 1]
    rng.shuffle(singles)
    for k, i in enumerate(singles):
        labels[i] = k // 2
    for i,s in enumerate(S):
        if W[s] in (4, 12):
            labels[i] = 3
    for group in (3, 0, 1, 2):
        need = 127 if group == 3 else 128
        need -= sum(W[x] for x in members(labels, group))
        choices = [i for i,side in enumerate(labels) if side == -1]
        rng.shuffle(choices)
        paths = {0: 0}
        for i in choices:
            for base, old in tuple(paths.items()):
                new = base + W[S[i]]
                if new <= need and new not in paths:
                    paths[new] = old | (1 << i)
            if need in paths:
                break
        if need not in paths:
            return split4(rng)
        for i in choices:
            if (paths[need] >> i) & 1:
                labels[i] = group
    assert -1 not in labels
    return labels


def cover4(color, rng):
    masks = [0] * (4*K)
    for i, offers in enumerate(by_s):
        start = color[i] * K
        for j, bits in offers:
            masks[start+j] |= bits
    todo, used = (1 << len(opts)) - 1, [0] * 4
    picked = set()

    def add(t):
        nonlocal todo
        if t not in picked:
            used[t // K] += W[F[t % K]]
            picked.add(t)
            todo &= ~masks[t]

    for i,j in forced:
        add(color[i] * K + j)
    while todo:
        best, arg = 0, None
        for j, m in enumerate(masks):
            gain = (todo & m).bit_count()
            if not gain:
                continue
            cost = W[F[j % K]]
            penalty = (1 + (used[j // K]/400)**3) * (10 if used[j // K]+cost > 512 else 1)
            score = gain * rng.uniform(0.94, 1.06) / (cost * penalty)
            if score > best:
                best, arg = score, j
        assert arg is not None
        add(arg)
    for j in sorted(picked, key=lambda k: W[F[k % K]], reverse=True):
        remaining = masks[j]
        for k in picked:
            if j != k:
                remaining &= ~masks[k]
                if not remaining:
                    break
        if not remaining:
            used[j // K] -= W[F[j % K]]
            picked.remove(j)
    return used, [{F[j % K] for j in picked if j // K == i} for i in range(4)]


def main(rounds=20, seed=711):
    rng = Random(seed)
    best = 10000
    for k in range(rounds):
        color = split4(rng)
        used, R = cover4(color, rng)
        if max(used) < best:
            best, bestarg = max(used), (color, R)
            print('trial', k, 'used', used, flush=True)
    color, R = bestarg
    for i in range(4):
        for what, items in [('S', members(color, i)), ('R', R[i])]:
            print(what + str(i), sum(W[t] for t in items), *sorted(items))
    for choices in opts:
        assert any(F[j] in R[color[i]] for i,j in choices)


if __name__ == '__main__':
    main(*map(int, sys.argv[1:]))
