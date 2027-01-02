package tritmeta

// Fixed rebuilds a balanced plan from three integers with no heap,
// package initialization, or search table. Keep it at a stable address.
// Starting a new plan invalidates the previous view of this workspace.
type Fixed struct {
	tree   [MaxBytes - 1]join
	plan   Plan
	column Maximum
}

// Init uses the length chosen by the encoder, normally Prefix(labels).
func (f *Fixed) Init(n, labels int) *Plan {
	f.plan.init(f.tree[:], n, labels, alphabet)
	return &f.plan
}

// InitMaximum accepts n=NewMaximum(k).Bytes() and the matrix height.
func (f *Fixed) InitMaximum(n, k int) *Maximum {
	if k < 512 || k > 3072 || n < 14 || n > MaxBytes || 5*n > k {
		panic("tritmeta maximum shape")
	}
	f.plan.init(f.tree[:], n, 3*(k+1)-10*n, 81)
	f.column = Maximum{&f.plan, k}
	return &f.column
}
