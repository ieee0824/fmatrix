package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// Track all possible numbers of minus signs, with no interval assumption.
// For F>0 at least one positive term is necessary, so 64 bits suffice.
func bestTail(a []int8, greedy int) (int, int) {
	type costSet struct {
		f    int
		mask uint64
	}
	take := func(a, b costSet) costSet {
		if a.f < b.f {
			return a
		}
		if b.f < a.f {
			return b
		}
		return costSet{a.f, a.mask | b.mask}
	}
	u, v := costSet{0, 1}, costSet{999, 0}
	for i := len(a) - 1; i >= 0; i-- {
		u, v = take(u, costSet{v.f + 1, v.mask << 1}), take(costSet{u.f + 1, u.mask}, v)
		if a[i] == 1 {
			u.f++
		} else {
			v.f++
			v.mask <<= 1
		}
	}
	best := take(u, v)
	choice, penalty := 0, 99999
	for x := 0; x <= best.f; x++ {
		if best.mask>>x&1 == 0 {
			continue
		}
		price := ((x&3)+((best.f-x)&3))*1000 + max(x-greedy, greedy-x)
		if price < penalty {
			choice, penalty = x, price
		}
	}
	return best.f, choice
}

func TestSignedWindow(t *testing.T) {
	rng := rand.New(rand.NewPCG(2161, 19))
	for k := 1; k <= 128; k++ {
		m := 137
		if k <= 14 {
			m = 1 << k
		}
		a, b := make([]int8, m*k), make([]int8, 4*k)
		for j := range b {
			b[j] = [...]int8{-128, 127, int8(j), int8(rng.Uint32())}[j%4]
		}
		var total, free int
		for i := range m {
			row := a[i*k : i*k+k]
			var y [16]byte
			for j := range k {
				switch {
				case k <= 14:
					row[j] = int8(i>>j) & 1
				case i < 2:
					row[j] = int8(i)
				case i < 4:
					row[j] = int8(i+j) & 1
				case i < 69:
					if j%2 == 0 && j/2 < i-4 {
						row[j] = 1
					}
				default:
					row[j] = int8(rng.IntN(2))
				}
				y[j/8] |= byte(row[j]) << (j & 7)
			}
			v := turnMark(y[:(k+7)/8])
			f, n := bestTail(row, v.minus)
			var buf [66]byte
			size := v.emit(buf[:], k, TurnSigned)
			v.tune(buf[:size], k)
			if size != f+2 || int(buf[0]) != f-n || int(buf[1]) != n {
				t.Fatalf("k=%d row=%v got %v, want F=%d n=%d", k, row, buf[:2], f, n)
			}
			c := make([]int8, k)
			for j := range row {
				c[j] = 1 - row[j]
			}
			g, _ := turnCosts(c)
			total += f
			free += min(f, g)
		}
		want := reference(a, b, m, k)
		var original []byte
		for mode := WindowAligned; mode <= WindowEndpoint; mode++ {
			p, e := PackSignedWindow(a, m, k, mode)
			if e != nil {
				t.Fatal(k, mode, e)
			}
			size := m + total
			switch mode {
			case WindowAligned, WindowTuned:
				size += m
			case WindowBook:
				_, book := p.streams()
				size += len(book) + 2
				if len(book) == 0 {
					size += m
				}
			case WindowNine:
				original = p.data
			case WindowStagger:
				if !bytes.Equal(p.data, original) {
					t.Fatal("different window spelling")
				}
			case WindowEndpoint:
				size = m + free
			}
			if p.Bytes() != size {
				t.Fatal(k, mode, p.Bytes(), size)
			}
			check(t, p, b, want)
		}
	}
}

func TestWindowBookLimit(t *testing.T) {
	for n := 255; n <= 257; n++ {
		var size int
		for i := range n {
			size += 2 + i/16 + i%16
		}
		w := windowWriter{make([]byte, size), 0, size}
		b := make([]int8, 4*128)
		for i := range b {
			b[i] = 1
		}
		var want []int32
		for i := range n {
			x, y := i/16, i%16
			w.group(make([]byte, x), 0)
			w.group(make([]byte, y), 0)
			for range 4 {
				want = append(want, int32(x-y))
			}
		}
		p := SignedWindow{n, 128, WindowBook, windowBook(w.dst, n)}
		_, book := p.streams()
		if (len(book) == 0) != (n > 256) {
			t.Fatal("header limit", n)
		}
		check(t, &p, b, want)
	}
}

func TestSignedWindowReject(t *testing.T) {
	a := make([]int8, 128)
	for _, v := range [][3]int{{1, 0, 0}, {0, 128, 0}, {1, 129, 1}, {1, 128, 6}, {2, 128, 0}, {-1, 1, 0}} {
		if _, e := PackSignedWindow(a, v[0], v[1], WindowMode(v[2])); e == nil {
			t.Fatal(v)
		}
	}
	for k := 1; k <= 128; k++ {
		a[k-1] = -1
		if _, e := PackSignedWindow(a[:k], 1, k, WindowEndpoint); e == nil {
			t.Fatal(k)
		}
		a[k-1] = 0
	}
}
