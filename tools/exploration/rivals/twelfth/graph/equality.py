"""固定先頭の3+3証人下限での等号条件を調べる。打切りは保留。

標準では後半の枠数を各群190に制限した実表長2032を先に調べる。
不成立なら枠の制限を外し、3+3用の純粋な追加項数だけを調べる。
"""
from argparse import ArgumentParser
from pathlib import Path
from collections import Counter
from itertools import combinations
from bound2036 import candidates, packing
from pair_switch import start
from trim_table import compact, check


def bits(mask):
    while mask:
        b = mask & -mask
        yield b.bit_length()-1
        mask ^= b


def bitset(items):
    return sum(1 << i for i in items)


def simplify(ways, allowed):
    all_clauses = {bitset(cols) & allowed for cols in ways.values()}
    # 真部分集合が既に必要なら、それを含む行は自動的に満たされる。
    keep = []
    containing = {}
    for clause in sorted(all_clauses, key=lambda x: (x.bit_count(), x)):
        if any(old & clause == old for c in bits(clause) for old in containing.get(c, ())):
            continue
        keep.append(clause)
        if clause:
            c = next(bits(clause))
            containing.setdefault(c, []).append(clause)
    return keep


class Solver:
    def __init__(self, ways, witnesses, preferred, cap, limit):
        self.block = [bitset(ways[z]) for z in sorted(witnesses)]
        self.owner = {c: i for i, w in enumerate(self.block) for c in bits(w)}
        self.all = bitset(self.owner)
        assert sum(w.bit_count() for w in self.block) == self.all.bit_count()
        self.clauses = simplify(ways, self.all)
        self.preferred = preferred
        self.cap = cap
        self.limit = limit
        self.nodes = 0
        self.frequency = Counter(c for r in self.clauses for c in bits(r))
        self.labels = [((1 << 165)-1) << (165*g) for g in range(8)]

    def walk(self, possible):
        if self.nodes >= self.limit:
            return None
        self.nodes += 1
        while True:
            domain = [possible & w for w in self.block]
            if not all(domain):
                return False
            forced = sum(d for d in domain if d & (d-1) == 0)
            new = possible
            active = []
            for row in self.clauses:
                if row & forced:
                    continue
                avail = row & possible
                if not avail:
                    return False
                j = self.owner[next(bits(avail))]
                if not avail & ~self.block[j]:
                    # 全候補が同じ証人なら、その証人の選択肢を行の候補に絞る。
                    new &= ~self.block[j] | avail
                else:
                    active.append(avail)
            if self.cap is not None:
                for cap, lab in zip(self.cap, self.labels):
                    required = sum(not d & ~lab for d in domain)
                    offered = sum(bool(d & lab) for d in domain)
                    if required > cap or offered < cap:
                        return False
                    if required == cap:
                        for d in domain:
                            if d & ~lab:
                                new &= ~(d & lab)
                    if offered == cap:
                        for d in domain:
                            if d & lab:
                                new &= ~d | lab
            if new == possible:
                break
            possible = new

        def priority(c):
            return (int(c in self.preferred), self.frequency[c], -c)
        picked = [max(bits(d), key=priority) for d in domain]
        word = bitset(picked)
        bad = [r for r in active if not r & word]
        if bad:
            alternatives = min(bad, key=int.bit_count)
        elif self.cap is not None:
            alternatives = 0
            for lab, cap in zip(self.labels, self.cap):
                if (word & lab).bit_count() > cap:
                    # 必ずどれかの証人をこの群から別群へ移す必要がある。
                    alternatives = sum(d & ~lab for d, c in zip(domain, picked) if (1 << c) & lab)
                    if not alternatives:
                        return False
                    break
            if not alternatives:
                return word
        else:
            return word
        # 各枝で対象の1項を強制。前の枝の候補を外すことで重複を避ける。
        for c in sorted(bits(alternatives), key=priority, reverse=True):
            result = self.walk(possible & (~self.block[self.owner[c]] | (1 << c)))
            if result is None or result is not False:
                return result
            possible &= ~(1 << c)
        return False


def main():
    parser = ArgumentParser()
    parser.add_argument('fixed', nargs='?', default=Path(__file__).resolve().parents[1]/"modes/fixed2048.py")
    parser.add_argument('--limit', type=int, default=100)
    args = parser.parse_args()
    prefix, old = start(args.fixed)
    ways = candidates(prefix)
    witnesses = packing(ways)
    assert len(witnesses) == 354
    lo = (1 << 11)-1
    mixed = [{x for x in row if x & lo and x >> 11} for row in old]
    cap = [190-len(row) for row in mixed]
    assert sum(cap) == len(witnesses)
    triples = [sum(1 << j for j in t) for t in combinations(range(11), 3)]
    def decode(c):
        g, i = divmod(c, 165)
        return g, triples[i] << (11*(1-g//4))
    preferred = {c for c in range(8*165) if decode(c)[1] in old[c//165]}
    assert len(preferred) == 355
    for limits in (cap, None):
        search = Solver(ways, witnesses, preferred, limits, args.limit)
        answer = search.walk(search.all)
        print('群別上限、簡約後の行数、節点数', limits, len(search.clauses), search.nodes)
        if answer is None:
            print('保留')
            continue
        if answer is False:
            print('354件の等号不可')
            continue
        chosen = set(bits(answer))
        assert len(chosen) == len(witnesses)
        assert all(chosen & set(columns) for columns in ways.values())
        rows = [set(r) for r in mixed]
        for c in chosen:
            g, t = decode(c)
            rows[g].add(t)
        print('等号可、各群の後半件数', list(map(len, rows)))
        if max(map(len, rows)) <= 192:
            print('2036から除外', [decode(c) for c in sorted(preferred-chosen)])
            print('2036から追加', [decode(c) for c in sorted(chosen-preferred)])
            cells, perm = compact(prefix, rows)
            print('置換', perm)
            check(cells)
        if limits is not None:
            break


if __name__ == '__main__':
    main()
