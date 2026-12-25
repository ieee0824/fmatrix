//go:build armprobe || chainbench

package blockdot

import (
	"math/rand/v2"
	"testing"
	"unsafe"
)

// Independent interval cover from joint_test.go, with all ties decided
// by unsigned coefficient order. Compare every candidate, even absent ones.
func TestJointStateCover(t *testing.T) {
	pow := []int{1}
	for range 8 {
		pow = append(pow, pow[len(pow)-1]*3)
	}
	values := [...]int8{0, -128, 127}
	for _, k := range []int{4, 8} {
		row := make([]int8, k)
		var s jointScratch
		for mask, want := range jointCover(k, pow) {
			for j := range row {
				row[j] = values[mask/pow[j]%3]
			}
			s.load(row)
			var p jointStatePool
			p.run(row, s.pos)
			best, winner := want[0], int8(0)
			for b := range 256 {
				c := want[0]
				switch int8(b) {
				case -128:
					c = want[1]
				case 127:
					c = want[2]
				}
				if p.cost(uint8(b)) != c {
					t.Fatal(row, b, p.cost(uint8(b)), c)
				}
				if c < best {
					best, winner = c, int8(b)
				}
			}
			if v, n := jointStatePick(row, s.pos); n != best || v != winner {
				t.Fatal(row, v, n, winner, best)
			}
		}
	}
}

func checkJointState(t *testing.T, row []int8) {
	t.Helper()
	var s jointScratch
	s.load(row)
	seen := [256]bool{true}
	for _, x := range s.pos {
		seen[uint8(row[x])] = true
	}
	var p jointStatePool
	p.run(row, s.pos)
	base := jointDP(row, s.pos, nil, 0, nil)
	winner, best := int8(0), base
	for b := range 256 {
		c := base
		if b > 0 && seen[b] {
			c = jointDP(row, s.pos, nil, int8(b), nil)
		}
		if got := p.cost(uint8(b)); got != c {
			t.Fatal("cost", len(row), len(s.pos), b, c, got)
		}
		if c < best {
			best, winner = c, int8(b)
		}
	}
	if v, n := jointStatePick(row, s.pos); n != best || v != winner {
		t.Fatal("winner", len(row), v, n, winner, best)
	}
	// A fictitious last gap of eight resets every state.
	if p.n != 1 || p.g[p.ids[0]].state != 0 {
		t.Fatal("final reset")
	}
}

func TestJointStatePrices(t *testing.T) {
	checkJointState(t, nil)
	rng := rand.New(rand.NewPCG(1429, 709))
	for trial := range 2048 {
		row := make([]int8, 4*(1+rng.IntN(64)))
		colors := 1 + rng.IntN(255)
		gap := 1 + trial%12
		for j := rng.IntN(4); j < len(row); j += 1 + rng.IntN(gap) {
			row[j] = int8(1 + rng.IntN(colors))
		}
		checkJointState(t, row)
	}
	// Exhaust all byte values, reach column 65535 and exceed uint16
	// in both the cost and the number of input coordinates.
	row := make([]int8, 65536)
	for j := range row {
		row[j] = int8(j%255 + 1)
	}
	checkJointState(t, row)
	for j := range row {
		row[j] = -128
	}
	checkJointState(t, row)
	clear(row)
	row[0], row[65535] = -128, 127
	checkJointState(t, row)
}

func TestJointStateSpace(t *testing.T) {
	if unsafe.Sizeof(jointStatePool{}) > 2432 {
		t.Fatal("pool grew", unsafe.Sizeof(jointStatePool{}))
	}
	if len(jointStateDelta)+len(jointStateLift)+len(jointStateNext) != 1560 {
		t.Fatal("table size")
	}
	row := make([]int8, 2048)
	for j := range row {
		if j%7 < 3 {
			row[j] = int8(j%255 + 1)
		}
	}
	var s jointScratch
	s.load(row)
	if testing.AllocsPerRun(10, func() { jointStatePick(row, s.pos) }) != 0 {
		t.Fatal("allocated while choosing")
	}
}

// Any four transitions except those of the at most four discounted
// coefficients share one of these default images. Larger gaps reset.
func TestJointStateRank(t *testing.T) {
	var maxImage int
	for code := range 7 * 7 * 7 * 7 {
		var seen [jointStateCount]bool
		size := 0
		for i := range jointStateCount {
			q := code
			state := uint8(i)
			for range 4 {
				state = jointStateNext[(q%7)*jointStateCount+int(state)]
				q /= 7
			}
			if !seen[state] {
				size++
				seen[state] = true
			}
		}
		maxImage = max(maxImage, size)
	}
	if maxImage != 47 || maxImage+4 != jointStateBound {
		t.Fatal("default image", maxImage)
	}
	for i := range jointStateCount {
		if jointStateNext[7*jointStateCount+i] != 0 || jointStateLift[0] != 0 {
			t.Fatal("reset")
		}
	}
}

// A final incomplete quad changes the set of legal windows. It is unsafe
// to pad this row and reuse the transducer for the original width.
func TestJointStateTail(t *testing.T) {
	row, xs := []int8{1, 2, 3, 0}, []uint16{0, 1, 2}
	a, b := jointDP(row[:3], xs, nil, 0, nil), jointDP(row, xs, nil, 0, nil)
	if a != 9 || b != 8 {
		t.Fatal("incomplete quad", a, b)
	}
	v, n := jointStatePick(row, xs)
	if v != 0 || n != 8 {
		t.Fatal("padded", v, n)
	}
}
