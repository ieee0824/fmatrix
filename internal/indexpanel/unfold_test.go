//go:build !armprobe || (unfoldprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"fmatrix/internal/arbor"
)

// Unlike the streaming planner this enumerates every possible final
// repeat and inspects each ID when testing a one-split expansion.
func unfoldOneRef(rows ribRows, plan []ribStep) {
	m := len(rows.at) - 1
	for j := 1; j <= m; j++ {
		t := rows.width(j - 1)
		best := ribStep{cost: plan[j-1].cost + normalCost(t), n: 1, w: byte(t)}
		width, limit := 0, 8
		for n := 1; n <= min(4, j); n++ {
			v := rows.row(j - n)
			if len(v) == 0 || len(v) > 8 {
				break
			}
			u := len(v)
			for _, id := range v {
				if id >= 128 {
					u++
					break
				}
			}
			width, limit = max(width, len(v)), min(limit, u)
			if width > limit {
				break
			}
			c, k := ribGroup(n, width, true)
			if c += plan[j-n].cost; c < best.cost {
				best = ribStep{cost: c, n: byte(n), w: byte(width), k: k}
			}
		}
		for n := 2; t <= 8 && n <= j && rows.same(j-n, j-1); n++ {
			c := plan[j-n].cost + 14 + ribUnits(t) + 3*n
			if c < best.cost || (c == best.cost && best.k == ribCopy) {
				best = ribStep{cost: c, n: byte(n), w: byte(t), k: ribCopy}
			}
		}
		plan[j] = best
	}
	for next := plan[m]; m > 0; {
		m -= int(next.n)
		next, plan[m] = plan[m], next
	}
}

type unfoldStats struct {
	cost, opened, extra, excess, retries int
}

func unfoldRef(t *testing.T, a []int8, r *arbor.Recipe, mode unfoldMode) (*Ribbon, int, unfoldStats) {
	t.Helper()
	m := len(a) / 128
	q, err := PackQuads(a, m, 128, QuadsJump, r)
	if err != nil {
		t.Fatal(err)
	}
	raw := q.Bytes() - q.start - m
	rows, ok := ribRead(q, false)
	var s unfoldStats
	if !ok {
		return &Ribbon{*q, false}, raw, s
	}
	plan := make([]ribStep, m+1)
	credit := 0
	for lo := 0; lo < m; lo += 32 {
		hi := min(lo+32, m)
		part := ribRows{rows.at[lo : hi+1], rows.ids}
		plan[lo] = ribStep{}
		if mode == unfoldOne {
			unfoldOneRef(part, plan[lo:hi+1])
		} else {
			part.dp(plan[lo:hi+1], RibbonExpand, r)
		}
		added := 0
		if mode == unfoldBank {
			for i := lo; i < hi; {
				h := plan[i]
				if h.k == ribCopy {
					added += 2 + int(h.w)
				} else {
					added += 1 + int(h.n)*int(h.w)
				}
				i += int(h.n)
			}
			if added > credit+hi-lo+rows.at[hi]-rows.at[lo] {
				s.retries++
				plan[lo] = ribStep{}
				unfoldOneRef(part, plan[lo:hi+1])
			}
		}
		s.cost += plan[hi].cost
		size := 0
		for i := lo; i < hi; {
			h := plan[i]
			if h.k == ribCopy {
				size += 2 + int(h.w)
			} else {
				expanded := int(h.n)*int(h.w) - (rows.at[i+int(h.n)] - rows.at[i])
				s.opened += expanded
				size += 1 + int(h.n)*int(h.w)
			}
			i += int(h.n)
		}
		credit += hi - lo + rows.at[hi] - rows.at[lo] - size
		if mode == unfoldBank && credit < 0 {
			t.Fatal("negative reserve")
		}
		if delta := size - (hi - lo + rows.at[hi] - rows.at[lo]); delta > 0 {
			s.excess++
			s.extra += delta
		}
	}
	q.data = rows.encode(q, plan, r)
	return &Ribbon{*q, true}, raw, s
}

