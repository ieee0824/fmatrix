//go:build !armprobe

package arbor

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/csv"
	"fmt"
	"math/rand/v2"
	"os"
	"strconv"
	"strings"
	"testing"
)

func TestExtendBlock(t *testing.T) {
	rng := rand.New(rand.NewPCG(128, 255))
	var got [extendIDs]uint64
	for m := 1; m <= 64; m++ {
		a := make([]int8, m*MaxK+m%8)[m%8:]
		var want [MaxK]uint64
		for i := range a {
			a[i] = int8(rng.IntN(2))
			want[i%MaxK] |= uint64(a[i]) << (i / MaxK)
		}
		if !extendBlock(&got, a) || [MaxK]uint64(got[:]) != want {
			t.Fatal("partial transpose", m)
		}
		for bit := 1; bit < 8; bit++ {
			at := len(a) - 1 - (m+bit)%MaxK
			a[at] ^= 1 << bit
			if extendBlock(&got, a) {
				t.Fatal("accepted invalid byte", m, at, bit)
			}
			a[at] ^= 1 << bit
		}
	}
}

// Compare the heap with an independent search that scans all rows and all
// candidates anew at every step. A row is a small bitset of live ID indices.
func checkExtendHeap(t *testing.T, ids []byte, rows []uint64) {
	t.Helper()
	var state extendState
	for _, x := range ids {
		state.rows[x] = make([]uint64, (len(rows)+63)/64)
	}
	terms := 0
	for i, row := range rows {
		for j, x := range ids {
			if row>>j&1 != 0 {
				state.rows[x][i/64] |= 1 << (i % 64)
				state.freq[x]++
				terms++
			}
		}
	}
	var got []byte
	var count int
	if len(rows) <= 65535 {
		got, count = extendPairs[uint16](&state, ids, terms)
	} else {
		got, count = extendPairs[int](&state, ids, terms)
	}
	var want []byte
	for len(want) < 512 {
		var selected uint64
		best, x, y := 10, byte(0), byte(0)
		for i, a := range ids {
			for j := i + 1; j < len(ids); j++ {
				mask := uint64(1)<<i | uint64(1)<<j
				n := 0
				for _, v := range rows {
					if v&mask == mask {
						n++
					}
				}
				if n > best {
					best, x, y, selected = n, a, ids[j], mask
				}
			}
		}
		if best == 10 {
			break
		}
		want = append(want, x, y)
		terms -= best
		for i, row := range rows {
			if row&selected == selected {
				rows[i] &^= selected
			}
		}
	}
	if !bytes.Equal(got, want) || count != terms {
		t.Fatalf("got %x, %d terms, want %x, %d terms", got, count, want, terms)
	}
}

func TestExtendHeap(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 256))
	ids := []byte{0, 1, 2, 7, 12, 63, 127, 128, 154, 201, 253, 254}
	for _, n := range []int{10, 11, 63, 64, 65, 193, 501} {
		rows := make([]uint64, n)
		for i := range rows {
			// Many ties, stale maxima and disjoint residual pairs.
			rows[i] = rng.Uint64()
			if n <= 11 || i%5 == 0 {
				rows[i] = ^uint64(0)
			}
		}
		checkExtendHeap(t, ids, rows)
	}
	rows := make([]uint64, 65537)
	for i := range rows {
		rows[i] = 7
	}
	rows[0] = 6 // (1, 254) beats both lexicographically earlier pairs by one.
	checkExtendHeap(t, []byte{0, 1, 254}, rows)
}

