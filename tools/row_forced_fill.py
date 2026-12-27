"""Pair-forced saturation for fixed row classes. See docs/FORCED_FILL.md."""

from argparse import ArgumentParser
from collections import Counter
from dataclasses import dataclass
from functools import reduce
from itertools import combinations, combinations_with_replacement, product
from operator import and_


def _require(ok, why):
    if not ok:
        raise AssertionError(why)


@dataclass(frozen=True)
class Group:
    common: int
    free: int
    words: frozenset


@dataclass(frozen=True)
class Fill:
    """A proof of impossibility has count zero. None means undecided."""
    pivot: int
    partner: int | None
    candidates: int
    survivors: int
    count: int
    prototypes: tuple = ()
    dictionary: tuple = ()
    addresses: tuple = ()


def _prepare(classes, capacity, required):
    if not classes or capacity < 1:
        raise ValueError("need at least one class and positive capacity")
    if required is None:
        required = [0] * len(classes)
    if len(classes) != len(required):
        raise ValueError("wrong number of mandatory masks")
    groups = []
    for rows, must in zip(classes, required):
        if not rows or must < 0 or min(rows) < 0:
            raise ValueError("need nonempty classes and nonnegative masks")
        common = reduce(and_, rows)
        if must & ~common:
            raise ValueError("mandatory bits must occur in every row of their class")
        words = set()
        for row in rows:
            words.add(row ^ common)
            if len(words) > capacity:
                break
        groups.append(Group(common, common ^ must, frozenset(words)))
    return groups


def _vote(group, word):
    t = word & group.common
    if t & ~group.free or (word ^ t) not in group.words:
        return None
    return t


def _votes(group, dictionary):
    counts = Counter()
    for word in dictionary:
        t = _vote(group, word)
        if t is not None:
            counts[t] += 1
    return counts


def _probe(pivot, group, spare, limit):
    """Return b -> choices of a. An empty map proves infeasibility."""
    n = len(group.words)
    need = n - spare
    if need <= 0:
        return None  # disjoint placements are outside this test
    tags = Counter(r & pivot.free for r in group.words)
    tags = [b for b, freq in tags.items() if freq >= need]
    if limit is not None and len(tags) > limit:
        return None
    choices = {}
    for b in tags:
        # b is disjoint from group.common, so the vote is the relative a.
        hits = _votes(group, (d | b for d in pivot.words))
        if max(hits.values(), default=0) > need:
            return None  # this pair can fit without saturating the dictionary
        aa = [a for a, h in hits.items() if h == need]
        if aa:
            choices[b] = aa
    count = sum(map(len, choices.values()))
    if limit is not None and n*count > limit*limit*len(pivot.words):
        return None
    return choices


def _new_full(group, base, extra):
    """Count shifts that acquire their last vote inside this extension."""
    size = len(group.words)
    deltas = {}
    gained = 0
    for word in extra:
        t = _vote(group, word)
        if t is not None:
            deltas[t] = deltas.get(t, 0) + 1
            gained += int(base[t] + deltas[t] == size)
    return gained


def _materialize(classes, groups, dictionary):
    lookup = {word: i for i, word in enumerate(dictionary)}
    prototypes, addresses = [], []
    for rows, group in zip(classes, groups):
        votes = _votes(group, dictionary)
        t = min(t for t, n in votes.items() if n == len(group.words))
        p = group.common ^ t
        prototypes.append(p)
        addresses.append(tuple(lookup[row ^ p] for row in rows))
    return tuple(prototypes), tuple(dictionary), tuple(addresses)


def _filter(classes, groups, pi, wi, choices, spare):
    # All candidates in a block share their entire base. Only the chosen
    # dictionary will be scanned again to construct a concrete assignment.
    witness = None
    count = survivors = candidates = 0
    for b, aa in choices.items():
        base = {d | b for d in groups[pi].words}
        extras = []
        seen = set()
        for a in aa:
            extra = ({r | a for r in groups[wi].words} - base
                     if wi is not None else set())
            _require(len(extra) == spare and seen.isdisjoint(extra), "extension blocks")
            seen.update(extra)
            extras.append(extra)
        candidates += len(extras)
        ways = [1] * len(extras)
        for group in groups:
            hits = _votes(group, base)
            full = sum(n == len(group.words) for n in hits.values())
            for k, extra in enumerate(extras):
                if ways[k]:
                    ways[k] *= full + _new_full(group, hits, extra)
        for extra, number in zip(extras, ways):
            if number:
                if witness is None:
                    witness = base | extra
                survivors += 1
                count += number
    if witness is None:
        return Fill(pi, wi, candidates, 0, 0)
    free = reduce(and_, (g.free for g in groups))
    count <<= free.bit_count()
    return Fill(pi, wi, candidates, survivors, count, *_materialize(classes, groups, witness))


