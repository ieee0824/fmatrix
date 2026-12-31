package main

// For 127 <= low <= 160 and high <= 255, keep the largest high
// admitting the exact reciprocal certificate at each lower limit.
// Ordered by decreasing low and strictly increasing high.
// TestReconstructLevels independently searches the integer ranges.
var tripleLevels = [...]digitLimits{
	{322, 160, 161},
	{320, 159, 163},
	{319, 158, 164},
	{317, 157, 166},
	{314, 156, 169},
	{312, 155, 171},
	{310, 154, 174},
	{308, 153, 176},
	{306, 152, 178},
	{304, 151, 181},
	{302, 150, 183},
	{300, 149, 185},
	{298, 148, 188},
	{296, 147, 190},
	{294, 146, 193},
	{292, 145, 196},
	{290, 144, 198},
	{288, 143, 201},
	{286, 142, 204},
	{284, 141, 207},
	{283, 140, 208},
	{280, 139, 213},
	{278, 138, 216},
	{276, 137, 219},
	{274, 136, 222},
	{272, 135, 226},
	{270, 134, 229},
	{268, 133, 233},
	{266, 132, 236},
	{265, 131, 238},
	{262, 130, 243},
	{260, 129, 247},
	{258, 128, 251},
	{256, 127, 255},
}