// Finite check of both bounds used for direct reservation. If a single
// group is legal, any split at the respective smaller maxima is legal.
// Ties always prefer a shorter final line over the whole group.
func TestUnfoldReserve(t *testing.T) {
	var worst [5]int
	cases := 0
	for n := 1; n <= 4; n++ {
		for code := 0; code < 1<<(3*n); code++ {
			cases++
			var v [4]int
			terms := 0
			for i := range n {
				v[i] = 1 + (code>>(3*i))&7
				terms += v[i]
			}
			var dp [5]int
			for j := 1; j <= n; j++ {
				best := dp[j-1] + normalCost(v[j-1])
				w := 0
				for h := 1; h <= j; h++ {
					w = max(w, v[j-h])
					c, _ := ribGroup(h, w, true)
					c += dp[j-h]
					if j == n && h == n && c < best {
						size := 1 + n*w
						delta := size - n - terms
						if delta > n-1 || size > 2*terms {
							t.Fatal("unsafe reservation", v[:n], delta, terms)
						}
						worst[n] = max(worst[n], delta)
					}
					best = min(best, c)
				}
				dp[j] = best
			}
		}
	}
	if cases != 4680 || worst != ([5]int{0, 0, 1, 2, 3}) {
		t.Fatal(cases, worst)
	}
	// Widths 3,6,3,6 force three extra bytes per four rows.
	r := arbor.Recipe{3, 18: 0, 19: 1, 20: 2, 21: 3, 22: 4, 23: 5}
	for _, m := range []int{4, 32, 36, 256} {
		a := make([]int8, 128*m)
		for i := range m {
			for j := range 6 {
				a[128*i+6*(i%2)+j] = 1
			}
		}
		p, e := PackUnfold(a, m, 128, &r, 9*m/2)
		if e != nil || p.Bytes() != p.start+25*m/4 || p.BackingBytes() != p.Bytes() {
			t.Fatal(m, e)
		}
		q, e := PackUnfoldOne(a, m, 128, &r, 9*m/2)
		if e != nil || q.Bytes() > q.start+m+9*m/2 {
			t.Fatal("one", m, e)
		}
		bank, e := PackUnfoldBank(a, m, 128, &r, 9*m/2)
		if e != nil || !bytes.Equal(q.data, bank.data) {
			t.Fatal("every block needs the fallback", m, e)
		}
		unfoldCheck(t, a, &r)
	}
}

// Local one-split optimum on the widths of a feasible free group.
// Rows strictly below the maximum can all split at least once. At the
// maximum we grant no such liberty. Ignoring repeats is conservative.
func unfoldSplitCost(v []int) int {
	var dp [9]int
	for j, t := range v {
		best := dp[j] + normalCost(t)
		low, high := 0, 8
		for i := j; i >= max(0, j-3); i-- {
			low = max(low, v[i])
			high = min(high, v[i]+1)
			if low > high {
				break
			}
			c, _ := ribGroup(j-i+1, low, true)
			best = min(best, dp[i]+c)
		}
		dp[j+1] = best
	}
	return dp[len(v)]
}