def forced_fill(classes, capacity, required=None, *, limit=2):
    """Find a forced pair involving one largest class, then test all classes.

    Return a Fill with a witness and its total assignment count if possible,
    a Fill with count 0 if proven impossible, or None when this test does not
    decide. The default bounds the work per class. limit=None removes the
    work guards but still requires a pair with positive forced overlap.
    """
    if limit is not None and limit < 1:
        raise ValueError("limit must be positive or None")
    groups = _prepare(classes, capacity, required)
    pi = max(range(len(groups)), key=lambda i: len(groups[i].words))
    spare = capacity - len(groups[pi].words)
    if spare < 0:
        return Fill(pi, None, 0, 0, 0)
    if spare == 0:
        return _filter(classes, groups, pi, None, {0: [0]}, 0)
    for wi, group in enumerate(groups):
        if wi == pi:
            continue
        choices = _probe(groups[pi], group, spare, limit)
        if choices is not None:
            return _filter(classes, groups, pi, wi, choices, spare)
    return None


def _check_witness(classes, capacity, required, result):
    _require(result.count > 0 and len(result.dictionary) == capacity, "not saturated")
    used = set()
    for rows, must, p, ids in zip(classes, required, result.prototypes,
                                 result.addresses, strict=True):
        _require(p & must == must, "missing mandatory bits")
        for row, j in zip(rows, ids, strict=True):
            word = result.dictionary[j]
            _require(not word & p and word + p == row, "bad row")
            used.add(word)
    _require(used == set(result.dictionary) and len(used) == capacity, "unused word")


def _brute(classes, capacity, required):
    """Enumerate original prototype choices, with no shift or voting logic."""
    width = max(max(rows) for rows in classes).bit_length()
    options = [[{row - p for row in rows} for p in range(1 << width)
                if p & must == must and all(p & row == p for row in rows)]
               for rows, must in zip(classes, required)]
    pi = max(range(len(classes)), key=lambda i: len(set(classes[i])))
    spare = capacity - len(set(classes[pi]))
    forced = guaranteed = spare <= 0
    if spare > 0:
        for wi, group in enumerate(classes):
            if wi == pi or len(set(group)) <= spare:
                continue
            best = min(len(u | v) for u, v in product(options[pi], options[wi]))
            if best >= capacity:
                forced = True
                if len(set(group)) >= 2 * spare:
                    guaranteed = True
                    break
    dictionaries = set()
    count = 0
    for parts in product(*options):
        words = set().union(*parts)
        if len(words) <= capacity:
            count += 1
            common = reduce(and_, words)
            dictionaries.add(frozenset(d ^ common for d in words))
    return forced, count, len(dictionaries), guaranteed


def _compare(classes, capacity, required, stats):
    forced, count, survivors, guaranteed = _brute(classes, capacity, required)
    result = forced_fill(classes, capacity, required, limit=None)
    _require((result is not None) == forced, ("discovery", classes, capacity, required))
    budgeted = forced_fill(classes, capacity, required)
    _require(not guaranteed or budgeted is not None, ("budget", classes, capacity, required))
    for key, outcome in (("unlimited", result), ("default", budgeted)):
        if outcome is None:
            continue
        stats[key] += 1
        _require(forced and outcome.count == count and outcome.survivors == survivors,
                 ("count", classes, capacity, required, outcome, count, survivors))
        if count:
            _check_witness(classes, capacity, required, outcome)
    stats["cases"] += 1
    stats["ambiguous"] += int(forced and survivors > 1)
    stats["conflict"] += int(forced and result.candidates > 0 and not count)


