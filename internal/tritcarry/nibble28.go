package tritcarry

// With y=9*x mod 256, seven flags suffice for a pair of nibble tables.
// Bytes 127 and 129 are not Lookup28 codes. This test is only valid on
// packed input whose original trits have already been checked.
var nibble28Table = [32]byte{
	0, 1, 96, 2, 0, 12, 0, 8, 32, 0, 33, 0, 2, 24, 4, 0,
	18, 96, 0, 4, 18, 112, 80, 24, 2, 96, 80, 88, 66, 1, 0, 24,
}

// NibbleLinear28 keeps the original packed data. Nine times a byte is
// used only while classifying that byte, not during the product.
func (p *WidePlan) NibbleLinear28() (Linear28, error) {
	return p.checkLinear28(nibble28Check)
}
