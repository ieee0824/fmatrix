package main

// Biased low, middle and upper residues. The actual high result may
// be negative. These masks never include bits of a different word.
const (
	slabBias  = 32 * (1 + 64 + 4096)
	slabCross = 1<<6 | 1<<12 | 1<<18
	slabEven  = 63 | 63<<12
)

type slabGuard struct{ plus, minus int32 }

func guardSlab(u int) slabGuard {
	if u < 0 || u > 64 {
		panic("slab support")
	}
	return slabGuard{int32(max(0, u-32) * 4161), int32(max(0, u-31) * 4161)}
}

// With u=64 the product itself may not have been exact. The caller
// must take the direct path even for a zero packed observation.
func (g slabGuard) force() bool { return g.plus == 32*4161 }

func (g slabGuard) outside(s int32) bool {
	return ((s+g.plus)^(s-g.minus)^g.plus^g.minus)&slabCross != 0
}

// With s=observation+bias these digits always reconstruct the
// observation, even if a verification or precision test fails.
func slabRead(s int32) (v [4]int) {
	for i := range 3 {
		v[i] = int(s&63) - 32
		s >>= 6
	}
	v[3] = int(s)
	return
}

func slabFinish(sum, even int32, blocks int) (v [4]int) {
	odd := (sum - even) >> 6
	bias := 32 * blocks
	return [4]int{int(even&4095) - bias, int(odd&4095) - bias, int(even>>12) - bias, int(odd >> 12)}
}
