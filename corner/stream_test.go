package corner

import (
	"math"
	"math/rand/v2"
	"testing"
)

func checkStream(t *testing.T, s *Stream, a *Matrix) {
	t.Helper()
	if r, c := s.Dims(); r != a.m || c != a.n {
		t.Fatal("dimensions")
	}
	ownerOrder := a.data
	if s.right {
		ownerOrder = timeOrder(ownerOrder, s.owners)
	}
	if s.area != areas(ownerOrder, s.k) {
		t.Fatal("wrong mass", s.area, areas(ownerOrder, s.k))
	}
	if s.Changes() < a.Count() || s.Changes() > a.Count()+s.owners ||
		s.Bytes() < int64(s.Changes())*16 || s.Bytes() > int64(a.Count()+s.owners)*16 {
		t.Fatal("event count")
	}
	byOwner := make([][]streamEvent, s.owners)
	for i, e := range s.events {
		if i > 0 && !leftFirst(s.events[i-1], e) {
			t.Fatal("out of order")
		}
		id := e.tag &^ continued
		byOwner[id] = append(byOwner[id], e)
	}
	var levels peak
	for i, list := range byOwner {
		var v, h int64
		next := 0
		for len(ownerOrder) > 0 && int(ownerOrder[0].Row) == i {
			entry := ownerOrder[0]
			ownerOrder = ownerOrder[1:]
			x := list[next]
			next++
			was := v
			v += entry.Value
			h += int64(s.k-int(entry.Col)) * entry.Value
			levels.add(v)
			if x.stamp>>1 != uint32(entry.Col) || x.value != uint32(v) || x.moment != uint32(h) ||
				(x.tag&continued != 0) != (was != 0 && v != 0) || (x.stamp&1 != 0) != (was == 0) {
				t.Fatal("bad event", i, x, entry)
			}
		}
		if v != 0 {
			if x := list[next]; x != (streamEvent{uint32(s.k) << 1, uint32(i), 0, uint32(h)}) {
				t.Fatal("close", x)
			}
			next++
		}
		if next != len(list) {
			t.Fatal("duplicate")
		}
	}
	if levels != s.levels || len(ownerOrder) != 0 {
		t.Fatal("peak/owner mismatch")
	}
}

func TestIndependentStreams(t *testing.T) {
	r := rand.New(rand.NewPCG(6019, 77817))
	for trial := range 1400 {
		m, k, n := 1+r.IntN(9), 1+r.IntN(19), 1+r.IntN(12)
		gen := func(h, w int) *Matrix {
			data := make([]int32, h*w)
			shift := r.IntN(30)
			for i := range data {
				data[i] = int32(r.IntN(5)-2) << shift
			}
			a, err := Pack(data, h, w)
			if err != nil {
				t.Fatal(err)
			}
			return a
		}
		a, b := gen(m, k), gen(k, n)
		l, _ := PrepareLeftStream(a)
		o, _ := PrepareRightStream(b)
		checkStream(t, l, a)
		checkStream(t, o, b)
		p, err := JoinStreams(l, o)
		ref, want := PrepareWordSwitches(a, b)
		if err != want || err == nil && (p.bias != ref.bias || p.WorkBytes() != ref.WorkBytes()) {
			t.Fatal(trial, err, want)
		}
	}
}

func TestStreamErrors(t *testing.T) {
	if _, err := PrepareLeftStream(nil); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := PrepareRightStream(&Matrix{}); err != ErrShape {
		t.Fatal(err)
	}
	huge, _ := New(1, math.MaxInt32, []Entry{{0, 0, math.MaxInt64}})
	nonzero, _ := New(math.MaxInt32, 1, []Entry{{0, 0, 1}})
	zero, _ := New(math.MaxInt32, 1, nil)
	small, _ := New(1, 1, nil)
	l, _ := PrepareLeftStream(huge)
	r, _ := PrepareRightStream(nonzero)
	checkStream(t, l, huge)
	if _, err := JoinStreams(l, r); err != ErrRange {
		t.Fatal(err)
	}
	z, _ := PrepareRightStream(zero)
	if p, err := JoinStreams(l, z); err != nil || p.WorkLen() != 0 || p.Bytes() != l.Bytes() {
		t.Fatal(err)
	}
	w, _ := PrepareRightStream(small)
	for _, pair := range [][2]*Stream{{nil, r}, {l, nil}, {l, w}, {l, l}, {r, l}, {z, z}} {
		if _, err := JoinStreams(pair[0], pair[1]); err != ErrShape {
			t.Fatal("shape", err)
		}
	}
}
