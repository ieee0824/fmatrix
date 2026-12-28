//go:build !armprobe || (alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"math/rand/v2"
	"slices"
	"testing"
)

// Scalar interval accounting, independent of the packed neighborhood masks.
func altCost(row []int8, mode AlternatingMode) int {
	n := 0
	for i := 0; i < len(row); {
		if row[i] == 0 {
			i++
			continue
		}
		j := i + 1
		for j < len(row) && row[j] != 0 {
			j++
		}
		switch {
		case mode <= AltSingle:
			n += j - i
		case i == 0:
			n++
		case mode == AltRuns:
			n += 2
		default:
			n += min(2, j-i)
		}
		i = j
	}
	return n
}

func checkAlt(t *testing.T, a []int8, k int) {
	t.Helper()
	m := len(a) / k
	keep := slices.Clone(a)
	var separate []byte
	for mode := AltIndex; mode <= AltShared; mode++ {
		p, e := PackAlternating(a, m, k, mode)
		if e != nil || !slices.Equal(a, keep) {
			t.Fatal(k, m, mode, e)
		}
		if mode == AltSeparate {
			separate = slices.Clone(p.data)
		}
		if mode == AltShared && !slices.Equal(separate, p.data) {
			t.Fatal("codebooks differ")
		}
		left := p.data
		for i := range m {
			n := int(left[0])
			left = left[1:]
			if mode == AltSplit {
				n += int(left[0])
				left = left[1:]
			}
			if n != altCost(a[i*k:i*k+k], mode) || (mode >= AltSplit && n > (2*k+1)/3) {
				t.Fatal(k, i, mode, n)
			}
			left = left[n:]
		}
		if len(left) != 0 || p.Bytes() != len(p.data) || cap(p.data) != p.Bytes() {
			t.Fatal("unused bytes")
		}
		if mode == AltShared && p.WorkLen4() != 2*(2*k-1+max(k-3, 0)) {
			t.Fatal("workspace")
		}
		data := slices.Clone(p.data)
		dst := make([]int32, 4*m+2)
		dst[0], dst[len(dst)-1] = 28, 97
		w := make([]uint32, p.WorkLen4()+2)
		b := make([]int8, 4*k)
		for round := range 3 {
			for i := range b {
				b[i] = [...]int8{-128, 127, int8(i*67 + i/11)}[round]
			}
			for i := range w {
				w[i] = 0xa9c7f35b
			}
			saved := slices.Clone(b)
			if err := p.Mul4(dst[1:1+4*m], b, w[:p.WorkLen4()]); err != nil {
				t.Fatal(err)
			}
			for i := range m {
				for d := range 4 {
					var want int32
					for j, x := range a[i*k : i*k+k] {
						want += int32(x) * int32(b[4*j+d])
					}
					if got := dst[1+4*i+d]; got != want {
						t.Fatal("product", k, i, d, mode, got, want, a[i*k:i*k+k])
					}
				}
			}
			if !slices.Equal(saved, b) || !slices.Equal(p.data, data) || w[p.WorkLen4()] != 0xa9c7f35b ||
				dst[0] != 28 || dst[len(dst)-1] != 97 {
				t.Fatal("guard", k, mode)
			}
		}
		if p.Mul4(dst, b, w) == nil || p.Mul4(dst[1:len(dst)-1], b[1:], w) == nil {
			t.Fatal("arguments")
		}
		if p.WorkLen4() > 0 && p.Mul4(dst[1:len(dst)-1], b, w[:p.WorkLen4()-1]) == nil {
			t.Fatal("scratch")
		}
	}
}

func TestAlternatingExhaustive(t *testing.T) {
	for k := 1; k <= 13; k++ {
		m := 1 << k
		a := make([]int8, m*k)
		worst := 0
		for i := range m {
			for j := range k {
				a[i*k+j] = int8((i >> j) & 1)
			}
			worst = max(worst, altCost(a[i*k:i*k+k], AltShared))
		}
		if worst != (2*k+1)/3 {
			t.Fatal(k, worst)
		}
		checkAlt(t, a, k)
	}
}

func TestAlternatingCrossWord(t *testing.T) {
	rng := rand.New(rand.NewPCG(420132, 21683))
	for k := 14; k <= 128; k++ {
		// Every length around each word edge. Include empty and full rows
		// and rows whose split positive subtotal exceeds signed int16.
		a := make([]int8, k)
		for _, j := range []int{0, 1, 29, 30, 31, 32, 33, 62, 63, 64, 65, 94, 95, 96, 97, 125, 126, 127} {
			if j >= k {
				continue
			}
			for _, n := range []int{1, 2, 3, 4, 31, 32, 33, k - j} {
				row := make([]int8, k)
				for x := j; x < min(j+n, k); x++ {
					row[x] = 1
				}
				a = append(a, row...)
			}
		}
		for i := range 32 {
			for j := range k {
				x := int8(rng.IntN(2))
				if i == 0 {
					x = int8((j%4 + 3) / 4)
				}
				a = append(a, x)
			}
		}
		checkAlt(t, append([]int8{0}, a...)[1:], k)
	}
}

func TestAlternatingRejects(t *testing.T) {
	a := make([]int8, 128)
	for i := range a {
		a[i] = -1
		if _, e := PackAlternating(a, 1, 128, AltShared); e != ErrShape {
			t.Fatal(i)
		}
		a[i] = 0
	}
	for _, mk := range [][2]int{{0, 128}, {-1, 128}, {1, -1}, {1, 0}, {1, 129}, {2, 128}, {int(^uint(0) >> 1), 1}} {
		if _, e := PackAlternating(a, mk[0], mk[1], AltShared); e != ErrShape {
			t.Fatal(mk)
		}
	}
	if _, e := PackAlternating(a, 1, 128, AltShared+1); e != ErrShape {
		t.Fatal("mode")
	}
	var p *Alternating
	if p.Mul4(nil, nil, nil) != ErrShape {
		t.Fatal("nil")
	}
}
