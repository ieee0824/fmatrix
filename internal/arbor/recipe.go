// Package arbor describes sums of rows of the right operand. A recipe
// contains no per-row decisions and can be applied to any binary matrix
// of the same width. Only the host needs to search for a good recipe.
package arbor

const (
	MaxK     = 128
	Header   = 18
	Size     = Header + 2*(MaxK-1)
	Tree     = 0
	Positive = 1
	Center   = 2
	Hybrid   = 3
	Choices  = 4
)

// Byte 0 counts pairs, byte 1 the initial tree pairs, and bytes 2..17
// hold the optional per-column orientation. Smaller-first pairs mean
// sum, larger-first pairs mean smaller minus larger.
type Recipe [Size]byte
type Bundle [Choices]Recipe

func (r *Recipe) Count() int            { return int(r[0]) }
func (r *Recipe) Trees() int            { return int(r[1]) }
func (r *Recipe) Flipped(j int) bool    { return r[2+j/8]&(1<<(j&7)) != 0 }
func (r *Recipe) Pair(i int) (int, int) { return int(r[Header+2*i]), int(r[Header+2*i+1]) }

// A tree node's children cannot have any other parent inside the forest.
// The remaining pairs can use arbitrary earlier terms.
func (r *Recipe) Valid(k, id int) bool {
	if r == nil || k < 1 || k > MaxK || id < 0 || id >= Choices || r.Count() >= k || r.Trees() > r.Count() {
		return false
	}
	if (id == Tree && r.Count() != r.Trees()) || ((id == Center || id == Positive) && r.Trees() != 0) {
		return false
	}
	for j := range MaxK {
		if (id != Center || j >= k) && r.Flipped(j) {
			return false
		}
	}
	var child [2 * MaxK]bool
	for j := range MaxK - 1 {
		x, y := r.Pair(j)
		if j >= r.Count() {
			if x != 0 || y != 0 {
				return false
			}
			continue
		}
		if x >= k+j || y >= k+j || x == y {
			return false
		}
		if j < r.Trees() {
			if x > y || child[x] || child[y] {
				return false
			}
			child[x], child[y] = true, true
		} else if id != Hybrid && x > y {
			return false
		}
	}
	return true
}