func TestExtendSized(t *testing.T) {
	rng := rand.New(rand.NewPCG(2, 510))
	for _, k := range []int{1, 7, 127, 128} {
		for _, m := range []int{1, 65, 1025} {
			a := make([]int8, m*k)
			for i := range a {
				a[i] = int8(rng.IntN(2))
			}
			base, terms, err := DesignSized(a, m, k)
			if err != nil {
				t.Fatal(err)
			}
			original := base
			pairs, n, err := ExtendSized(a, m, k, &base, terms)
			if err != nil || base != original || n > terms || n < 0 {
				t.Fatal("plan", m, k, err)
			}
			if k == 128 && m == 1025 && (base.Count() != 127 || len(pairs) != 512) {
				t.Fatal("full budget", base.Count(), len(pairs))
			}
			if k != 128 || base.Count() != 127 {
				if len(pairs) != 0 || n != terms {
					t.Fatal("unexpected extension", m, k)
				}
			} else {
				extendLengths(t, a, &base, pairs, terms, n)
				// Moving a row across a 64-bit boundary preserves every
				// intersection and every deterministic tie in the search.
				for i := range m / 2 {
					for j := range k {
						p, q := i*k+j, (m-1-i)*k+j
						a[p], a[q] = a[q], a[p]
					}
				}
				second, after, err := ExtendSized(a, m, k, &base, terms)
				if err != nil || after != n || !bytes.Equal(second, pairs) {
					t.Fatal("row permutation", m, k, err)
				}
			}
			if _, _, err := ExtendSized(a, m, k, &base, terms+1); err == nil {
				t.Fatal("inconsistent count")
			}
			a[len(a)-1] = -128
			if _, _, err := ExtendSized(a, m, k, &base, terms); err == nil {
				t.Fatal("invalid final byte")
			}
		}
	}
	for _, r := range []*Recipe{nil, {1}, {0, 1}, {255}} {
		if _, _, err := ExtendSized([]int8{0}, 1, 1, r, 0); err == nil {
			t.Fatal("invalid recipe")
		}
	}
	for _, shape := range [][2]int{{0, 1}, {1, 0}, {1, 129}, {1, 2}, {1 << 30, 128}} {
		if _, _, err := ExtendSized([]int8{0}, shape[0], shape[1], &Recipe{}, 0); err == nil {
			t.Fatal("invalid dimensions")
		}
	}
}

// Replay one row at a time, without the transposed representation.
func extendLengths(t *testing.T, a []int8, base *Recipe, pairs []byte, before, after int) []int {
	t.Helper()
	if len(pairs)%2 != 0 || len(pairs) > 512 {
		t.Fatal("extension size")
	}
	lengths := make([]int, len(a)/MaxK)
	uses := make([]int, len(pairs)/2)
	for i := range uses {
		if pairs[2*i] >= pairs[2*i+1] || pairs[2*i+1] == 255 {
			t.Fatal("new child or invalid order")
		}
	}
	for row := range lengths {
		var on [extendIDs]bool
		n := 0
		for j, x := range a[row*MaxK : (row+1)*MaxK] {
			on[j] = (x != 0) != base.Flipped(j)
			if on[j] {
				n++
			}
		}
		for i := range base.Count() {
			x, y := base.Pair(i)
			if on[x] && on[y] {
				on[x], on[y], on[MaxK+i] = false, false, true
				n--
			}
		}
		before -= n
		for i := range uses {
			x, y := pairs[2*i], pairs[2*i+1]
			if on[x] && on[y] {
				on[x], on[y] = false, false
				n--
				uses[i]++
			}
		}
		after -= n
		lengths[row] = n
	}
	for _, u := range uses {
		if u < 11 {
			t.Fatal("low-frequency extension", u)
		}
	}
	if before != 0 || after != 0 {
		t.Fatal("residual count error", before, after)
	}
	return lengths
}

// The triple model in RIVAL_REVIEW_IV.md is an independent downstream
// check on the distribution of lengths, including the original row order.
func extendTriple(lengths []int, d int) (left, ops int) {
	left = (18 + 2*d + 3) &^ 3
	ops = 1586
	if d > 0 {
		ops = 1607 + 14*d
	}
	for lo := 0; lo < len(lengths); lo += 256 {
		var seen [129]bool
		ops += 5
		left++
		for _, n := range lengths[lo:min(lo+256, len(lengths))] {
			w := (n + 2) / 3
			left += 4*w + 1
			ops += 10 + 4*n + w
			if n == 0 {
				ops -= 5
			} else if n < 3 {
				left--
			}
			if !seen[n] {
				seen[n] = true
				left += 2
				switch {
				case n == 0:
					ops += 17
				case n < 3:
					ops += 13
				default:
					ops += 19
				}
			}
		}
	}
	return left, ops
}

