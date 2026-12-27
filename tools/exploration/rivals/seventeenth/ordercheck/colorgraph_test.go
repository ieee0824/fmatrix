// ../graph/PARTIAL.md §§7–11 の独立検算。マスクから包含グラフを作り、
// 階数と単独列の剰余、(13)–(16) の整数条件、239語の準備と12ビットの
// 行指定を検査する。full では2頂点削除、共通隣人の上限を与える4列の
// 組、6頂点版で全ての二元補正リストを許した最小費用も検査する。
// 任意の整数辞書を応答ベクトルへ移す論証や、128列の全辞書の列挙を
// 自動化したものではない。183語は下限、239語の最適性はキー固定時。
package main

import (
	"math/bits"
	"os"
	"testing"
)

type colorGraphRow struct {
	left, right int // 入力行番号 0..63, 64..119
	color       int // 120..127 または無着色なら -1
}

type colorGraphInstance struct {
	label [120]int
	adj   [120][]int
	rows  []colorGraphRow
}

func newColorGraph(t *testing.T) *colorGraphInstance {
	t.Helper()
	g := new(colorGraphInstance)
	var left, right []int
	for x := 0; x < 256; x++ {
		switch x {
		case 0x33, 0xc3, 0x3c, 0xcc, 0x55, 0xaa:
			continue // 1256, 1278, 3456, 3478, 1357, 2468
		}
		switch bits.OnesCount8(uint8(x)) {
		case 4:
			left = append(left, x)
		case 3:
			right = append(right, x)
		}
	}
	if len(left) != 64 || len(right) != 56 || right[0] != 7 {
		t.Fatalf("label counts %d,%d or root 123", len(left), len(right))
	}
	copy(g.label[:], left)
	copy(g.label[64:], right)
	var colorCount [8]int
	var marks [120]int
	for i, a := range left {
		for k, b := range right {
			j := k + 64
			g.rows = append(g.rows, colorGraphRow{i, j, -1})
			if a&b != b {
				continue
			}
			c := a ^ b
			if bits.OnesCount(uint(c)) != 1 || (marks[i]|marks[j])&c != 0 {
				t.Fatalf("repeated or invalid color i=%d j=%d c=%d", i, j, c)
			}
			marks[i] |= c
			marks[j] |= c
			idx := bits.TrailingZeros(uint(c))
			colorCount[idx]++
			g.rows = append(g.rows, colorGraphRow{i, j, 120 + idx})
			g.adj[i] = append(g.adj[i], j)
			g.adj[j] = append(g.adj[j], i)
		}
	}
	five := 0
	for i, neighbors := range g.adj {
		if len(neighbors) == 5 && i >= 64 {
			five++
		} else if len(neighbors) != 4 {
			t.Fatalf("degree[%d]=%d", i, len(neighbors))
		}
	}
	if len(g.rows) != 3840 || five != 32 || len(g.adj[64]) != 5 {
		t.Fatalf("rows=%d degree-five=%d root degree=%d", len(g.rows), five, len(g.adj[64]))
	}
	for i, n := range colorCount {
		if n != 32 {
			t.Fatalf("color[%d]=%d", i, n)
		}
	}
	return g
}

type colorGraphMask [2]uint64

func (m *colorGraphMask) set(i int) { m[i/64] |= 1 << (i % 64) }

type colorGraphSpace struct {
	pivot [128]colorGraphMask
	rank  int
}

func (s *colorGraphSpace) remainder(m colorGraphMask) colorGraphMask {
	for i := range s.pivot {
		if m[i/64]&(1<<(i%64)) != 0 {
			m[0] ^= s.pivot[i][0]
			m[1] ^= s.pivot[i][1]
		}
	}
	return m
}

func (s *colorGraphSpace) add(m colorGraphMask) {
	m = s.remainder(m)
	for j, word := range m {
		if word != 0 {
			s.pivot[64*j+bits.TrailingZeros64(word)] = m
			s.rank++
			return
		}
	}
}

// (12) を証明中の8ビット写像に頼らず、単独列の正規形から計算。
func (s *colorGraphSpace) extraBound() int {
	classes := make(map[colorGraphMask]bool)
	for i := 0; i < 128; i++ {
		var m colorGraphMask
		m.set(i)
		classes[s.remainder(m)] = true
	}
	delete(classes, colorGraphMask{})
	return len(classes) - (128 - s.rank)
}

