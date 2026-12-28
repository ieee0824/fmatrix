"""Independent checks of the finite K=3 certificate and its examples."""

import unittest
from itertools import combinations, product

from trit_trisect import (
    Grid, certify, check_inequalities, collision, norm, relative_costs,
    steps_for, tree_weight, weighted,
)


M = (1, 3, 9, 27, 81)
HOLES = (0, 19, 38, 57, 76, 98, 117, 136, 155, 177, 196, 215, 234)


def direct_overlap(a, b, t):
    """Count starts in the original 256-symbol domain, without bitsets.

    The first multiplier has minimal 2-adic valuation in the pair. Varying
    the second phase is therefore sufficient to see every relative phase.
    """
    x, y = a * t % 256, b * t % 256
    best = 256
    for offset in range(256):
        cells = [0] * 9
        overlap = 0
        for q in range(256):
            u = (a * q + 7) % 256
            v = (b * q + offset) % 256
            cells[3 * (u % 3) + v % 3] += 1
            overlap += int(u + x >= 256 and v + y >= 256)
        if min(cells) >= 27:
            best = min(best, overlap)
    return best


def all_trees(vertices, cost):
    """Check a spanning-tree maximum by enumerating the four edges."""
    edges = list(combinations(range(5), 2))
    for subset in combinations(edges, 4):
        reached = {0}
        for _ in range(4):
            for a, b in subset:
                if a in reached or b in reached:
                    reached.update((a, b))
        if len(reached) == 5:
            yield sum(cost[vertices[a], vertices[b]] for a, b in subset)


class TrisectTest(unittest.TestCase):
    def test_bounds(self):
        self.assertEqual(check_inequalities(), ([635, 274, 229], [635, 268, 225]))

    def test_certificate(self):
        counts, low, high = certify()
        self.assertEqual(tuple(map(sum, zip(*counts))), (142, 21))
        self.assertEqual((low, high // 729), (264, 262))

    def test_overlap(self):
        rel = relative_costs()
        for h, pairs in [
            (0, [(1, 3), (27, 42), (3, 3), (14, 68), (12, 52)]),
            (1, [(11, 134), (163, 187)]),
            (3, [(33, 4), (33, 9)]),
            (6, [(1, 4), (1, 5)]),
        ]:
            _, costs, _ = steps_for(h, rel)
            for a, b in pairs:
                with self.subTest(h=h, a=a, b=b):
                    self.assertEqual(costs[a, b], direct_overlap(a, b, 1 << h))
                    self.assertEqual(costs[a, b], costs[b, a])

    def test_tree(self):
        values = [(2, 2, 1, 3, 0), (1, 2, 3, 4, 5)]
        for labels in values:
            cost = {(a, b): (a + b + 5 * a * b) % 17
                    for a, b in product(labels, repeat=2)}
            self.assertEqual(tree_weight(labels, cost), max(all_trees(labels, cost)))

    def test_mod3_collision_not_a_valid_input(self):
        with self.assertRaisesRegex(ValueError, "modulo 3"):
            Grid((1,) * 5, (0,) * 5, HOLES)

    def test_split(self):
        # Rotate symbols and reflect the projections. This changes every
        # bias and the position of the holes; the proof must not depend on it.
        slopes = tuple(-x for x in M)
        bias = tuple(255 - 47 * x for x in M)
        grid = Grid(slopes, bias, [(q - 47) % 256 for q in HOLES])
        vectors = list(grid.small_vectors())
        for d in vectors[::11]:
            for edges in (grid.split(d), grid.decompose(d)):
                result = [0] * 5
                for j, (a, b) in enumerate(edges):
                    self.assertIn(a, grid.used)
                    self.assertIn(b, grid.used)
                    for i, m in enumerate(slopes):
                        u, v = (m*a + bias[i]) % 256, (m*b + bias[i]) % 256
                        result[i] += 3**j * (u - v)
                self.assertEqual(tuple(result), d)
        self.assertEqual(max(map(norm, vectors)), 519)

    def test_witness(self):
        grid = Grid(M, (0,) * 5, HOLES)
        # Use an assignment independent of the projections modulo 3.
        trits = dict(zip(grid.used, product((-1, 0, 1), repeat=5), strict=True))
        a, b, w = collision(grid, trits)
        self.assertEqual(len(w), 3)
        self.assertEqual(weighted(grid.f, a, w), weighted(grid.f, b, w))
        self.assertNotEqual(weighted(trits, a, w), weighted(trits, b, w))


if __name__ == "__main__":
    unittest.main()
