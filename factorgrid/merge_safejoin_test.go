package factorgrid

import (
	"math/big"
	"math/bits"
	"slices"
	"testing"
)

// The small-tree directional oracle uses exact fixed-point arithmetic.
// It enumerates every subset of the nonleaf children, rather than
// using the greedy recurrence or the integer comparison in the planner.
// Its 00 extension is only a cross-check; see MERGE_SAFEJOIN.
const safeTestScale int64 = 5 * 362880

type safeTestSummary struct {
	p, a, b int
	v       [4]int64
}

func safeTestFlag(x bool) int {
	if x {
		return 1
	}
	return 0
}

func safeTestCombine(kids []safeTestSummary) safeTestSummary {
	m := len(kids)
	u := safeTestSummary{p: 1, v: [4]int64{0, safeTestScale, safeTestScale, 2 * safeTestScale}}
	mask := 0
	for i, x := range kids {
		left, right := safeTestFlag(i > 0), safeTestFlag(i+1 < m)
		u.a = max(u.a, x.a+right)
		u.b = max(u.b, x.b+left)
		if x.p > 0 {
			mask |= 1 << i
			u.p = max(u.p, x.p+left+right)
		}
	}
	for sub := mask; sub != 0; sub = (sub - 1) & mask {
		l, r := sub&1, sub>>(m-1)
		k := bits.OnesCount(uint(sub))
		adj := bits.OnesCount(uint(sub & (sub >> 1)))
		g := [4]int{max(0, 2*k-3), 2*k - 1 - r, 2*k - 1 - l, 2*k - l - r}
		for state, gain := range g {
			total := int64(gain-adj) * safeTestScale
			for i, child := range kids {
				if sub&(1<<i) != 0 {
					dir := safeTestFlag(i > 0)*2 + safeTestFlag(i+1 < m)
					total += child.v[state|dir]
				}
			}
			if total%int64(k) != 0 {
				panic("insufficient scale for test")
			}
			u.v[state] = max(u.v[state], total/int64(k))
		}
	}
	if m >= 4 && mask == 1|(1<<(m-1)) {
		u.v[0] = max(u.v[0], 8*safeTestScale/5)
	}
	return u
}

func safeTestEval(h MergeHierarchy) (safeTestSummary, uint64) {
	var stack []safeTestSummary
	var fee uint64
	for _, m := range h {
		if m == 0 {
			stack = append(stack, safeTestSummary{})
			continue
		}
		for width := 2; width <= m; width++ {
			fee += uint64((m - width + 1) * (width - 1))
		}
		k := len(stack) - m
		u := safeTestCombine(stack[k:])
		stack = append(stack[:k], u)
	}
	if len(stack) != 1 {
		panic("bad test shape")
	}
	return stack[0], fee
}

// Exhaust the ordered binary trees on the fixed parts, not the
// individual physical leaves.
func safeTestJoins(x []safeTestSummary) []safeTestSummary {
	if len(x) == 1 {
		return x
	}
	var out []safeTestSummary
	for i := 1; i < len(x); i++ {
		left, right := safeTestJoins(x[:i]), safeTestJoins(x[i:])
		for _, a := range left {
			for _, b := range right {
				out = append(out, safeTestCombine([]safeTestSummary{a, b}))
			}
		}
	}
	return out
}

func safeTestFractionOK(f safeJoinFraction, want int64) bool {
	var a, b big.Int
	return a.Mul(f.n, big.NewInt(safeTestScale)).Cmp(b.Mul(f.d, big.NewInt(want))) == 0
}

func safeTestCheckForest(t *testing.T, h MergeHierarchy, x safeJoinIndex, w int) int {
	q, _ := x.diagonal(h, int32(w+1))
	if len(q) < 2 {
		t.Fatal("no parts", h)
	}
	parts := make([]safeTestSummary, len(q))
	for j, z := range q {
		part := slices.Clone(h[z.lo:z.hi])
		if z.wrap > 0 {
			part = append(part, int(z.wrap))
		}
		parts[j], _ = safeTestEval(part)
		if int(z.p) != parts[j].p {
			t.Fatal("part height", h, j)
		}
	}
	all := safeTestJoins(parts)
	best := int64(100) * safeTestScale
	for _, v := range all {
		best = min(best, v.v[0]+safeTestScale)
	}
	steps, height, ceil := x.connector(h, q)
	var stack []safeTestSummary
	for i, k := range steps {
		stack = append(stack, parts[i])
		for j := 0; j < k; j++ {
			n := len(stack)
			a := safeTestCombine(stack[n-2:])
			stack = append(stack[:n-2], a)
		}
	}
	if len(stack) != 1 || height != stack[0].p || stack[0].v[0]+safeTestScale != best ||
		int64(ceil) != (best+safeTestScale-1)/safeTestScale {
		t.Fatalf("fixed forest h=%v height=%d ceil=%d best=%d got=%v", h, height, ceil, best, stack)
	}
	return len(all)
}

func TestMergeSafeJoinAllTrees(t *testing.T) {
	trees, joins, smaller, changed, lowerCover := 0, 0, 0, 0, 0
	for d := 2; d <= 9; d++ {
		degreeCoverTestTrees(d, func(h MergeHierarchy) {
			trees++
			orig := slices.Clone(h)
			out, z, e := PlanSafeMergeJoin(d, h)
			if e != nil || len(out) == 0 || !slices.Equal(orig, h) || &h[0] == &out[0] {
				t.Fatal("ownership or error", h, out, e)
			}
			old, oldCost := safeTestEval(h)
			now, newCost := safeTestEval(out)
			w, b := degreeCoverTestOracle(t, d, h)
			w2, b2 := degreeCoverTestOracle(t, d, out)
			if z.BeforeCover != w || z.Cover != w2 || w2 > w || old.a < now.a || old.b < now.b ||
				z.BeforeHeight != old.p || z.Height != now.p || z.BeforeWidth != b || z.Width != b2 || b2 > b ||
				z.BeforeSplits != oldCost || z.Splits != newCost || newCost > oldCost ||
				z.Changed == slices.Equal(orig, out) || z.Pieces < 1 || z.ForwardBound > w+bits.Len(uint(w-1)) ||
				now.v[0] > old.v[0] || now.v[0]+safeTestScale > int64(z.ForwardBound)*safeTestScale {
				t.Fatalf("h=%v out=%v stats=%+v old=%+v now=%+v", h, out, z, old, now)
			}
			if z.Changed {
				changed++
			}
			if w2 < w {
				lowerCover++
			}
			if now.v[0] < old.v[0] {
				smaller++
			}
			x, e := indexSafeJoin(h, &MergeSafeJoinStats{})
			if e != nil {
				t.Fatal(e)
			}
			top := x.whole(int32(len(h) - 1))
			for side := 0; side < 2; side++ {
				delta := x.deficit(h, top, side != 0)
				want := int64(old.p+1)*safeTestScale - old.v[side+1]
				if !safeTestFractionOK(delta, want) {
					t.Fatal("directional deficit", h, side, delta, want)
				}
			}
			if x.aboveNext(h) != (old.v[0] > int64(old.p)*safeTestScale) {
				t.Fatal("integer guard", h, old)
			}
			if old.a+old.b > w+1 {
				joins += safeTestCheckForest(t, h, x, w)
			}
		})
	}
	if trees != 26232 || joins != 40477 || smaller == 0 || changed == 0 || lowerCover == 0 {
		t.Fatal(trees, joins, smaller, changed, lowerCover)
	}
	t.Logf("trees=%d binary joins=%d changed=%d smaller forward=%d smaller reverse=%d", trees, joins, changed, smaller, lowerCover)
}
