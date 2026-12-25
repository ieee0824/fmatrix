//go:build chainbench

package blockdot

import (
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// Sweep 256-bit suffix masks instead of refining prefix classes. Charge
// every class at its full price before and after each change in population.
type supportScores [5]int

func classPrices(f, t, build, point int) supportScores {
	arm := point * f * t
	if t >= 2 && f >= 2 {
		arm = min(arm, 144*f+16*build)
	}
	guard := 13 * f * t
	if guardFeasible(f, t) {
		guard = 7*(f+t+5) + 2*(5*f+3*t+5)
	}
	return supportScores{
		min(f*t, f+t+5),
		min(3*f*t, 5*f+3*t+5),
		min(13*f*t, 17*f+13*t+45),
		arm, guard,
	}
}

func priceOptima(cols [][]int, groups, point int) supportScores {
	var build [257]int
	for i := 2; i <= 256; i++ {
		build[i] = shareTestBuild(i)
	}
	best := make([]supportScores, len(cols)+1)
	keys, epoch := make([]cutMask, groups), make([]int, groups)
	freq := make(map[cutMask]int)
	for end := 1; end <= len(cols); end++ {
		clear(freq)
		var cost supportScores
		for start := end - 1; start >= max(0, end-256); start-- {
			bit := end - start - 1
			for _, g := range cols[start] {
				var key cutMask
				n := 0
				if epoch[g] == end {
					key = keys[g]
					n = key.weight()
					f := freq[key]
					a, b := classPrices(f, n, build[n], point), classPrices(f-1, n, build[n], point)
					for q := range cost {
						cost[q] += b[q] - a[q]
					}
					freq[key] = f - 1
				}
				key[bit/64] |= uint64(1) << (bit % 64)
				n++
				f := freq[key]
				a, b := classPrices(f, n, build[n], point), classPrices(f+1, n, build[n], point)
				for q := range cost {
					cost[q] += b[q] - a[q]
				}
				freq[key] = f + 1
				keys[g], epoch[g] = key, end
			}
			for q, c := range cost {
				v := best[start][q] + c
				if start == end-1 || v < best[end][q] {
					best[end][q] = v
				}
			}
		}
	}
	return best[len(cols)]
}

// Minimum unavoidable residue of one source group, in sixteenths
// of an instruction. No sharing means a predetermined direct count.
// Otherwise at least one header incurs four reference setup steps.
func groupResidue(n int) int {
	v := 0
	for n > 0 {
		x := min(n, 4094)
		v += 16 + ((-x) & 255) + 24*(x%4)
		n -= x
	}
	return v
}

type archiveStudy int

const (
	regularArchive archiveStudy = iota
	guardArchive
	cursorArchive
)

func priceArchiveRow(t *testing.T, name string, a []int8, m, k int, study archiveStudy) {
	t.Helper()
	cols, groups := maskColumns(a, m, k)
	counts := make([]int, groups)
	for _, c := range cols {
		for _, g := range c {
			counts[g]++
		}
	}
	slots, floor := 0, 0
	for _, n := range counts {
		slots += max(1, (n+4093)/4094)
		r := groupResidue(n)
		if n >= 2 {
			r = min(64, r)
		}
		floor += r
	}
	_, opt := maskPricing(cols, groups)
	fmt.Printf("price,%s,%d,%d,%d", name, groups, slots, floor)
	for _, x := range []maskBill{maskFixed(cols, 16), maskFixed(cols, 256), opt} {
		fmt.Printf(",%d,%d,%d,%d", x.pieces, x.d, x.terms, x.refs)
	}
	exact := priceOptima(cols, groups, 73)
	rules := []ShareRule{ShareDirect, Share256, ShareTraffic, ShareBalanced, ShareA32}
	if study == guardArchive {
		rules = append(rules, ShareGuarded)
	}
	var plans []*Share4
	for i, r := range rules {
		p := TryShare4(a, m, k, r)
		if p == nil {
			t.Fatal(name, "unexpected fallback", r)
		}
		plans = append(plans, p)
		checkShareStream(t, p, a, r)
		if r == ShareGuarded || r == ShareA32 {
			checkShareTerms(t, p, a, guardFeasible)
		}
		if r == ShareGuarded && !reflect.DeepEqual(TryPrunedShare4(a, m, k, r), p) {
			t.Fatal(name, "different guarded layout")
		}
		q := &p.table
		if len(q.headers) != slots {
			t.Fatal(name, "headers")
		}
		x, y := len(q.positions), len(q.refs)
		d, u := len(q.size), len(p.direct)
		build, hRef, hRaw, chunks, tail := 0, 0, 0, 0, 0
		for _, n := range q.size {
			build += shareTestBuild(int(n))
		}
		for _, h := range q.headers {
			if h>>20&2047 != 0 {
				hRef++
			}
			n := int(h >> 8 & 4095)
			if n > 0 {
				hRaw++
			}
			for n > 0 {
				b := min(n, 256)
				chunks++
				tail += b % 4
				n -= b
			}
		}
		c, aCost := 5*d+x+y+u, 5*(d+y)+3*(x+u)
		prices := supportScores{c, aCost, 7*c + 2*aCost, 73*u + 144*y + 16*build, 7*c + 2*aCost}
		if i > 0 && prices[i-1] != exact[i-1] {
			t.Fatal(name, r, prices, exact)
		}
		if (r == ShareBalanced || r == ShareGuarded) && !reflect.DeepEqual(TryLatticeShare4(a, m, k, r), p) {
			t.Fatal(name, "different lattice layout", r)
		}
		fmt.Printf(",%d,%d,%d,%d,%d,%d,%d,%d,%d,%d", d, x, y, u, build, hRef, hRaw, chunks, tail, p.StepsA32())
	}
	best := func(indices ...int) int {
		winner := indices[0]
		for _, i := range indices[1:] {
			p, q := plans[i], plans[winner]
			if p.StepsA32() < q.StepsA32() || p.StepsA32() == q.StepsA32() && p.Bytes()+4*p.WorkLen4() < q.Bytes()+4*q.WorkLen4() {
				winner = i
			}
		}
		return winner
	}
	winner := best(0, 1, 2, 3, 4)
	actual, choice := PickShare4(a, m, k)
	if !reflect.DeepEqual(actual, plans[winner]) || choice != rules[winner] {
		t.Fatal(name, "menu")
	}
	fmt.Printf(",%d", winner)
	if study != regularArchive {
		actual, choice = PickPrunedShare4(a, m, k)
		if !reflect.DeepEqual(actual, plans[winner]) || choice != rules[winner] {
			t.Fatal(name, "pruned menu")
		}
	}
	if study == cursorArchive {
		for _, p := range []*Share4{plans[0], actual} {
			large, mixed := 0, 0
			for _, h := range p.table.headers {
				u, r := (h>>8)&4095, (h>>20)&2047
				if u >= 256 {
					large++
				}
				if u != 0 && r != 0 {
					mixed++
				}
			}
			fmt.Printf(",%d,%d", large, mixed)
			c := NewCursor4(p)
			x, _ := cursorCounterCost(p.table.headers, false)
			y, _ := cursorCounterCost(p.table.headers, true)
			if c.PreferRegisterA32() != (y <= x) {
				t.Fatal(name, "different cursor counter")
			}
			if p.Bytes() != c.Bytes() || p.WorkLen4() != c.WorkLen4() {
				t.Fatal(name, "different cursor size")
			}
		}
	}
	if study == guardArchive {
		next := best(0, 5, 4)
		actual, choice = PickGuardedShare4(a, m, k)
		if !reflect.DeepEqual(actual, plans[next]) || choice != rules[next] {
			t.Fatal(name, "guarded menu")
		}
		fmt.Printf(",%d", next)
	}
	fmt.Println()
}

func TestCursorArchive(t *testing.T) {
	visitSupportInputs(t, "FMATRIX_CURSOR_MANIFEST", 24, func(name string, a []int8, m, k int, _ []byte) {
		priceArchiveRow(t, name, a, m, k, cursorArchive)
	})
}

func TestGuardArchive(t *testing.T) {
	visitSupportInputs(t, "FMATRIX_GUARD_MANIFEST", 31, func(name string, a []int8, m, k int, _ []byte) {
		priceArchiveRow(t, name, a, m, k, guardArchive)
	})
}

func TestPriceArchive(t *testing.T) {
	visitPriceInputs(t, "FMATRIX_PRICE_MANIFEST", func(name string, a []int8, m, k int, buf []byte) {
		priceArchiveRow(t, name, a, m, k, regularArchive)
	})
}

func visitPriceInputs(t *testing.T, env string, visit func(string, []int8, int, int, []byte)) {
	t.Helper()
	visitSupportInputs(t, env, 60, visit)
}

func visitSupportInputs(t *testing.T, env string, count int, visit func(string, []int8, int, int, []byte)) {
	t.Helper()
	manifest := os.Getenv(env)
	if manifest == "" {
		t.Skip("optional local PMM1 fixtures")
	}
	f, err := os.Open(manifest)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	items, err := csv.NewReader(f).ReadAll()
	if err != nil || len(items) != count+1 {
		t.Fatal(err, len(items))
	}
	seen := map[string]bool{}
	for _, line := range items[1:] {
		name := line[1]
		if name != filepath.Base(name) || name == "" || seen[name] {
			t.Fatal("bad case")
		}
		seen[name] = true
		buf, err := os.ReadFile(filepath.Join("..", "..", "build", "factor-inputs", name+".pmm1"))
		if err != nil || len(buf) < 64 {
			t.Fatal(name, err)
		}
		word := func(i int) int { return int(binary.LittleEndian.Uint32(buf[i : i+4])) }
		m, k := word(36), word(40)
		if !panelShape(m, k) || k%4 != 0 || word(44) != 4 || word(4) != len(buf) || m > (len(buf)-64)/k {
			t.Fatal("size", name)
		}
		a := make([]int8, m*k)
		for i := range a {
			a[i] = int8(buf[64+i])
		}
		visit(name, a, m, k, buf)
	}
}