// Check the finite inequalities in docs/UNFOLD_BLOCK.md. Adjacent
// high-loss groups below all use maximum width three. Any split in
// the joined group can therefore only need widths up to three.
func TestUnfoldBankRatio(t *testing.T) {
	var high, positive [][]int
	for n := 1; n <= 4; n++ {
		for code := 0; code < 1<<(3*n); code++ {
			v := make([]int, n)
			w, terms := 0, 0
			for i := range v {
				v[i] = 1 + ((code >> (3 * i)) & 7)
				w = max(w, v[i])
				terms += v[i]
			}
			x, _ := ribGroup(n, w, true)
			y := unfoldSplitCost(v)
			p, d := 312*x-275*y, 1+n*w-terms-n
			if p < 481 {
				if n != 4 || w != 3 || x != 83 || (y != 93 && y != 96) || d > 0 || p < -504 {
					t.Fatal("high loss", v, p, d)
				}
				high = append(high, v)
			}
			if d > 0 && p < 1304 {
				if n != 4 || w != 3 || x != 83 || y != 92 || p != 596 {
					t.Fatal("positive growth", v, p, d)
				}
				positive = append(positive, v)
			}
		}
	}
	if len(high) != 6 || len(positive) != 2 {
		t.Fatal(high, positive)
	}
	saved := func(a, b []int) int {
		return unfoldSplitCost(a) + unfoldSplitCost(b) - unfoldSplitCost(slices.Concat(a, b))
	}
	for _, a := range high {
		for _, b := range high {
			if saved(a, b) < 6 {
				t.Fatal("neighbors", a, b)
			}
			for _, v := range positive {
				if max(saved(a, v), saved(v, b)) < 6 {
					t.Fatal("sandwich", a, v, b)
				}
			}
		}
	}
	// Equality for one isolated block. Each row can reach width 3.
	var r = arbor.Recipe{2, 19: 1, 20: 2, 21: 128}
	matrix := func(widths []int) []int8 {
		a := make([]int8, 128*len(widths))
		cols := [4][]int{nil, {0, 1, 2}, {0, 1, 3}, {3, 4, 5}}
		for i, w := range widths {
			for _, j := range cols[w] {
				a[128*i+j] = 1
			}
		}
		return a
	}
	widths := slices.Repeat([]int{2, 3, 1, 3, 0}, 4)
	widths = append(widths, 2, 3, 1, 3, 1, 3, 1, 3)
	a := matrix(widths)
	free, terms, f := unfoldRef(t, a, &r, unfoldFree)
	bank, _, b := unfoldRef(t, a, &r, unfoldBank)
	if f.cost != 550 || b.cost != 624 || b.retries != 1 || free.Bytes()-free.start != len(widths)+terms+1 || bank.Bytes() > bank.start+len(widths)+terms {
		t.Fatal("equality", f, b)
	}
	unfoldCheck(t, a, &r)
	// Saved bytes from one preceding empty block pay for the extra
	// byte. A mistaken hint must not change the selected groups.
	a = append(make([]int8, 32*128), a...)
	w, _, d := unfoldRef(t, a, &r, unfoldBank)
	p, e := PackUnfoldBank(a, len(a)/128, 128, &r, terms)
	if e != nil || d.retries != 0 || !bytes.Equal(w.data, p.data) {
		t.Fatal("credit", d, e)
	}
	unfoldCheck(t, a, &r)
	// 13B free, 12B one, 14B unexpanded. With 12B reserved, success
	// of the one-split writer would silently change a correct free group.
	a = matrix([]int{1, 3, 3, 3})
	a[2*128+3], a[2*128+6] = 0, 1 // keep the three width-three rows distinct from their neighbors
	for _, hint := range []int{8, 9, 10, 11} {
		p, e = PackUnfoldBank(a, 4, 128, &r, hint)
		if e != nil || p.Bytes() != p.start+13 {
			t.Fatal("wrong hint", hint, e)
		}
	}
}

func unfoldCheck(t *testing.T, a []int8, r *arbor.Recipe) {
	t.Helper()
	old, recipe := slices.Clone(a), *r
	m := len(a) / 128
	var b [512]int8
	for i := range b {
		b[i] = int8(i*173 - 128)
	}
	dst, expected := make([]int32, m*4), make([]int32, m*4)
	for i, x := range a {
		for j := range 4 {
			expected[4*(i/128)+j] += int32(x) * int32(b[(i%128)*4+j])
		}
	}
	for _, policy := range []unfoldMode{unfoldFree, unfoldOne, unfoldBank} {
		want, raw, _ := unfoldRef(t, a, r, policy)
		w := make([]uint32, want.WorkLen4())
		limit := unfoldReserve(m, raw, 2*r.Count(), policy)
		for _, hint := range []int{-1, 0, raw / 2, raw - 1, raw, raw + 1, 128 * m, 128*m + 1, int(^uint(0) >> 1)} {
			p, e := packUnfold(a, m, 128, r, hint, policy)
			if e != nil || p.m != m || p.mode != QuadsJump || p.signed != want.signed || p.start != want.start || !bytes.Equal(p.data, want.data) ||
				p.BackingBytes() > want.start+limit || p.WorkLen4() != len(w) {
				t.Fatalf("plan m=%d mode=%v hint=%d raw=%d err=%v", m, policy, hint, raw, e)
			}
			if e := p.Mul4(dst, b[:], w); e != nil || !slices.Equal(dst, expected) {
				t.Fatalf("product m=%d mode=%v hint=%d err=%v", m, policy, hint, e)
			}
		}
	}
	if *r != recipe || !slices.Equal(a, old) {
		t.Fatal("mutated input")
	}
}

