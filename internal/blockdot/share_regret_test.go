//go:build chainbench

package blockdot

import (
	"reflect"
	"testing"
)

func regretInstance(blocks, width, repeat, cross int) []int8 {
	k := blocks * width
	var pairs [][2]int
	for u := 0; u < width; u++ {
		for v := u + 1; v < width; v++ {
			pairs = append(pairs, [2]int{u, v})
		}
	}
	data := make([]int8, 0, k*len(pairs)*(repeat+(blocks-1)*cross*(len(pairs)-1)))
	emit := func(n int, row []int8) {
		for range n {
			data = append(data, row...)
		}
	}
	row := make([]int8, k)
	for _, left := range pairs {
		clear(row)
		for b := range blocks {
			row[b*width+left[0]], row[b*width+left[1]] = 1, 1
		}
		emit(repeat, row)
	}
	for b := range blocks - 1 {
		for _, left := range pairs {
			for _, right := range pairs {
				if left == right {
					continue
				}
				clear(row)
				for j := range 2 {
					row[b*width+left[j]] = 1
					row[(b+1)*width+right[j]] = 1
				}
				emit(cross, row)
			}
		}
	}
	return data
}

// C, A are halfword counts, excluding identical headers and output.
func regretCost(p *Share4) [2]int {
	q := &p.table
	d, t, v, u := len(q.size), len(q.positions), len(q.refs), len(p.direct)
	return [2]int{5*d + t + v + u, 5*(d+v) + 3*(t+u)}
}

func TestShareObjectivesConflict(t *testing.T) {
	const k = 96
	a := regretInstance(16, 6, 78, 3)
	m := len(a) / k
	if m != 10620 || len(a) != m*k {
		t.Fatal("dimensions", m)
	}
	ptr, ids, headers := cutColumns(a, m, k)
	if len(ids) != 75240 || len(headers) != m {
		t.Fatal("input shape", len(ids), len(headers))
	}
	cols, groups := maskColumns(a, m, k)
	_, _, _, store, traffic := splitOracle(cols, groups)
	for i, bill := range []splitBill{store, traffic} {
		rule := []ShareRule{Share256, ShareTraffic}[i]
		price := []sharePrice{shareStorage(), shareAccess()}[i]
		want := [][2]int{{39300, 190740}, {39525, 108165}}[i]
		ends, cost := sharePlan(ptr, ids, m, 256, price)
		if int(cost) != want[i] || len(ends) != []int{16, 1}[i] ||
			bill.parts != len(ends) || [2]int{bill.price(false), bill.price(true)} != want {
			t.Fatal(rule, bill, ends, cost)
		}
		for j, end := range ends {
			if end != (j+1)*(k/len(ends)) {
				t.Fatal("cut", ends)
			}
		}
		p := TryShare4(a, m, k, rule)
		if p == nil || regretCost(p) != want || p.Bytes()+4*p.WorkLen4() != 4*m+2*want[0] {
			t.Fatal("cost", rule)
		}
		checkShareStream(t, p, a, rule)
		if !reflect.DeepEqual(p, TryLatticeShare4(a, m, k, rule)) {
			t.Fatal("different packing", rule)
		}
	}
}
