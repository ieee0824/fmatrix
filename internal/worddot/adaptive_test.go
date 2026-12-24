package worddot

import (
	"math/rand/v2"
	"slices"
	"testing"
)

func TestTreeProducts(t *testing.T) {
	const m = 17
	var joined, split int
	for _, w := range []int{1, 2, 4} {
		for _, k := range []int{1, 7, 8, 9, 29, 32, 33, 128, 257, 623} {
			for _, n := range []int{1, 2, 3, 4, 5, 7, 8, 11} {
				a, x := sample(w, m, k, n)
				l, err := Pack(a, m, k, w)
				if err != nil {
					t.Fatal(err)
				}
				workspace := make([]uint32, l.WorkLen(8)+1)
				workspace[len(workspace)-1] = 419
				work := workspace[: len(workspace)-1 : len(workspace)-1]
				for _, near := range []bool{false, true} {
					if near {
						for j := range k {
							for c := range n {
								x[j*n+c] = int8(j%23-11) + int8(x[j*n+c]%2)
							}
						}
					}
					want := dense(a, x, m, k, n)
					for _, h := range []int{3, 4} {
						for mode := Direct; mode <= Dyadic; mode++ {
							for _, adaptive := range []bool{false, true} {
								dst := make([]int32, len(want)+1)
								for i := range dst {
									dst[i] = 243
								}
								stats, err := l.MulTree(dst[:len(want):len(want)], x, n, h, mode, adaptive, work)
								if err != nil || !slices.Equal(dst[:len(want)], want) || dst[len(want)] != 243 || workspace[len(workspace)-1] != 419 {
									t.Fatal(w, k, n, h, near, mode, adaptive, stats, err)
								}
								joined += stats.Together
								split += stats.Split
								if stats.Tables < (k+7)/8 || stats.Tables > ((k+7)/8)*((n+1)/2+(n+2)/3) {
									t.Fatal("table count", w, k, n, h, stats)
								}
							}
						}
					}
				}
			}
		}
	}
	if joined == 0 || split == 0 {
		t.Fatal(joined, split)
	}
}

// Dynamic programming uses all partitions and all legal parent maps.
// Fixtures with a group requiring more than one word are outside the
// minimum-panel theorem and are exercised by the fallback tests above.
func TestFewestPanels(t *testing.T) {
	r := rand.New(rand.NewPCG(19, 811))
	valid, more := 0, 0
	for iter := range 120 {
		h := 3 + r.IntN(2)
		w := []int{1, 2, 4}[iter%3]
		k := 9 + r.IntN(94)
		x := make([]int8, h*k)
		for i := range x {
			x[i] = int8(r.IntN(7) - 3)
		}
		q := PanelLen(w)
		for mode := Direct; mode <= Dyadic; mode++ {
			count := (k + 7) / 8
			dp := make([]int, count+1)
			for i := 1; i <= count; i++ {
				dp[i] = count + 1
				for j := max(0, i-q/8); j < i; j++ {
					if bruteBits(x[j*8*h:min(8*i, k)*h], h, h, w, mode) <= 32 {
						dp[i] = min(dp[i], dp[j]+1)
					}
				}
			}
			if dp[count] > count {
				continue
			}
			num := 0
			for start := 0; start < k; {
				_, end, ok := choose(x, h, 0, h, w, start, min(k, start+q), mode, true, allowance{})
				if !ok || end <= start {
					t.Fatal("uncovered", iter)
				}
				start = end
				num++
			}
			if num != dp[count] {
				t.Fatal(h, w, k, mode, dp, num)
			}
			valid++
			if num > 1 {
				more++
			}
		}
	}
	t.Log("partitions checked", valid, "multiple panels", more)
	if more == 0 {
		t.Fatal("no partition")
	}
}

func TestTreeErrors(t *testing.T) {
	a, x := sample(4, 5, 33, 4)
	l, _ := Pack(a, 5, 33, 4)
	dst := make([]int32, 20)
	buf := make([]uint32, l.WorkLen(8))
	if _, err := l.MulTree(dst, x, 4, 4, Signed, false, buf[1:]); err != ErrLayout {
		t.Fatal(err)
	}
	if _, err := l.MulTree(dst, x, 4, 5, Signed, false, buf); err != ErrLayout {
		t.Fatal(err)
	}
	if _, err := l.MulTree(dst, x, 4, 4, Mode(17), false, buf); err != ErrLayout {
		t.Fatal(err)
	}
	if _, err := l.MulTree(dst[1:], x, 4, 4, Signed, false, buf); err != ErrShape {
		t.Fatal(err)
	}
	if testing.AllocsPerRun(10, func() {
		if _, err := l.MulTree(dst, x, 4, 4, Dyadic, true, buf); err != nil {
			panic("tree")
		}
	}) != 0 {
		t.Fatal("heap")
	}
}