def _exhaustive():
    stats = Counter()
    # Every legal mandatory mask on four two-bit classes. Order ties are
    # broken by the first class with maximum distinct size.
    options = [(rows, must) for n in range(1, 5) for rows in combinations(range(4), n)
               for must in range(4) if all(x & must == must for x in rows)]
    for parts in combinations_with_replacement(options, 4):
        classes, required = zip(*parts)
        for spare in (0, 1):
            _compare(classes, max(map(len, classes)) + spare, required, stats)
    # Every three-bit anchor with four distinct rows, every partner of
    # size at most four and two different mandatory-mask rules.
    partners = [y for n in range(1, 5) for y in combinations(range(8), n)]
    for x in combinations(range(8), 4):
        for y in partners:
            _compare((x, y), 6, (0, 0), stats)
            _compare((x, y), 6, (reduce(and_, x) & 5, reduce(and_, y) & 3), stats)
    print(f"direct: {stats['cases']} cases, decided {stats['default']} default, "
          f"{stats['unlimited']} unlimited, multiple dictionaries {stats['ambiguous']}, "
          f"globally rejected {stats['conflict']}")


def _examples():
    # Both relative directions have two choices. The third group breaks
    # the tie and needs a nonempty shift on the anchor.
    x, y = [8, 9, 12, 13], [4, 5, 12, 13]
    choices = forced_fill([x, y], 6)
    _require((choices.candidates, choices.survivors, choices.count) == (4, 4, 4),
             "both relative directions")
    for third in combinations(range(16), 3):
        _compare((x, y, third), 6, (0, 0, 0), Counter())
    tie = [x, y, [4, 8, 12, 12]]
    unique = forced_fill(tie, 6)
    _require(unique.count == 1 and unique.prototypes == (0, 0, 0), "forced tag")
    _require(forced_fill(tie, 6, [8, 0, 0]).count == 0, "mandatory tag")
    free = [[r | 16 for r in rows] for rows in tie]
    _require(forced_fill(free, 6).count == 2, "common bit")
    _require(forced_fill([[0, 1, 2]], 2).count == 0, "overfull")
    loose = [[0, 1, 2, z] for z in (3, 4, 8, 16)]
    for classes, capacity, possible in (([[17, 18], [36, 40], [17, 36]], 4, True),
                                        ([[1, 2], [4, 8], [16, 32]], 4, False),
                                        (loose[:3], 6, True), (loose, 6, False)):
        _require(forced_fill(classes, capacity, limit=None) is None, "undecided")
        count = _brute(classes, capacity, [0] * len(classes))[1]
        _require(bool(count) == possible, "control")
    costly = [list(range(129)), [255 | (j << 8) for j in range(128)]]
    _require(forced_fill(costly, 256) is None, "work guard")
    many = forced_fill(costly, 256, limit=None)
    _require((many.candidates, many.count) == (129, 129), "costly pair")
    _check_witness(costly, 256, [0, 0], many)
    print("ties: 560 third classes, mandatory and repeated rows, "
          "four undecided controls, 129 large extensions")


def _wide():
    prefix = [i << 9 for i in range(256)]
    groups = [[4*j + k for j in range(127) for k in (2, 3)],
              [prefix[1] | 508 | k for k in range(4)]]
    groups.extend([[prefix[i] | 504] for i in range(2, 255)])
    groups.append([prefix[255] | x for x in (2, 6, 505)])
    raw = {row ^ a for rows in groups for a in [reduce(and_, rows)] for row in rows}
    _require(len(raw) == 257 and sum(map(len, groups)) == 514, "wide input")
    result = forced_fill(groups, 256, prefix)
    _check_witness(groups, 256, prefix, result)
    _require((result.candidates, result.survivors, result.count) == (254, 1, 1),
             "prefix survivor")
    _require(result.prototypes == (0, prefix[1] | 4, *prefix[2:]), "wide prototypes")
    groups[2] = [prefix[2]]
    _require(forced_fill(groups, 256, prefix).count == 0, "singleton veto")
    print("prefix: 514 rows, 256 classes, AND 257, 254 candidates -> 1 assignment")


if __name__ == "__main__":
    parser = ArgumentParser(description=__doc__)
    parser.add_argument("--check", action="store_true", required=True)
    parser.parse_args()
    _exhaustive()
    _examples()
    _wide()
