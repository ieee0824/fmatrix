package tritmeta

import (
	"math/big"
	"math/rand/v2"
	"slices"
	"testing"
)

func exact(n int) int {
	a := new(big.Int).Lsh(big.NewInt(1), 8*uint(n))
	b := new(big.Int).Exp(big.NewInt(243), big.NewInt(int64(n)), nil)
	return int(a.Quo(a, b).Int64())
}

// Check the rounded tree cardinality at both sides of every boundary.
// Also verify the minimum relative slack used in the analytic argument.
func TestPrefixBoundaries(t *testing.T) {
	want := 2
	for i := 1; i <= MaxBytes; i++ {
		u := exact(i)
		if i < 14 {
			if u != 1 {
				t.Fatal(i, u)
			}
			continue
		}
		z := pairRank(i)
		if !fits(z, 8, u) || fits(z, 8, u+1) {
			t.Fatal(i, u, z)
		}
		b := new(big.Int).Exp(big.NewInt(243), big.NewInt(int64(i)), nil)
		b.Mul(b, big.NewInt(4000001*int64(u)))
		a := new(big.Int).Lsh(big.NewInt(4000000), uint(8*i))
		if a.Cmp(b) <= 0 {
			t.Fatal("slack", i)
		}
		for ; want <= min(u, MaxLabels); want++ {
			if got := Prefix(want); got != i {
				t.Fatal(want, got, i)
			}
		}
	}
	if want != MaxLabels+1 {
		t.Fatal(want)
	}
}

func verify(t *testing.T, p *Plan, seed int) {
	t.Helper()
	n := p.Bytes()
	if exact(n) < p.labels || exact(n-1) >= p.labels {
		t.Fatal("length", p.labels, n)
	}
	if !fits(p.radix, p.width, p.labels) {
		t.Fatal("overflow")
	}
	var visit func([]join, int, int) (uint64, int)
	visit = func(tree []join, n, w int) (uint64, int) {
		if n == 1 {
			if w != 1 {
				t.Fatal("leaf")
			}
			return 243, 0
		}
		j := tree[0]
		a, u, v := int(j.split), int(j.left), int(j.right)
		if a == 0 || a >= n || u+v != w+int(j.low) || u > 4 || v > 4 || u < 1 || v < 1 {
			t.Fatal(j)
		}
		l, x := visit(tree[1:], a, u)
		r, y := visit(tree[a:], n-a, v)
		if r != uint64(j.radix) {
			t.Fatal("radix")
		}
		num := new(big.Int).Mul(new(big.Int).SetUint64(l), new(big.Int).SetUint64(r))
		num.Sub(num, big.NewInt(1))
		if num.BitLen() > 8*(u+v) {
			t.Fatal("product")
		}
		num.Rsh(num, 8*uint(j.low))
		if num.BitLen() > 8*w {
			t.Fatal("carry capacity")
		}
		return num.Uint64() + 1, int(j.low) + max(x, y)
	}
	size, reads := visit(p.tree, n, p.width)
	if size != p.radix || reads+p.width != p.Probes() || p.Probes() > 28 {
		t.Fatal(size, reads, p.labels, p.radix, p.Probes())
	}
	r := rand.New(rand.NewPCG(61111, uint64(seed)))
	for trial := range 6 {
		orig, dst, back := make([]byte, n), make([]byte, n+1), make([]byte, n+1)
		dst[n], back[n] = 255, 254
		label := r.IntN(p.labels)
		if trial == 0 {
			label = 0
		}
		if trial == 1 {
			label = p.labels - 1
		}
		for j := range orig {
			if trial == 1 {
				orig[j] = 242
			} else if trial >= 2 {
				orig[j] = byte(r.IntN(243))
			}
		}
		p.Pack(dst, orig, label)
		if p.Label(dst) != label || p.Unpack(back, dst) != label || !slices.Equal(orig, back[:n]) || back[n] != 254 || dst[n] != 255 {
			t.Fatal("round trip", p.labels, trial)
		}
		for i, v := range orig {
			if p.At(dst, i) != v {
				t.Fatal("independent access", p.labels, trial, i)
			}
		}
		p.Pack(back, back, label)
		if !slices.Equal(dst[:n], back[:n]) {
			t.Fatal("in-place compression")
		}
		if p.Unpack(back, back) != label || !slices.Equal(back[:n], orig) || back[n] != 254 {
			t.Fatal("in-place expansion")
		}
	}
}

func TestBalanced(t *testing.T) {
	for n := 14; n <= MaxBytes; n++ {
		verify(t, New(min(MaxLabels, exact(n))), n)
	}
}

func TestSmallPlans(t *testing.T) {
	s := NewPlanner()
	count := 0
	for labels := 2; labels <= MaxLabels; labels++ {
		plan := s.Short(labels)
		if plan == nil {
			continue
		}
		count++
		if plan.probes > MaxProbes || plan.width > 4 {
			t.Fatal("short budget")
		}
		if labels <= 256 || labels == MaxLabels || labels%997 == 0 || labels == exact(plan.n) {
			verify(t, plan, labels)
		}
	}
	if count != 63746 {
		t.Fatal("32-bit lengths", count)
	}
	for _, p := range [][3]int{
		{2, 14, 5}, {4, 27, 7}, {8, 40, 9}, {16, 54, 8}, {32, 67, 9}, {64, 80, 10},
		{128, 94, 9}, {256, 107, 10}, {512, 120, 11}, {1024, 134, 10}, {2048, 147, 11},
		{4096, 160, 11}, {8192, 173, 14}, {16384, 187, 11}, {32768, 200, 12}, {65536, 213, 14},
		{1025, 134, 11}, {1537, 141, 12}, {2049, 147, 11}, {3073, 155, 11},
	} {
		v := s.Short(p[0])
		if v == nil || v.Bytes() != p[1] || v.Probes() != p[2] {
			t.Fatal("prescribed alphabet", p)
		}
		verify(t, v, p[0])
	}
	t.Logf("%d of %d lengths of the label alphabet fit at most 16 byte probes with 32-bit joins", count, MaxLabels-1)
}

func TestNoHeapDuringAccess(t *testing.T) {
	for _, p := range []*Plan{New(361), New(MaxLabels), NewPlanner().Short(3073)} {
		buf := make([]byte, p.Bytes())
		if a := testing.AllocsPerRun(30, func() {
			p.Pack(buf, buf, 1)
			_ = p.At(buf, len(buf)/2)
			p.Unpack(buf, buf)
		}); a != 0 {
			t.Fatal(a)
		}
	}
}
