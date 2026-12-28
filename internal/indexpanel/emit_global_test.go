//go:build !armprobe || (emitprobe && reclaimprobe && pairs512probe && threadprobe && reedprobe && ribbonprobe && sproutprobe && quadsprobe && tilesprobe && biasprobe && arborprobe && turnsprobe && alternatingprobe && octetprobe && rotorprobe && twinsprobe)

package indexpanel

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"math/rand/v2"
	"slices"
	"testing"

	"fmatrix/internal/arbor"
)

// Use scalar, row-at-a-time substitution. Build the headers in the
// reader's order, with big-endian positions, and reverse them only once.
func referenceEmitGlobal(a []int8, r *arbor.Recipe, extra []byte) ([]byte, int) {
	d := r.Count() + len(extra)/2
	body := binary.LittleEndian.AppendUint16(nil, uint16(d))
	body = append(body, r[2:18+2*r.Count()]...)
	body = append(body, extra...)
	for len(body)%4 != 0 {
		body = append(body, 0)
	}
	var by [129][]int
	ids := make([][]uint16, len(a)/128)
	for i := range ids {
		var live [511]bool
		for j, x := range a[128*i : 128*(i+1)] {
			live[j] = (x != 0) != r.Flipped(j)
		}
		for j := range d {
			x, y := body[18+j*2], body[19+j*2]
			if live[x] && live[y] {
				live[x], live[y], live[128+j] = false, false, true
			}
		}
		for j, b := range live {
			if b {
				ids[i] = append(ids[i], uint16(j+1))
			}
		}
		w := len(ids[i])
		by[w] = append(by[w], i)
	}
	front := []byte{0, 1, 0, 0}
	terms := 0
	for w, positions := range by {
		for len(positions) > 0 {
			n := min(256, len(positions))
			front[3]++
			front = append(front, byte(w), byte(n-1))
			for _, pos := range positions[:n] {
				front = binary.BigEndian.AppendUint16(front, uint16(pos))
				for _, id := range ids[pos] {
					body = binary.LittleEndian.AppendUint16(body, id*8)
					terms++
				}
			}
			positions = positions[n:]
		}
	}
	slices.Reverse(front)
	return append(body, front...), terms
}

func sampleEmitGlobal() (arbor.Recipe, []byte) {
	var r arbor.Recipe
	r[0] = 127
	for i := range 126 {
		r[18+2*i], r[19+2*i] = 126, 127
	}
	r[270], r[271] = 124, 125 // physical ID 255
	x := make([]byte, 512)
	for i := range 256 {
		x[2*i], x[2*i+1] = 252, 253
	}
	x[0], x[1] = 2, 3     // physical ID 256
	x[510], x[511] = 0, 1 // physical ID 511
	return r, x
}

func TestEmitGlobalWire(t *testing.T) {
	// tools/emit_scan.py wire(C): widths 0,1,1,2,2 at positions 1,2,3,0,4.
	a := make([]int8, 128*5)
	for _, j := range []int{0, 127, 2*128 + 8, 3 * 128, 4 * 128, 4*128 + 1} {
		a[j] = 1
	}
	want, _ := hex.DecodeString("4800080008000004080010000400000001020300020001010100000003000100")
	got, err := encodeEmitGlobal(a, 5, &arbor.Recipe{}, nil, 6)
	if err != nil || !bytes.Equal(got, append(make([]byte, 20), want...)) {
		t.Fatalf("wire: %x %v", got, err)
	}
	r, x := sampleEmitGlobal()
	b := make([]int8, 128)
	for _, j := range []int{0, 1, 2, 3, 124, 125} {
		b[j] = 1
	}
	got, err = encodeEmitGlobal(b, 1, &r, x, 3)
	// Header 784, three offsets, one position, one group, one stage.
	if err != nil || len(got) != 798 || binary.LittleEndian.Uint16(got) != 383 ||
		!bytes.Equal(got[784:790], []byte{0xf8, 7, 0, 8, 0xf8, 15}) {
		t.Fatalf("offsets 255/256/511: %x %v", got, err)
	}
}

