package tritcarry

import (
	"slices"
	"testing"
)

// An identity test on all scalar products. The multiple-depth test
// additionally exercises wrap in intermediate reconstructions.
func TestRadix28Identities(t *testing.T) {
	var booked [256]bool
	var limits [5]int
	for id := 0; id < 243; id++ {
		var q [5]int32
		u := id
		for i := range q {
			q[i] = int32(u%3 - 1)
			u /= 3
		}
		p := q[0] - 3*q[1] + 9*q[2] + 28*q[3] + 84*q[4]
		if p < -125 || p > 125 || booked[uint8(p)] {
			t.Fatal("encoding", q, p)
		}
		booked[uint8(p)] = true
		a := projectLookup28(int8(p))
		b := projectShift28(int8(p))
		if a != b || int32(a[2]) != 16*(q[3]+3*q[4]) {
			t.Fatal(id, p, q, a, b)
		}
		for j, v := range a {
			limits[j] = max(limits[j], int(v), -int(v))
		}
		for right := int32(-128); right < 128; right++ {
			for _, k := range []int32{1, 128, MaxInner} {
				var dot [5]int32
				for j, v := range a {
					dot[j] = int32(v) * right * k
				}
				out := recover28(dot[0], dot[1], dot[2], dot[3], dot[4])
				for j, v := range q {
					if out[j] != v*right*k {
						t.Fatal(q, p, a, right, k, out)
					}
				}
			}
		}
	}
	if limits != ([5]int{125, 127, 64, 116, 100}) {
		t.Fatal(limits)
	}
}

// Use the maximum supported depth, with positive and negative extremes
// mixed into the same strip and an awkwardly positioned final group.
func TestRadix28Products(t *testing.T) {
	for _, shape := range [][2]int{{1, 128}, {7, 256}, {9, 128}, {10, 256}, {11, 384}, {17, 128}, {19, 1024}, {30, 128}, {38, 256}, {40, 384}, {43, 1024}, {68, 128}, {89, MaxInner}, {240, 1024}} {
		m, k := shape[0], shape[1]
		a := make([]int8, m*k+9)[5 : 5+m*k : 5+m*k]
		rng := uint32(0x811c9dc5)
		next := func() uint32 { rng = 1664525*rng + 1013904223; return rng >> 8 }
		for i := range a {
			a[i] = int8(next()%3) - 1
			if i/k%20 < 10 {
				a[i] = int8(i/k%2)*2 - 1
			}
		}
		inputs := map[int][]int8{}
		answers := map[int][]int32{}
		for _, n := range []int{1, 2, 4, 6, 8} {
			b := make([]int8, k*n+3)[1 : 1+k*n : 1+k*n]
			for j := range b {
				b[j] = int8(next())
				if j%n == 0 && (k == MaxInner || n > 1 || j%3 == 1) {
					b[j] = -128
				} else if j%n == 1 && n != 2 {
					b[j] = 127
				}
			}
			inputs[n] = b
			d := make([]int32, m*n)
			for i := range m {
				for h, x := range a[i*k:][:k] {
					for j, v := range b[h*n:][:n] {
						d[i*n+j] += int32(x) * int32(v)
					}
				}
			}
			answers[n] = d
		}
		for _, repeat := range []bool{false, true} {
			if repeat && (m < 18 || m%10 < 8) {
				continue
			}
			var first *WidePlan
			for _, code := range []WideCode{Lookup28, Shift28} {
				plan, err := PackColumns(a, m, k, code, repeat)
				if err != nil {
					t.Fatal(shape, code, err)
				}
				if first != nil && !slices.Equal(plan.core.data, first.core.data) {
					t.Fatal("left mismatch")
				}
				first = plan
				if plan.Bytes() != plan.BackingBytes() || plan.Bytes() > m*k/4 {
					t.Fatal("budget")
				}
				packed := make([]int8, len(plan.core.data))
				bulk := m / 10 * 10
				if !pack28Go(packed, a, bulk, k) {
					t.Fatal("reference")
				}
				if repeat && !pack28Go(packed[bulk*k/5:], a[(m-10)*k:], 10, k) {
					t.Fatal("overlap reference")
				}
				if !slices.Equal(plan.core.data, packed) {
					t.Fatal(shape, "layout")
				}

				for _, n := range []int{1, 2, 4, 6, 8} {
					b, want := inputs[n], answers[n]
					got := make([]int32, m*n+2)
					d := got[1 : 1+m*n : 1+m*n]
					widths := []int{10, 30, 40}
					if n >= 4 {
						widths = []int{0}
					}
					for _, rows := range widths {
						for i := range got {
							got[i] = -0x54321
						}
						if rows != 0 {
							err = plan.MulStream(d, b, n, rows)
						} else {
							err = plan.Mul(d, b, n, make([]int8, plan.WorkLen(n)))
						}
						if err != nil || got[0] != -0x54321 || got[len(got)-1] != -0x54321 {
							t.Fatal(shape, n, rows, err)
						}
						for i, v := range d {
							if v != want[i] {
								t.Fatalf("m=%d k=%d n=%d code=%d rows=%d overlap=%t index=%d got %d want %d", m, k, n, code, rows, repeat, i, v, want[i])
							}
						}
					}
				}
			}
		}
	}
}

func TestRadix28Invalid(t *testing.T) {
	for _, code := range []WideCode{Lookup28, Shift28} {
		for _, m := range []int{1, 9, 10, 19, 20, 41} {
			a := make([]int8, m*128)
			for _, i := range []int{0, 127, len(a) - 1} {
				for _, v := range []int8{-128, -2, 2, 127} {
					a[i] = v
					p, err := PackColumns(a, m, 128, code, true)
					if p != nil || err != ErrTrit {
						t.Fatal("invalid digit", code, m, i, v, err)
					}
				}
				a[i] = 1
			}
		}
	}
}

func TestRadix28SharedView(t *testing.T) {
	for _, rows := range []int{7, 10, 18, 29, 80} {
		a := make([]int8, 128*rows)
		for j := range a {
			a[j] = int8((j*7+j/41)%3) - 1
		}
		for _, overlap := range []bool{false, true} {
			for _, code := range []WideCode{Lookup28, Shift28, Six, Half87, Half84} {
				p, err := PackColumns(a, rows, 128, code, overlap)
				if err != nil {
					t.Fatal(err)
				}
				for _, target := range []WideCode{Lookup28, Shift28, Six, Half87, Half84, 255} {
					q, err := p.WithRadix28(target)
					if (code != Lookup28 && code != Shift28) || (target != Lookup28 && target != Shift28) {
						if err != ErrShape || q.core != nil {
							t.Fatal(code, target, err)
						}
						continue
					}
					if err != nil || p.code != code || q.code != target || q.core != p.core || q.overlap != p.overlap {
						t.Fatal(rows, code, target, err)
					}
				}
			}
		}
	}
	for _, p := range []*WidePlan{nil, {}, {code: Lookup28}} {
		if _, err := p.WithRadix28(Shift28); err != ErrShape {
			t.Fatal(err)
		}
	}
}
