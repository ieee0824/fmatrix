package indexpanel

import (
	"bytes"
	"math/rand/v2"
	"testing"
)

// Make every valid combination of edge counts up to the 64-term
// limit. Label the edges so a sum collision cannot mask a duplicate.
func TestCircuitAllPaths(t *testing.T) {
	var scratch circuitScratch
	var num int
	for size := 0; size <= 64; size++ {
		for a := 0; a <= size; a++ {
			for b := 0; b <= size-a; b++ {
				ncross := size - a - b
				if ncross == 0 && b > 0 {
					continue
				}
				num++
				var row, from, to [64]byte
				var flag byte
				for i := range size {
					row[i] = byte(i)
					from[i] = flag
					if i == a || i > a+b {
						row[i] |= 128
						flag ^= 128
					}
					to[i] = flag
				}
				out := scratch.order(row[:size])
				if len(out) != size {
					t.Fatal("size")
				}
				var seen uint64
				var state byte
				head := min(size, 8+size%4)
				for i, v := range out {
					if i >= head && (i-head)%4 == 0 {
						state = out[i+3] & 128
					}
					id := int(v & 127)
					if id >= size || seen>>id&1 != 0 || from[id] != state || to[id] != v&128 {
						t.Fatalf("n=%d A=%d B=%d item=%d label=%d state=%d", size, a, b, i, id, state)
					}
					state = v & 128
					seen |= 1 << id
				}
			}
		}
	}
	if num != 45825 {
		t.Fatal(num)
	}
}

func TestCircuitProduct(t *testing.T) {
	r := rand.New(rand.NewPCG(20261229, 33))
	const m = (1 << 14) + 137
	a := make([]int8, 128*m)
	for i := range m {
		for j := range 128 {
			switch {
			case i < 1<<14:
				a[128*i+j] = int8((i >> (j % 14)) & 1)
			case i == 1<<14:
				a[128*i+j] = int8(j % 2)
			default:
				a[128*i+j] = int8(r.Uint32() >> 31)
			}
		}
	}
	orig, err := PackSignedWindow(a, m, 128, WindowStagger)
	if err != nil {
		t.Fatal(err)
	}
	b := make([]int8, 512)
	for i := range b {
		b[i] = int8(r.Uint32())
	}
	for i := range 128 {
		b[4*i], b[4*i+3] = -128, 127
	}
	want := reference(a, b, m, 128)
	var rings []byte
	for mode := CircuitStagger; mode <= CircuitPipe; mode++ {
		p, e := PackCircuit(a, m, 128, mode)
		if e != nil || p.Bytes() != orig.Bytes() || p.WorkLen4() != 1024 {
			t.Fatalf("mode %d %v", mode, e)
		}
		if mode < CircuitChain && !bytes.Equal(p.data, orig.data) {
			t.Fatal("stagger bytes")
		}
		if mode == CircuitChain {
			rings = p.data
		}
		if mode >= CircuitChain && !bytes.Equal(p.data, rings) {
			t.Fatal("ring bytes")
		}
		check(t, p, b, want)
	}
}

func TestCircuitBounds(t *testing.T) {
	a := make([]int8, 128)
	for _, j := range []int{0, 31, 32, 63, 64, 95, 96, 127} {
		a[j] = 1
	}
	b := make([]int8, 512)
	for j := range b {
		b[j] = int8(j)
	}
	p, err := PackCircuit(a, 1, 128, CircuitPipe)
	if err != nil {
		t.Fatal(err)
	}
	w := make([]uint32, p.WorkLen4())
	dst := make([]int32, 4)
	want := reference(a, b, 1, 128)
	a[32] = -1
	check(t, p, b, want)
	if testing.AllocsPerRun(10, func() {
		if p.Mul4(dst, b, w) != nil {
			panic("bad mul")
		}
	}) != 0 {
		t.Fatal("allocation")
	}
	for _, args := range [][3]int{{1, 128, 0}, {0, 128, 0}, {1, 127, 0}, {2, 128, 0}, {1 << 30, 128, 0}} {
		if _, e := PackCircuit(a, args[0], args[1], CircuitMode(args[2])); e == nil {
			t.Fatal(args)
		}
	}
	a[32] = 0
	if _, e := PackCircuit(a, 1, 128, CircuitPipe+1); e == nil {
		t.Fatal("mode")
	}
	if (*Circuit)(nil).Mul4(nil, nil, nil) == nil {
		t.Fatal("nil plan")
	}
}
