package colpair

import (
	"reflect"
	"testing"
)

func TestEightRecordPenalty(t *testing.T) {
	a := make([]int8, 30)
	for j := range 15 {
		a[j] = 1
	}
	a[1], a[16] = 0, -128
	p, x, e := ForkDense(a, 2, 15, Adjacent, Cost{1, 1, 1})
	_, y, f := ForkDense(a, 2, 15, Adjacent, Cost{8, 35, 7})
	if e != nil || f != nil || p.Records != 9 || x.Saved != 1 || x.Slot != 0 || y.Slot != -1 {
		t.Fatal(p, x, y, e, f)
	}
}

// Count all occupied pairs directly. Repeated centers are charged
// independently to both possible slots and use the cheaper assignment.
func bill(a []int8, k int, p Plan, b Fork, c Cost) (int64, int64) {
	var records, price int64
	for i := 0; i < len(a); i += k {
		r := a[i : i+k]
		n := 0
		for j, t := range p.Pairs {
			if b.Slot >= 0 && (j == b.Slot || j == len(p.Pairs)-1) {
				continue
			}
			if r[t.First] != 0 || t.Second >= 0 && r[t.Second] != 0 {
				n++
			}
		}
		if b.Slot >= 0 {
			best := 3
			for h := range 2 {
				v := 0
				if r[b.First] != 0 || h == 0 && r[b.Center] != 0 {
					v++
				}
				if r[b.Last] != 0 || h == 1 && r[b.Center] != 0 {
					v++
				}
				best = min(best, v)
			}
			n += best
		}
		records += int64(n)
		price += int64(n/int(c.Width))*int64(c.Batch) + int64(n%int(c.Width))*int64(c.Item)
	}
	return records, price
}

func TestEveryFork(t *testing.T) {
	checked, changed, different := 0, 0, 0
	for m := 1; m <= 3; m++ {
		for k := 1; k <= 5; k++ {
			a := make([]int8, m*k)
			for mask := 0; mask < 1<<(m*k); mask++ {
				for j := range a {
					a[j] = int8((mask >> j) & 1)
				}
				for _, order := range []Order{Adjacent, SmallFirst, Refine} {
					base, _ := Dense(a, m, k, order)
					var first Fork
					for index, c := range []Cost{{1, 1, 1}, {2, 5, 7}, {3, 4, 7}} {
						p, b, err := ForkDense(a, m, k, order, c)
						if err != nil || !reflect.DeepEqual(p, base) {
							t.Fatal(err, p, base)
						}
						orig, value := bill(a, k, p, Fork{Slot: -1}, c)
						got, score := bill(a, k, p, b, c)
						if orig != p.Records || got != orig-b.Saved || score != value-b.Reduction || b.Saved < 0 || b.Reduction < 0 {
							t.Fatal(a, k, p, b, c, orig, value, got, score)
						}
						best, least := value, orig
						if p.Active >= 3 && p.Active%2 == 1 {
							last := len(p.Pairs) - 1
							for i, twin := range p.Pairs[:last] {
								x, y, z := twin.First, twin.Second, p.Pairs[last].First
								for h := 0; h < 3; h++ {
									candidate := Fork{Slot: i, First: x, Center: y, Last: z}
									n, v := bill(a, k, p, candidate, c)
									if n <= orig && (v < best || v == best && n < least) {
										best, least = v, n
									}
									x, y, z = y, z, x
								}
							}
						}
						if score != best || got != least {
							t.Fatal(a, m, k, p, b, c, score, best, got, least)
						}
						if index == 0 {
							first = b
						} else if first.Saved != b.Saved {
							different++
						}
						if b.Slot >= 0 {
							changed++
						}
						checked++
					}
				}
			}
		}
	}
	if changed == 0 || different == 0 {
		t.Fatal("weak coverage")
	}
	t.Log(checked, changed, different)
}

func TestForkReject(t *testing.T) {
	for _, c := range []Cost{{0, 1, 1}, {1, 0, 1}, {1, 1, 0}} {
		if _, _, err := ForkDense([]int8{1}, 1, 1, Adjacent, c); err != ErrShape {
			t.Fatal(c)
		}
	}
	if _, _, err := ForkDense(nil, 1, 1, Adjacent, Cost{1, 1, 1}); err != ErrShape {
		t.Fatal("short")
	}
}