func TestColorGraphRanks(t *testing.T) {
	g := newColorGraph(t)
	var colored, all colorGraphSpace
	for _, e := range g.rows {
		var m colorGraphMask
		m.set(e.left)
		m.set(e.right)
		if e.color >= 0 {
			m.set(e.color)
			colored.add(m)
		}
		all.add(m)
	}
	id := make(map[int]int)
	for i, v := range g.label {
		id[v] = i
	}
	var extra colorGraphMask
	for _, v := range []int{0x07, 0x19, 0x1e} { // 123, 145, 2345
		i, ok := id[v]
		if !ok {
			t.Fatalf("missing label %x", v)
		}
		extra.set(i)
	}
	extended := colored
	extended.add(extra)
	for _, tc := range []struct {
		name        string
		space       *colorGraphSpace
		rank, bound int
	}{
		{"colored", &colored, 119, 119},
		{"colored+1", &extended, 120, 120},
		{"all", &all, 127, 0},
	} {
		if b := tc.space.extraBound(); tc.space.rank != tc.rank || b != tc.bound {
			t.Errorf("%s rank=%d extra=%d, want %d,%d", tc.name, tc.space.rank, b, tc.rank, tc.bound)
		}
	}
}

// (13) の整数Dの最大値と (14) の2項を直接調べる。T固定の連続な
// 積の単調性や、範囲を三分して得た定数は検算器側では使わない。
func TestColorGraphLower183(t *testing.T) {
	const n = 3584
	for b := 1; b < 182; b++ {
		for p := 1; p+b <= 182; p++ {
			lo, hi := b, b*p+1
			for hi-lo > 1 {
				d := (lo + hi) / 2
				if d*(d-b) <= 2*b*p*(p-1) {
					lo = d
				} else {
					hi = d
				}
			}
			c := 2*b + 189 // 28L
			if 28*(lo-b) > c*(p-1) || (2*b*784-c*c)*(p-1) > 28*b*(c-56) {
				t.Fatalf("linear envelope b=%d p=%d D=%d", b, p, lo)
			}
		}
	}
	maxExtra := 0
	for a := 1; a < 182; a++ {
		for b := 1; a+b <= 182; b++ {
			if a*b < n {
				continue
			}
			if min(a, b) < 20 {
				t.Fatalf("small side (%d,%d)", a, b)
			}
			m := int64(28 * (a*b - n))
			x, y := int64(26*a-189), int64(26*b-189)
			if m*(x+y) >= 121*x*y {
				t.Fatalf("excess bound (%d,%d)", a, b)
			}
			maxExtra = max(maxExtra, int(m/x+m/y))
			if a >= 120 && b*(56+a-120) >= n {
				t.Fatalf("large class (%d,%d)", a, b)
			}
		}
	}
	if maxExtra != 120 {
		t.Fatalf("largest integer sum %d, want 120", maxExtra)
	}
}

// §11。1語しかない頂点を片側に集めた場合の全ての(p,d)と、
// 最終段で可能な基準の変更を両側・全8色で照合する。
func TestColorGraphFixed239(t *testing.T) {
	g := newColorGraph(t)
	for _, left := range []bool{false, true} {
		size := 56
		if left {
			size = 64
		}
		for p := 2; p <= size; p++ {
			if 2*(p-2) >= 4*p {
				t.Fatalf("two-word witness p=%d", p)
			}
			for d := 2; d <= p; d++ {
				budget := p - 2 - (120-size)*(d-2)
				if budget >= 0 && d*budget >= p*max(0, 5-d) {
					t.Fatalf("unexcluded size=%d p=%d d=%d", size, p, d)
				}
			}
		}
		for color := 0; color < 8; color++ {
			seen := make(map[[8]uint16]bool)
			for i, mask := range g.label {
				var v [8]uint16
				for k := range v {
					v[k] = uint16((mask >> k) & 1)
				}
				if seen[v] {
					t.Fatalf("original label collision v=%v", v)
				}
				seen[v] = true
				if (i < 64) != left {
					continue
				}
				if left {
					v[color]++
				} else {
					v[color]--
				}
				if seen[v] {
					t.Fatalf("changed label collision v=%v", v)
				}
				seen[v] = true
			}
		}
	}
}

// 左の2区間は 0..63, 64..127、右の2区間は 183..128, 183..238。
func colorGraphAddress(v int, marked bool) int {
	if v < 64 {
		if marked {
			return v + 64
		}
		return v
	}
	if marked {
		return 183 + (v - 64)
	}
	return 183 - (v - 64)
}

