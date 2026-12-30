package mixedrank

import "fmatrix/internal/mincut"

// Optimize the same assignment against different bounds on its
// multiplication cost. A source-side block is assigned to its row.
// Opening one local group costs k(dim-k). Its members on this side
// then pay k per vector, otherwise they pay dim per vector.
type tariff struct {
	net    mincut.Network
	blocks int
}

func newTariff(n int) tariff { return tariff{mincut.New(n + 2), n} }

// fixed adds a direction-dependent unary cost.
func (t *tariff) fixed(row bool, e, fee int) {
	if row {
		t.net.Add(e+2, 1, uint64(fee))
	} else {
		t.net.Add(0, e+2, uint64(fee))
	}
}

// setup creates a toggle for the capped slope. -1 means that no
// discount is possible. The rank-zero case is exactly free.
func (t *tariff) setup(row bool, dim, k int) int {
	if k == 0 || k == dim {
		return -1
	}
	u := t.net.Node()
	if row {
		t.net.Add(u, 1, uint64(k)*uint64(dim-k))
	} else {
		t.net.Add(0, u, uint64(k)*uint64(dim-k))
	}
	return u
}
func (t *tariff) add(row bool, e, node, dim, k int) {
	if k == 0 {
		return
	}
	t.fixed(row, e, k)
	if k == dim {
		return
	}
	if row {
		t.net.Add(e+2, node, uint64(dim-k))
	} else {
		t.net.Add(node, e+2, uint64(dim-k))
	}
}
func (t *tariff) solve() ([]bool, int) {
	cut := t.net.Cut()
	mask := make([]bool, t.blocks)
	for i := range mask {
		mask[i] = cut[i+2] != 0
	}
	return mask, int(t.net.Value)
}
