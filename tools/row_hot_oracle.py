"""Independent Counter oracle for experiments/2026-12-28-zero-hot.md.

Each input integer is one row after projecting out unused columns. Bit zero
is the first column. Output parts are half-open intervals in this order.
"""

from collections import Counter
from itertools import combinations


class _Part:
    def __init__(self, start, end, counts, m):
        self.start = start
        self.end = end
        self.support = len(counts)
        self.q = min(256, self.support)
        self.rare = sum(sorted(counts.values(), reverse=True)[256:]) if self.support > 256 else 0
        self.positive = self.negative = 0
        self.exact = self.rare == 0
        self.fee = 6 * m + (12 * ((end - start + 7) // 8) + 1) * self.q + 24 * self.rare

    def evaluate(self, words):
        # Recount the few selected intervals instead of storing all histograms.
        assert not self.exact
        mask = (1 << (self.end - self.start)) - 1
        counts = Counter((x >> self.start) & mask for x in words)
        ranked = sorted(counts, key=lambda x: (-counts[x], x))
        hot = ranked[:256]
        for x in ranked[256:]:
            # min keeps the first matching rank, including distance ties.
            y = min(hot, key=lambda candidate: (x ^ candidate).bit_count())
            self.positive += counts[x] * (x & ~y).bit_count()
            self.negative += counts[x] * (y & ~x).bit_count()
        self.fee += 24 * (self.positive + self.negative - self.rare)
        self.exact = True

    def result(self):
        assert self.exact
        return dict(start=self.start, end=self.end, q=self.q, support=self.support,
                    positive=self.positive, negative=self.negative, rare=self.rare)


def _paths(incoming, price_only):
    # One best path per exact part count and endpoint. Starts are ascending,
    # so the first tie has the longest rightmost part. Its prefix is optimal
    # with the same tie rule by induction.
    width = len(incoming) - 1
    prev = [None] * (width + 1)
    prev[0] = (0, ())
    best = None
    for count in range(1, min(width, 16) + 1):
        curr = [None] * (width + 1)
        for end in range(count, width + 1):
            winner = None
            for part in incoming[end]:
                prefix = prev[part.start]
                if prefix is None or (price_only and part.rare):
                    continue
                fee = prefix[0] + part.fee
                if winner is None or fee < winner[0]:
                    winner = (fee, prefix[1] + (part,))
            curr[end] = winner
        if curr[width] is not None and (best is None or curr[width][0] < best[0]):
            best = curr[width]
        prev = curr
    if best is None:
        raise ValueError("no partition into at most 16 parts")
    return best


def _rank(path):
    return (sum(p.fee for p in path), len(path),
            tuple(p.start - p.end for p in reversed(path)))


def _report(path, lower, rounds, evaluated):
    return dict(fee=sum(p.fee for p in path), lower=lower, rounds=rounds,
                evaluated=evaluated, parts=[p.result() for p in path])


def solve(words: list[int]) -> dict:
    """Return price, once, four and proof for projected nonnegative row masks."""
    if not words or min(words) < 0:
        raise ValueError("expected a nonempty list of nonnegative masks")
    width = max(1, max(words).bit_length())
    incoming = [[] for _ in range(width + 1)]
    for start in range(width):
        shifted = [x >> start for x in words]
        for end in range(start + 1, width + 1):
            mask = (1 << (end - start)) - 1
            counts = Counter(x & mask for x in shifted)
            if len(counts) > 768:
                break  # Extending an interval can only increase support.
            incoming[end].append(_Part(start, end, counts, len(words)))

    price, incumbent = _paths(incoming, True)
    result = {"price": _report(incumbent, price, 0, 0)}
    rounds = evaluated = 0
    while True:
        lower, path = _paths(incoming, False)
        pending = [p for p in path if not p.exact]
        if not pending:
            for mode in ("once", "four", "proof"):
                if mode not in result:
                    result[mode] = _report(path, lower, rounds, evaluated)
            return result
        # At a budget boundary this is the extra lower-bound DP. Keep its
        # result for the next budget even if its fee ties the incumbent's.
        if rounds in (1, 4):
            mode = "once" if rounds == 1 else "four"
            result[mode] = _report(incumbent, lower, rounds, evaluated)
        for part in pending:
            part.evaluate(words)
        rounds += 1
        evaluated += len(pending)
        if _rank(path) < _rank(incumbent):
            incumbent = path


def _brute(words):
    """Tiny inputs only. Price all intervals up front and enumerate all cuts."""
    width = max(1, max(words).bit_length())
    assert width <= 20
    table = {}
    for left in range(width):
        for right in range(left + 1, width + 1):
            freq = {}
            for x in words:
                v = (x % (1 << right)) >> left
                freq[v] = freq.get(v, 0) + 1
            if len(freq) > 768:
                continue
            hot = sorted(freq, key=lambda x: (-freq[x], x))[:256]
            pos = neg = rare = 0
            for x in freq.keys() - set(hot):
                dist, _, y = min(((x ^ y).bit_count(), -freq[y], y) for y in hot)
                net = x.bit_count() - y.bit_count()
                pos += freq[x] * ((dist + net) // 2)
                neg += freq[x] * ((dist - net) // 2)
                rare += freq[x]
            table[left, right] = dict(start=left, end=right, q=len(hot),
                                      support=len(freq), positive=pos, negative=neg, rare=rare)

    unknown = {e for e, p in table.items() if p["rare"]}

    def rank(path, pending=()):
        cost = 6 * len(words) * len(path)
        for edge in path:
            p = table[edge]
            cost += (13 + 12 * ((edge[1] - edge[0] - 1) // 8)) * p["q"]
            cost += 24 * (p["rare"] if edge in pending else p["positive"] + p["negative"])
        # With endpoints compared right-to-left, smaller starts win.
        return cost, len(path), tuple(s for s, _ in reversed(path))

    # Exhaust all cuts that can possibly tie the trivial byte partition.
    # The scan alone costs 6*m per part, even under the optimistic prices.
    byte_plan = tuple((i, min(i + 8, width)) for i in range(0, width, 8))
    limit = min(16, width, rank(byte_plan)[0] // (6 * len(words)))
    paths = []
    for count in range(1, limit + 1):
        for cuts in combinations(range(1, width), count - 1):
            bounds = (0, *cuts, width)
            path = tuple(zip(bounds, bounds[1:]))
            if all(e in table for e in path):
                paths.append(path)
    initial = min((p for p in paths if unknown.isdisjoint(p)), key=rank)
    result = {}
    for name, budget in (("price", 0), ("once", 1), ("four", 4), ("proof", len(unknown))):
        best = initial
        rounds = 0
        pending = set(unknown)
        lower = rank(initial)[0]
        while name != "price":
            path = min(paths, key=lambda p: rank(p, pending))
            lower = rank(path, pending)[0]
            if pending.isdisjoint(path):
                best = path
                break
            if rounds == budget:
                break
            pending.difference_update(path)
            rounds += 1
            best = min(best, path, key=rank)
        result[name] = dict(fee=rank(best)[0], lower=lower, rounds=rounds,
                            evaluated=len(unknown - pending), parts=[table[e] for e in best])
    assert result["proof"]["fee"] == min(map(rank, paths))[0]
    return result


def _check():
    def check(words):
        got = solve(words)
        assert got == _brute(words), (got, _brute(words))
        return got

    check([0, 0, 0])
    check(list(range(256)))
    assert check(list(range(512)))["price"]["parts"][-1]["start"] == 4
    # Lower fee ties price exactly. The one-table candidate still needs a round.
    tie = check(list(range(256)) * 3 + [256, 272] + [0] * 231)
    assert tie["proof"]["fee"] == tie["price"]["fee"]
    assert tie["proof"]["rounds"] == len(tie["proof"]["parts"]) == 1
    # Equal distance. Frequency first, then numerical order.
    rows = (list(range(1, 256)) + [259]) * 6 + [256]
    for extra, expected in (([], (1, 1)), ([259], (0, 2))):
        part = check(rows + extra)["proof"]["parts"][0]
        assert (part["positive"], part["negative"]) == expected
    edge = list(range(256)) * 20 + list(range(256, 768))
    assert check(edge)["proof"]["parts"][0]["support"] == 768
    assert len(check(edge + [768])["proof"]["parts"]) >= 2
    # Eight-periodic hot words, with an inverted middle byte for the rare
    # ones. Several two-part paths underestimate the cost by many bit flips.
    hot = [(x * 0x10101) & 0xfffff for x in range(256)]
    slow = check(hot * 5 + [x ^ 0xff00 for x in hot[:140]])
    assert [slow[s]["rounds"] for s in ("once", "four", "proof")] == [1, 4, 9]
    assert slow["four"]["lower"] < slow["proof"]["fee"]
    # Two unknown parts in the same winning path count as one round.
    code = [x | ((x & 3) << 8) for x in range(256)]
    pairs = [x | (code[i ^ j] << 10) for i, x in enumerate(code) for j in range(16)]
    both = check(pairs + [256 | (256 << 10)])["proof"]
    assert (both["rounds"], both["evaluated"]) == (1, 2)
    print("row_hot_oracle: OK")


if __name__ == "__main__":
    import argparse

    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true")
    if parser.parse_args().check:
        _check()