func TestColorGraphTable239(t *testing.T) {
	g := newColorGraph(t)
	var plan [][3]byte
	var built [239]bool
	for i := range g.label {
		built[colorGraphAddress(i, false)] = true
	}
	const root = 64
	for depth := 1; depth <= 7; depth++ {
		for v, label := range g.label {
			if bits.OnesCount(uint(label^g.label[root])) != depth {
				continue
			}
			parent, bit := -1, 256
			for _, u := range g.adj[v] {
				change := label ^ g.label[u]
				if bits.OnesCount(uint(g.label[u]^g.label[root])) == depth-1 && change < bit {
					parent, bit = u, change
				}
			}
			if parent < 0 {
				t.Fatalf("no parent of %d at depth %d", v, depth)
			}
			p, dst := colorGraphAddress(parent, true), colorGraphAddress(v, true)
			if !built[p] || built[dst] {
				t.Fatalf("invalid table move %d -> %d", p, dst)
			}
			if parent == root {
				p = 255
			}
			built[dst] = true
			plan = append(plan, [3]byte{byte(v), byte(p), byte(120 + bits.TrailingZeros(uint(bit)))})
		}
	}
	if len(plan) != 119 {
		t.Fatalf("plan length %d", len(plan))
	}
	for i, ok := range built {
		if !ok {
			t.Fatalf("missing table address %d", i)
		}
	}

	// 右番地の表を左ラベルの立ったビットを外す順に作る。
	// 逆に、符号化時の辺番号は元の色より小さい選択色の個数から求める。
	var lookup [256]byte
	for i, m := range g.label[:64] {
		for j := 0; j < 4; j++ {
			bit := m & -m
			want := g.label[i] ^ bit
			which := -1
			for k := 64; k < 120; k++ {
				if g.label[k] == want {
					which = k
					break
				}
			}
			if which < 0 {
				t.Fatal("missing right subset")
			}
			lookup[4*i+j] = byte(colorGraphAddress(which, true))
			m ^= bit
		}
	}
	// 2行3バイト、全行を巡回置換してからパック。
	var packed [5760]byte
	order := func(i int) colorGraphRow { return g.rows[(37*i+95)%len(g.rows)] }
	var seen [4096]bool
	for i := range g.rows {
		e := order(i)
		high := e.right - 64
		if e.color >= 0 {
			high = 56 + bits.OnesCount(uint(g.label[e.left]&((1<<(e.color-120))-1)))
		}
		code := high<<6 | e.left
		if seen[code] {
			t.Fatalf("duplicate code %d", code)
		}
		seen[code] = true
		off := 3 * (i / 2)
		if i%2 == 0 {
			packed[off] = byte(code)
			packed[off+1] = byte(code >> 8)
		} else {
			packed[off+1] |= byte(code << 4)
			packed[off+2] = byte(code >> 4)
		}
	}
	for trial := 0; trial < 34; trial++ {
		var input [128][4]int8
		switch trial {
		case 32:
			for v := range input {
				input[v] = [4]int8{-128, 127, -1, 0}
			}
		case 33:
			for v := range input {
				for lane := range input[v] {
					input[v][lane] = int8(83*v + 57*lane + 117)
				}
			}
		default:
			for lane := 0; lane < 4; lane++ {
				input[4*trial+lane][lane] = 1
			}
		}
		var work [239][4]int16
		for v := range g.label {
			for lane, x := range input[v] {
				work[colorGraphAddress(v, false)][lane] = int16(x)
			}
		}
		ops := 0
		for _, rec := range plan {
			dst := colorGraphAddress(int(rec[0]), true)
			for lane, x := range input[rec[2]] {
				work[dst][lane] = int16(x)
				if rec[1] != 255 {
					work[dst][lane] -= work[rec[1]][lane]
				}
			}
			if rec[1] != 255 {
				ops++
			}
		}
		for _, rec := range plan {
			v := int(rec[0])
			for lane, x := range work[colorGraphAddress(v, false)] {
				work[colorGraphAddress(v, true)][lane] += x
			}
			ops++
		}
		if ops != 233 {
			t.Fatalf("setup uses %d additions, want 233", ops)
		}
		for i := range g.rows {
			off := 3 * (i / 2)
			code := int(packed[off]) | int(packed[off+1]&15)<<8
			if i%2 != 0 {
				code = int(packed[off+1]>>4) | int(packed[off+2])<<4
			}
			x, y := code&63, code>>6
			l, r := x, 183-y
			if y >= 56 {
				l, r = x+64, int(lookup[4*x+y-56])
			}
			e := order(i)
			for lane := 0; lane < 4; lane++ {
				want := int32(input[e.left][lane]) + int32(input[e.right][lane])
				if e.color >= 0 {
					want += int32(input[e.color][lane])
				}
				if got := int32(work[l][lane] + work[r][lane]); got != want {
					t.Fatalf("trial=%d row=%d lane=%d pair=(%d,%d): %d != %d", trial, i, lane, l, r, got, want)
				}
			}
		}
	}
}

