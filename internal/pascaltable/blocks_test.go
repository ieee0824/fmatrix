package pascaltable

import "testing"

func TestStackTrace(t *testing.T) {
	// Include k>n/2 as well as chains of singleton leaves. Compare
	// the reported high-mask parent with every ordinary run.
	for n := 1; n <= 14; n++ {
		for k := 0; k <= n; k++ {
			for _, point := range Frontier(n, k, choose(n, k)) {
				p := Compile(n, k, point)
				var expected []Run
				p.Visit(func(r Run) bool { expected = append(expected, r); return true })
				var stack [64]uint64
				v := 0
				if !p.Blocks(func(q Block) bool {
					if q.Depth == 0 {
						if v != 0 || q.Add != -1 {
							t.Fatal("root", n, k, q)
						}
					} else {
						if v == 0 || q.Add < q.Width || q.Add >= n {
							t.Fatal("child", n, k, q)
						}
						stack[q.Depth] = stack[q.Depth-1] | uint64(1)<<q.Add
					}
					r := expected[v]
					if stack[q.Depth]|low(q.Weight) != r.First || q.Count != r.Count || q.Base+q.Count > point.Words ||
						q.Count > 1 && q.Reverse() != r.Reverse {
						t.Fatal(n, k, v, r, q)
					}
					v++
					return true
				}) || v != len(expected) {
					t.Fatal(n, k, v)
				}
				if p.Blocks(func(Block) bool { return false }) {
					t.Fatal("ignored stop")
				}
			}
		}
	}
	if (*Plan)(nil).Blocks(nil) {
		t.Fatal("nil")
	}
}

func TestStackLarge(t *testing.T) {
	for _, s := range [][2]int{{16, 8}, {22, 11}, {63, 0}, {63, 63}, {63, 1}, {63, 62}, {63, 61}} {
		n, k := s[0], s[1]
		v := Linear(n, k, 1, 8)
		p := Compile(n, k, v)
		w := make([][4]int16, v.Words)
		b, d := make([]int8, 4*n), make([]int32, 4*choose(n, k))
		for j := range n {
			b[4*j], b[4*j+1], b[4*j+2], b[4*j+3] = -128, 127, int8(131*j), int8(91*j+7)
		}
		if !p.MulStack4(d, b, w) {
			t.Fatal(s)
		}
		x := low(k)
		for i := 0; i < len(d); i += 4 {
			r := addMask([4]int16{}, b, x)
			for j := range 4 {
				if d[i+j] != int32(r[j]) {
					t.Fatal(n, k, x, i)
				}
			}
			if i+4 < len(d) {
				x = nextMask(x)
			}
		}
		if n == 16 && testing.AllocsPerRun(20, func() { p.MulStack4(d, b, w) }) != 0 {
			t.Fatal("allocated")
		}
	}
}