func TestEmitGlobalStable(t *testing.T) {
	rng := rand.New(rand.NewPCG(512, 4))
	for _, m := range []int{1, 2, 3, 17, 31, 32, 33, 255, 256, 257, 509, 512, 513, 1027} {
		for mode := range 6 {
			a := make([]int8, 128*m+1)[1:]
			r, x := sampleEmitGlobal()
			switch mode {
			case 0, 1, 2:
				r, x = arbor.Recipe{}, nil
				for i := range m {
					n := 0
					if mode == 1 {
						n = 128
					}
					if mode == 2 {
						n = (i * 41) % 129
					}
					for j := range n {
						a[128*i+j] = 1
					}
				}
			default:
				for i := range a {
					a[i] = int8(rng.UintN(2))
				}
				if mode == 3 {
					r, x = arbor.Recipe{}, nil
					// Include dependencies among old sums and header padding.
					r[0] = 2
					r[18], r[19], r[20], r[21] = 0, 1, 2, 128
				}
				if mode == 4 {
					x = x[:30]
				}
				for i := range 16 {
					r[2+i] = byte(rng.Uint64())
				}
			}
			want, terms := referenceEmitGlobal(a, &r, x)
			for _, hint := range []int{terms, terms - 1, terms + 1, 128*m + 1, -1} {
				got, err := encodeEmitGlobal(a, m, &r, x, hint)
				if err != nil || !bytes.Equal(want, got) {
					t.Fatalf("m=%d mode=%d hint=%d got %d bytes, want %d: %v", m, mode, hint, len(got), len(want), err)
				}
				if cap(got)-len(got) > 256 {
					t.Fatal("group header slack", cap(got)-len(got))
				}
			}
		}
	}
}

func TestEmitGlobalMaxGroups(t *testing.T) {
	const m = 16384
	a := make([]int8, m*128)
	for w := 1; w <= 128; w++ {
		for j := range w {
			a[128*(m-w)+j] = 1
		}
	}
	r := arbor.Recipe{}
	want, terms := referenceEmitGlobal(a, &r, nil)
	got, err := encodeEmitGlobal(a, m, &r, nil, terms)
	if err != nil || !bytes.Equal(got, want) || got[len(got)-4] != 192 {
		t.Fatalf("16384 positions / 192 groups: %d %v", len(got), err)
	}
}

func TestEmitGlobalInverse(t *testing.T) {
	// Exercise every cycle shape, including separated cycles, fixed
	// points and a final visit to an already inverted member.
	for n := 1; n <= 7; n++ {
		var p [7]uint16
		for i := range n {
			p[i] = uint16(i)
		}
		var check func(int)
		check = func(i int) {
			if i < n {
				for j := i; j < n; j++ {
					p[i], p[j] = p[j], p[i]
					check(i + 1)
					p[i], p[j] = p[j], p[i]
				}
				return
			}
			var raw [14]byte
			for j, pos := range p[:n] {
				binary.LittleEndian.PutUint16(raw[2*j:], pos)
			}
			invertEmitGlobal(raw[:2*n])
			for j, pos := range p[:n] {
				if binary.LittleEndian.Uint16(raw[2*pos:]) != uint16(j) {
					t.Fatal(n, p, raw)
				}
			}
		}
		check(0)
	}
}

func TestEmitGlobalStorage(t *testing.T) {
	r, x := sampleEmitGlobal()
	const m = 768
	a := make([]int8, m*128)
	for i := range m {
		a[128*i], a[128*i+1] = 1, 1
	}
	var got []byte
	var err error
	allocs := testing.AllocsPerRun(3, func() {
		got, err = encodeEmitGlobal(a, m, &r, x, m)
	})
	// One width, three groups. At this m the 129-width bound leaves
	// the full 256 bytes of slack. No second term or position array.
	if err != nil || allocs != 1 || cap(got)-len(got) != 256 {
		t.Fatal(err, allocs, len(got), cap(got))
	}
}

func TestEmitGlobalReject(t *testing.T) {
	r, x := sampleEmitGlobal()
	bad := r
	bad[1] = 1
	a := make([]int8, 128)
	for i, v := range []struct {
		a []int8
		m int
		r *arbor.Recipe
		x []byte
	}{
		{nil, 0, &r, nil}, {nil, -1, &r, nil}, {a, 1, nil, nil}, {a, 2, &r, nil}, {a[:127], 1, &r, nil},
		{make([]int8, 16385*128), 16385, &r, nil}, {a, 1, &bad, nil}, {a, 1, &arbor.Recipe{}, x},
		{a, 1, &r, x[:3]}, {a, 1, &r, append(x, 1, 2)}, {a, 1, &r, []byte{0, 255}},
		{a, 1, &r, []byte{3, 2}}, {a, 1, &r, []byte{42, 42}},
	} {
		if got, err := encodeEmitGlobal(v.a, v.m, v.r, v.x, 0); err != ErrShape || got != nil {
			t.Fatal(i, err)
		}
	}
	// A reservation that fills in the first block must still validate the last row.
	b := make([]int8, 33*128)
	b[0] = 1
	for _, val := range []int8{-128, -1, 2, 127} {
		b[len(b)-1] = val
		if got, err := encodeEmitGlobal(b, 33, &r, x, 0); err != ErrShape || got != nil {
			t.Fatal(val, err)
		}
	}
}