func TestExtendAudit(t *testing.T) {
	if os.Getenv("FMATRIX_EXTEND_AUDIT") != "1" {
		t.Skip("optional local arbor fixtures")
	}
	f, err := os.Open("../../results/row-order/bias/cases.csv")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	cases, err := csv.NewReader(f).ReadAll()
	if err != nil || len(cases) != 43 {
		t.Fatal("fixture list", err)
	}
	type totals struct{ cases, rows, base, extra, before, after, left, ops int }
	sums := make(map[string]totals)
	digest := sha256.New()
	for _, r := range cases[1:] {
		name, band := r[0], r[9]
		m, err := strconv.Atoi(r[1])
		if err != nil || m < 1 || m > 65536 || r[2] != "128" {
			t.Fatal("shape", name)
		}
		raw, err := os.ReadFile("../../build/row-groups-inputs/" + name + ".pmm1")
		end := 64 + m*MaxK + 512
		at := end + ((16*m + 31) &^ 31)
		if err != nil || len(raw) < at+Choices*Size ||
			fmt.Sprintf("%x", sha256.Sum256(raw[64:end])) != r[7] ||
			fmt.Sprintf("%x", sha256.Sum256(raw[at:at+Choices*Size])) != r[15] {
			t.Fatal("input or recipe mismatch", name, err)
		}
		a := make([]int8, m*MaxK)
		for i := range a {
			a[i] = int8(raw[64+i])
		}
		base, before, err := DesignSized(a, m, MaxK)
		if err != nil || !bytes.Equal(base[:], raw[at+Center*Size:at+(Center+1)*Size]) {
			t.Fatal("saved center recipe", name, err)
		}
		extra, after, err := ExtendSized(a, m, MaxK, &base, before)
		if err != nil {
			t.Fatal(name, err)
		}
		n := len(extra) / 2
		lengths := extendLengths(t, a, &base, extra, before, after)
		left, ops := extendTriple(lengths, base.Count()+n)
		digest.Write([]byte(name + "\x00"))
		digest.Write(binary.LittleEndian.AppendUint16(nil, uint16(n)))
		digest.Write(extra)
		digest.Write(binary.LittleEndian.AppendUint64(nil, uint64(after)))
		if strings.HasPrefix(band, "piece") {
			band = "pieces"
		} else if band != "public" && band != "columns" {
			band = "held"
		}
		for _, group := range []string{band, "all"} {
			v := sums[group]
			v.cases++
			v.rows += m
			v.base += base.Count()
			v.extra += n
			v.before += before
			v.after += after
			v.left += left
			v.ops += ops
			sums[group] = v
		}
	}
	wantTotals := map[string]totals{
		"public":  {14, 101687, 1532, 2025, 485472, 345403, 653458, 2581532},
		"columns": {7, 70000, 662, 1026, 398382, 283281, 506339, 1877511},
		"pieces":  {12, 67564, 1524, 632, 204836, 121504, 276116, 1286840},
		"held":    {9, 50673, 1016, 1924, 1226612, 871624, 1292868, 4396690},
		"all":     {42, 289924, 4734, 5607, 2315302, 1621812, 2728781, 10142573},
	}
	for _, band := range []string{"public", "columns", "pieces", "held", "all"} {
		t.Logf("%s %+v", band, sums[band])
		if sums[band] != wantTotals[band] {
			t.Errorf("%s expected %+v", band, wantTotals[band])
		}
	}
	// Ordered bytes from tools/arbored_pairs_rival.py extend(..., extra=...).
	const want = "5f7b4b357cc85f4cf55816a117a4d04410cc2b2fd42faf030dc5c235f37deca9"
	if got := fmt.Sprintf("%x", digest.Sum(nil)); got != want {
		t.Fatalf("ordered extensions %s, want %s", got, want)
	}
}
