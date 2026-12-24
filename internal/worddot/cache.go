package worddot

// One slot is 8 bytes. The upper half of info holds the complete
// four-digit key, so collisions only cost extra preprocessing.
type compiled struct{ info, items uint32 }
type recipeCache [1024]compiled

// PackCached uses a direct-mapped 8 KiB recipe cache for the two
// packing passes on four signed nibbles. No cache is retained by Mul.
func PackCached(a []int8, m, k, entries int) (*Masks, error) {
	var cache recipeCache
	return packLimited(a, m, k, 4, 4, true, entries, &cache)
}

// The low four bits in each byte are enough after range validation.
func pattern(z uint32) uint32 {
	z &= 0x0f0f0f0f
	z = (z | z>>4) & 0x00ff00ff
	return (z | z>>8) & 65535
}

func compileFour(z, key uint32, src []int8, t catalog) compiled {
	mass, pos, set := quadStats(z)
	code := t.recipe(set)
	n := termCount(code)
	var refs [4]uint16
	emitBasis(refs[:n], src, 0, code)
	var items uint32
	for j, v := range refs {
		items |= uint32(v>>8&0xf0|v&15) << (8 * j)
	}
	return compiled{key<<16 | uint32(mass<<8|pos<<3|n), items}
}

func (s *Masks) scanCached(a []int8, t catalog, cache *recipeCache, fill bool) (int, int, error) {
	var at, parts, index int
	for start := 0; start < s.k; start += s.span {
		end := min(start+s.span, s.k)
		for i := range s.m {
			row := a[i*s.k+start : i*s.k+end]
			var cut chunk
			for pos := 0; pos < len(row); pos += 4 {
				block := row[pos:min(pos+4, len(row))]
				var z uint32
				if len(block) == 4 {
					z = quad(block)
				} else {
					for j, v := range block {
						z |= uint32(byte(v)) << (8 * j)
					}
				}
				if z == 0 {
					continue
				}
				if !fill && (z^z<<1)&0xf0f0f0f0 != 0 {
					return 0, 0, ErrValue
				}
				key := pattern(z)
				d := &cache[uint16(key*40503)>>6]
				if d.info>>16 != key {
					*d = compileFour(z, key, block, t)
				}
				mass, count := int(d.info>>8&63), int(d.info&7)
				if cut.mass+mass > 257 {
					parts = s.closeChunk(cut, parts, fill)
					cut = chunk{}
				}
				cut.mass += mass
				cut.count += count
				cut.bias += 127*mass + int(d.info>>3&31)
				if fill {
					for j, terms := 0, d.items; terms != 0; j, terms = j+1, terms>>8 {
						s.items[at+j] = uint16(terms&0xf0)<<8 | uint16(pos<<2) | uint16(terms&15)
					}
				}
				at += count
			}
			parts = s.closeChunk(cut, parts, fill)
			if fill {
				s.ends[index] = int32(parts)
			}
			index++
		}
	}
	return at, parts, nil
}
