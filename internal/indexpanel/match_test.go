//go:build !armprobe || matchprobe

package indexpanel

import (
	"math/bits"
	"math/rand/v2"
	"slices"
	"testing"
)

var trapped = []byte{1, 2, 9, 10, 37, 38, 45, 46, 54, 74, 82, 83, 90, 110, 118, 119}

// Independent Hall-deficiency transform. For every subset S of the 16
// trapped positions compute max_{T subset S} |T|-|neighbors(T)| by deletion.
// Check every intermediate result and decode every position, not just the sum.
func TestMatchDeficiency(t *testing.T) {
	deficit := make([]int, 1<<len(trapped))
	var row [16]byte
	for mask := range deficit {
		d := 0
		seen := uint32(0)
		for set := mask; set != 0; set &= set - 1 {
			bit := bits.TrailingZeros(uint(set))
			col := int(trapped[bit])
			row[d] = byte(col)
			d++
			for bank := range 3 {
				b := 9*bank + (col+bank*(col/9)+(bank/2)*(col/81))%9
				seen |= 1 << b
			}
			deficit[mask] = max(deficit[mask], deficit[mask^(1<<bit)])
		}
		deficit[mask] = max(deficit[mask], d-bits.OnesCount32(seen))
		p, err := PackMatched(row[:d], 1, 128, d, MatchRows)
		if err != nil || p.Spills() != deficit[mask] {
			t.Fatalf("support %04x, want %d spills, plan %v, error %v", mask, deficit[mask], p, err)
		}
		var got []byte
		for b := range buckets {
			x := p.body.index[b*16]
			if x>>4 != 15 {
				t.Fatal("unused high nibble")
			}
			if x&15 != 15 {
				got = append(got, p.key[b][x&15])
			}
		}
		for _, x := range p.extra {
			if x > 127 {
				t.Fatal("extra has wrong row or column")
			}
			got = append(got, byte(x))
		}
		slices.Sort(got)
		if !slices.Equal(got, row[:d]) {
			t.Fatalf("support %04x produced %v", mask, got)
		}
	}
	if deficit[len(deficit)-1] != 5 {
		t.Fatal("missing worst case")
	}
}

func TestMatchProducts(t *testing.T) {
	r := rand.New(rand.NewPCG(12927, 3719))
	for m := 1; m <= 96; m++ {
		for _, k := range []int{1, 16, 72, 91, 127, 128} {
			d := min(m%17, k)
			if k == 128 {
				d = 16
			}
			a, cols := make([]int8, m*k), make([]byte, 0, m*d)
			wantSpills := 0
			for i := range m {
				if k == 128 && i%3 == 0 {
					cols = append(cols, trapped...)
					wantSpills += 5
				} else {
					for _, j := range r.Perm(k)[:d] {
						cols = append(cols, byte(j))
					}
					slices.Sort(cols[i*d:])
				}
				for _, j := range cols[i*d:] {
					a[i*k+int(j)] = 1
				}
			}
			for layout := MatchRows; layout <= MatchSingle; layout++ {
				src := slices.Clone(cols)
				p, err := PackMatched(src, m, k, d, layout)
				if err != nil || !slices.Equal(src, cols) {
					t.Fatal(m, k, err)
				}
				clear(src)
				if p.Spills() < wantSpills || p.Spills() > 5*m || cap(p.extra) != p.Spills() ||
					p.Bytes() != 432*((m+31)/32)+486+4*p.Spills() || 4*p.WorkLen4() != 1728 {
					t.Fatal("wrong layout", m, k, p.Spills())
				}
				b := make([]int8, k*4)
				for pass := range 3 {
					for i := range b {
						switch pass {
						case 0:
							b[i] = -128
						case 1:
							b[i] = 127
						default:
							b[i] = int8(r.Uint32())
						}
					}
					check(t, p, b, reference(a, b, m, k))
				}
			}
		}
	}
}

func TestMatchRejectsMalformed(t *testing.T) {
	for _, x := range []struct {
		cols    []byte
		m, k, d int
		layout  MatchLayout
	}{
		{nil, 0, 1, 0, MatchSingle}, {nil, 1<<24 + 1, 1, 0, MatchSingle}, {nil, 1, 129, 0, MatchRows},
		{nil, 1, 128, 17, MatchColumns}, {nil, 1, 128, 0, 3}, {[]byte{5, 5}, 1, 128, 2, MatchRows},
		{[]byte{4, 2}, 1, 128, 2, MatchSingle}, {[]byte{128}, 1, 128, 1, MatchColumns}, {nil, 2, 3, 1, MatchRows},
	} {
		if _, err := PackMatched(x.cols, x.m, x.k, x.d, x.layout); err != ErrShape {
			t.Fatal(x)
		}
	}
	var nilPlan *Matched
	if nilPlan.Mul4(nil, nil, nil) != ErrShape || new(Matched).Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil or empty plan")
	}
}

func TestMatchAllocation(t *testing.T) {
	cols := slices.Repeat(trapped, 65)
	dst, b := make([]int32, 65*4), make([]int8, 4*128)
	for layout := MatchRows; layout <= MatchSingle; layout++ {
		p, err := PackMatched(cols, 65, 128, 16, layout)
		if err != nil {
			t.Fatal(err)
		}
		w := make([]uint32, p.WorkLen4())
		if alloc := testing.AllocsPerRun(20, func() {
			if p.Mul4(dst, b, w) != nil {
				panic("bad product")
			}
		}); alloc != 0 {
			t.Fatal("allocated in product", alloc)
		}
	}
}