func TestUnfold(t *testing.T) {
	rng := rand.New(rand.NewPCG(11, 32))
	r := arbor.Recipe{5, 2: 0x27, 18: 0, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129, 24: 4, 25: 130, 26: 5, 27: 131}
	for _, m := range []int{1, 2, 3, 4, 7, 31, 32, 33, 63, 64, 65, 127, 128, 255, 256, 513} {
		a := make([]int8, m*128+m%4)[m%4:]
		unfoldCheck(t, a, &arbor.Recipe{})
		for i := range m {
			if i > 0 && (i%32 == 0 || rng.IntN(3) == 0) {
				copy(a[128*i:], a[128*(i-1):128*i])
				continue
			}
			for j := range 1 + i%22 {
				a[i*128+j] = int8(rng.IntN(2))
			}
		}
		unfoldCheck(t, a, &r)
		for j := range 128 {
			a[128*(m-1)+j] = 1
		}
		unfoldCheck(t, a, &arbor.Recipe{})
		unfoldCheck(t, a, &arbor.Recipe{1, 19: 1})
	}
	// A nested sum opens repeatedly to join a width-four group.
	a := make([]int8, 128*4)
	for i := range 4 {
		for j := range 4 {
			a[128*i+4*(i%2)+j] = 1
		}
	}
	unfoldCheck(t, a, &arbor.Recipe{3, 19: 1, 20: 2, 21: 3, 22: 128, 23: 129})
}

func TestUnfoldReject(t *testing.T) {
	var r arbor.Recipe
	a := make([]int8, 33*128)
	for _, policy := range []unfoldMode{unfoldFree, unfoldOne, unfoldBank} {
		for _, v := range []struct {
			m, k int
			r    *arbor.Recipe
		}{{0, 128, &r}, {32, 128, &r}, {33, 127, &r}, {33, 128, nil}, {33, 128, &arbor.Recipe{1}}, {33, 128, &arbor.Recipe{1, 1, 19: 1}}} {
			if _, e := packUnfold(a, v.m, v.k, v.r, 0, policy); e != ErrShape {
				t.Fatal(v, e)
			}
		}
		for _, j := range []int{0, 1, 127, 128, 4095, 4096, len(a) - 1} {
			for _, x := range []int8{-128, -1, 2, 64, 127} {
				a[j] = x
				if _, e := packUnfold(a, 33, 128, &r, 0, policy); e != ErrShape {
					t.Fatal(policy, j, x, e)
				}
				a[j] = 0
			}
		}
	}
}

