package factorgrid

// Simulate the forward evaluator to resolve live indices and measure
// the joint high-water mark. The last use of each atom initializes
// its reverse accumulator, including uses by scaled leaves.
func (p *MergeFirst) pack(f firstForest) {
	z := &p.layout
	z.Shared = f.named
	active := 0
	for _, v := range f.rows[f.products+f.named:] {
		if v.leaves > 0 {
			active++
		}
		z.Leaves = max(z.Leaves, v.leaves)
	}
	z.Actions = p.adds + active + f.named + p.outputs
	p.code = make([]byte, (z.Actions+1)/2)
	refs := make([]uint32, 0, p.adds+active)
	count := make([]int, p.inputs)
	for _, v := range f.children {
		if v.kind == firstAtom {
			count[v.index]++
		}
	}
	for _, v := range p.products {
		count[v.src-1]++
	}
	original := p.products
	p.products = make([]tapeProduct, 0, len(original))
	position := make([]int, f.products+f.named)
	saved := make([]int, 0, f.products+f.named)
	depth, step, high, ma, ms := 0, 0, 0, 0, 0
	f.walk(func(c byte, i int) {
		switch c & 7 {
		case firstOut:
			if c != firstZero {
				depth--
			}
			if depth != 0 {
				panic("unfinished output")
			}
			z.Live = max(z.Live, len(saved))
		case firstSave:
			position[i] = len(saved)
			saved = append(saved, i)
			if c&firstAdd != 0 {
				depth--
			}
		case firstScale:
			v := original[i]
			k := v.src - 1
			count[k]--
			if count[k] == 0 {
				v.src |= linearLast
			}
			if f.rows[i].delta != 0 {
				v.src |= linearProduct
				position[i] = len(saved)
				saved = append(saved, i)
				z.SharedProducts++
			}
			p.products = append(p.products, v)
			z.Atoms++
			if c&firstAdd == 0 {
				depth++
			}
		case firstAtom:
			count[i]--
			if count[i] == 0 {
				c = (c & firstAdd) | firstAssign
			}
			ma = max(ma, i)
			refs = append(refs, uint32(i))
			z.Atoms++
			if c&firstAdd == 0 {
				depth++
			}
		case firstRead, firstLast:
			j := position[i]
			z.Reuses++
			if c&7 == firstLast {
				end := len(saved) - 1
				if j == end {
					c = (c & firstAdd) | firstTail
					z.Tail++
				} else {
					saved[j] = saved[end]
					position[saved[j]] = j
				}
				saved = saved[:end]
			}
			if c&7 != firstTail {
				ms = max(ms, j)
				refs = append(refs, uint32(j))
			}
			if c&firstAdd == 0 {
				depth++
			}
		}
		high = max(high, len(saved))
		z.Peak = max(z.Peak, len(saved)+depth)
		p.setOp(step, c)
		step++
	})

	want := z.Live
	if active > 0 {
		want++
	}
	if len(p.products) != f.products || z.Peak != want || step != z.Actions || depth != 0 || len(saved) != 0 || high != z.Live || z.Atoms+z.Reuses != p.adds+active {
		panic("invalid first-use counts")
	}
	z.AtomBytes, z.ReuseBytes = indexWidth(ma), indexWidth(ms)
	p.ids = make([]byte, (z.Atoms-f.products)*z.AtomBytes+(z.Reuses-z.Tail)*z.ReuseBytes)
	j := 0
	for i := range step {
		var w int
		switch p.op(i) & 7 {
		case firstAtom, firstAssign:
			w = z.AtomBytes
		case firstRead, firstLast:
			w = z.ReuseBytes
		default:
			continue
		}
		v := refs[0]
		refs = refs[1:]
		for range w {
			p.ids[j] = byte(v)
			v >>= 8
			j++
		}
	}
}