func TestColorGraphFull(t *testing.T) {
	if os.Getenv("FMATRIX_ORDER") != "full" {
		t.Skip("set FMATRIX_ORDER=full for the deletion and pair checks")
	}
	g := newColorGraph(t)
	// §10.2の迂回路を仮定せず、削除後のグラフそのものを探索。
	deletions := 0
	for x := 0; x < 120; x++ {
		for y := x + 1; y < 120; y++ {
			var used [120]bool
			used[x], used[y] = true, true
			start := 0
			for used[start] {
				start++
			}
			var q [120]int
			used[start], q[0] = true, start
			n := 1
			for j := 0; j < n; j++ {
				for _, w := range g.adj[q[j]] {
					if !used[w] {
						used[w], q[n] = true, w
						n++
					}
				}
			}
			if n != 118 {
				t.Fatalf("deleted %d,%d reached %d of 118", x, y, n)
			}
			deletions++
		}
	}
	// §10.1。同じ像を持つ無着色2行を列挙して4列にまとめ、
	// 同一の4列が別の像でも現れる場合を含めて数える。
	var byImage [256][]colorGraphMask
	for _, e := range g.rows {
		if e.color >= 0 {
			continue
		}
		im := g.label[e.left] ^ g.label[e.right]
		var support colorGraphMask
		support.set(e.left)
		support.set(e.right)
		byImage[im] = append(byImage[im], support)
	}
	count := make(map[colorGraphMask]int)
	pairs, maxRows, maxPairs := 0, 0, 0
	for im, group := range byImage {
		if (len(group) > 0) != (bits.OnesCount(uint(im))%2 != 0) {
			t.Fatalf("wrong image %x with %d rows", im, len(group))
		}
		maxRows = max(maxRows, len(group))
		for i, x := range group {
			for _, y := range group[:i] {
				if x[0]&y[0] != 0 || x[1]&y[1] != 0 {
					t.Fatalf("not a matching at %x", im)
				}
				z := colorGraphMask{x[0] ^ y[0], x[1] ^ y[1]}
				count[z]++
				maxPairs = max(maxPairs, count[z])
				pairs++
			}
		}
	}
	if deletions != 7140 || maxPairs > 2 || maxRows != 32 {
		t.Fatalf("deletions=%d rows/image=%d pairs/support=%d", deletions, maxRows, maxPairs)
	}
	t.Logf("%d deletions, %d same-image pairs, max %d rows/image, max %d pairs/support",
		deletions, pairs, maxRows, maxPairs)
}

// 3色の小型版。左は2色集合3個、右は単色3個。補正係数は各語
// について法2で全8通り、リストはその任意の非空部分集合とする。
// 最初の左リストだけは全リストの平行移動で0を含むように正規化。
// 各右リストは独立に最小化できる。無着色のための左3集合と、
// 着色のための平行移動した左2集合の全てを打つ最小部分集合を求める。
func TestColorGraphListsFull(t *testing.T) {
	if os.Getenv("FMATRIX_ORDER") != "full" {
		t.Skip("set FMATRIX_ORDER=full for the small dictionary enumeration")
	}
	left := [3]int{3, 5, 6}
	right := [3]int{1, 2, 4}
	var shifted [256][8]int
	var lists [9][]int
	for s := 1; s < 256; s++ {
		n := bits.OnesCount(uint(s))
		lists[n] = append(lists[n], s)
		for c := 0; c < 8; c++ {
			for x := 0; x < 8; x++ {
				if s&(1<<x) != 0 {
					shifted[s][c] |= 1 << (x ^ c)
				}
			}
		}
	}
	// Requiring size <= 11 omits no improving solution. A common 0
	// plus the shifted incidence labels, rooted at 1, attains 11.
	best, tried := 12, 0
	var selected [3]int
	var visit func(int, int)
	visit = func(i, used int) {
		if i < 3 {
			for size := 1; size <= 8 && used+size+(2-i)+3 < best; size++ {
				for _, mask := range lists[size] {
					if i == 0 && mask&1 == 0 {
						continue
					}
					selected[i] = mask
					visit(i+1, used+size)
				}
			}
			return
		}
		tried++
		total := used
		for j, v := range right {
			var req [5]int
			copy(req[:], selected[:])
			n := 3
			for k, u := range left {
				if u&v == v {
					req[n] = shifted[selected[k]][u^v]
					n++
				}
			}
			// A feasible right list has to beat best after reserving
			// one word for each remaining right vertex.
			found := 0
			for size := 1; size <= 8 && total+size+(2-j) < best && found == 0; size++ {
				for _, mask := range lists[size] {
					if mask&req[0] != 0 && mask&req[1] != 0 && mask&req[2] != 0 &&
						mask&req[3] != 0 && mask&req[4] != 0 {
						found = size
						break
					}
				}
			}
			if found == 0 {
				return
			}
			total += found
		}
		best = total
	}
	visit(0, 0)
	if best != 11 {
		t.Fatalf("three-color minimum %d, want 11", best)
	}
	t.Logf("three colors: %d left triples tested, optimum %d words", tried, best)
}