func TestUnfoldAudit(t *testing.T) {
	if os.Getenv("FMATRIX_UNFOLD_AUDIT") != "1" {
		t.Skip("optional local ribbon fixtures")
	}
	load := func(name string) [][]string {
		f, e := os.Open("../../results/row-order/ribbon/" + name + ".csv")
		if e != nil {
			t.Fatal(e)
		}
		defer f.Close()
		v, e := csv.NewReader(f).ReadAll()
		if e != nil {
			t.Fatal(e)
		}
		return v[1:]
	}
	num := func(s string) int {
		v, e := strconv.Atoi(s)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	digest := func(v []byte) string { return fmt.Sprintf("%x", sha256.Sum256(v)) }
	cases, plans := load("cases"), load("plans")
	if len(cases) != 42 || len(plans) != 8*len(cases) {
		t.Fatal("fixture count")
	}
	type totals struct {
		cases, rows, blocks, plain, expand, cross, greedy               int
		scan, opened, extra, excess, encoded, reserved, allocs, retries int
	}
	bands := make(map[string]totals)
	digests := [3][]byte{}
	for i, row := range cases {
		name, m, hint := row[0], num(row[1]), num(row[17])
		data, e := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + 128*m + 512
		at := end + ((16*m + 31) &^ 31)
		if e != nil || len(data) < at+arbor.Size*arbor.Choices || digest(data[64:end]) != row[7] ||
			digest(data[end:end+16*m]) != row[8] || digest(data[at:at+arbor.Size*arbor.Choices]) != row[15] ||
			hint != int(binary.LittleEndian.Uint32(data[at:])) {
			t.Fatal("fixture", name, e)
		}
		a, b := make([]int8, 128*m), make([]int8, 512)
		for j := range a {
			a[j] = int8(data[64+j])
		}
		for j := range b {
			b[j] = int8(data[end-512+j])
		}
		r := (*arbor.Recipe)(data[at+arbor.Center*arbor.Size:])
		band := row[9]
		if strings.HasPrefix(band, "piece") {
			band = "piece"
		} else if band != "public" && band != "columns" {
			band = "held"
		}
		control := func(mode RibbonMode) int {
			ref := plans[8*i+int(mode)]
			if ref[0] != name {
				t.Fatal(name, "reference")
			}
			return num(ref[4])
		}
		full, limited := 0, 0
		for _, policy := range []unfoldMode{unfoldFree, unfoldOne, unfoldBank} {
			want, raw, stats := unfoldRef(t, a, r, policy)
			if raw != hint || !want.signed || stats.cost < control(RibbonExpand) || (policy == unfoldOne && (stats.cost < full || stats.excess != 0)) || (policy == unfoldBank && (stats.cost < full || stats.cost > limited)) {
				t.Fatal(name, policy, raw, hint, stats)
			}
			if policy == unfoldFree {
				full = stats.cost
			} else if policy == unfoldOne {
				limited = stats.cost
			}
			var p *Ribbon
			allocs := testing.AllocsPerRun(1, func() { p, e = packUnfold(a, m, 128, r, hint, policy) })
			if e != nil || !bytes.Equal(p.data, want.data) || p.BackingBytes() != p.start+unfoldReserve(m, hint, 2*r.Count(), policy) {
				t.Fatal(name, policy, e)
			}
			sum := sha256.Sum256(p.data)
			digests[policy] = append(digests[policy], name...)
			digests[policy] = append(digests[policy], 0)
			digests[policy] = append(digests[policy], sum[:]...)
			dst := make([]int32, 4*m)
			if e := p.Mul4(dst, b, make([]uint32, p.WorkLen4())); e != nil {
				t.Fatal(name, e)
			}
			for j, v := range dst {
				if v != int32(binary.LittleEndian.Uint32(data[end+4*j:])) {
					t.Fatal(name, policy, j)
				}
			}
			for _, tag := range []string{band, "all"} {
				key := fmt.Sprintf("%s mode=%v", tag, policy)
				s := bands[key]
				s.cases++
				s.rows += m
				s.blocks += (m + 31) / 32
				s.plain += p.start + m + hint
				s.expand += control(RibbonExpand)
				s.cross += control(RibbonCross)
				s.greedy += control(RibbonGreedy)
				s.scan += stats.cost
				s.opened += stats.opened
				s.extra += stats.extra
				s.excess += stats.excess
				s.retries += stats.retries
				s.encoded += p.Bytes()
				s.reserved += p.BackingBytes()
				s.allocs += int(allocs)
				bands[key] = s
			}
		}
	}
	// Independently generated in tools/unfold_bound.py using free,
	// one and bank-one, in the order of ribbon/cases.csv.
	check := [...]string{
		"64555eabd1690ecb43652edaeabdaa67a9e4112680aa415062423e7d31b36b3a",
		"5f60fb650afeed90ddeedd7823f56759ff8554a29760eeefb870507fe750d78e",
		"f25f177deb8b5017878d609fd03e96b0cea12f6c27cf946254c71e6af7e084f2",
	}
	for j, v := range digests {
		if digest(v) != check[j] {
			t.Fatal("digest chain", j, digest(v))
		}
	}
	for _, band := range []string{"public", "columns", "piece", "held", "all"} {
		for _, policy := range []unfoldMode{unfoldFree, unfoldOne, unfoldBank} {
			key := fmt.Sprintf("%s mode=%v", band, policy)
			t.Logf("%s %+v", key, bands[key])
		}
	}
}
