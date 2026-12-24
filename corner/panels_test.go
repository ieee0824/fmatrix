package corner

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"
)

func TestSplitStream(t *testing.T) {
	r := rand.New(rand.NewPCG(98172, 37732))
	for trial := range 300 {
		rows, k := 1+r.IntN(123), 1+r.IntN(67)
		data := make([]int32, rows*k)
		for i := range data {
			if trial > 0 && r.IntN(7) == 0 {
				data[i] = int32(r.IntN(11) - 5)
			}
		}
		a, _ := Pack(data, rows, k)
		l, _ := PrepareLeftStream(a)
		saved := slices.Clone(l.events)
		for _, size := range []int{1, 7, 23, 48, rows, math.MaxInt} {
			p, err := l.Split(size)
			if err != nil {
				t.Fatal(err)
			}
			count := 0
			for panel := 0; panel < 1+(rows-1)/size; panel++ {
				var group []streamEvent
				for _, e := range saved {
					if int(e.tag&^continued)/size == panel {
						e.tag -= uint32(size * panel)
						group = append(group, e)
					}
				}
				if !slices.Equal(p.events(panel), group) {
					t.Fatal(size, panel)
				}
				count += len(group)
			}
			if count != l.Changes() || !slices.Equal(saved, l.events) || p.Bytes() < 16*int64(count) {
				t.Fatal("size")
			}
		}
	}
}

func TestJoinPanelErrors(t *testing.T) {
	a, _ := Pack([]int32{1}, 1, 1)
	l, _ := PrepareLeftStream(a)
	if _, err := l.Split(0); err != ErrShape {
		t.Fatal(err)
	}
	if _, err := (*Stream)(nil).Split(1); err != ErrShape {
		t.Fatal(err)
	}
	p, _ := l.Split(20)
	for _, other := range []*Panels{nil, {}, p} {
		if _, err := JoinPanels(p, other); err != ErrShape {
			t.Fatal(err)
		}
	}
}
