//go:build !armprobe || (cutsprobe && pitchprobe && stripsprobe && twinsprobe && triosprobe && corpus128probe && widekeysprobe && suffixesprobe && peelprobe && gridprobe && foundprobe && mendprobe && panel32probe)

package indexpanel

// Read each block of dictionary words once per visit. The first
// block may be visited again when start is not a multiple of 32.
// Emitted labels, including the result of any tie, must be identical
// to the scalar traversal. A completely empty column emits nothing.
func (p *mendPart) discoverPanel(terms []peelMask, k, start int, fold bool) bool {
	var b panelBasis
	var panel mendPanel
	for done := 0; done < k; {
		from := start + done
		if from >= k {
			from -= k
		}
		n := min(k-done, k-from, 32-(from&31))
		done += n
		if !panel.load(terms, from>>5) {
			continue
		}
		for j := from; j < from+n; j++ {
			x := panel[j&31]
			if x == (walshBits{}) {
				continue
			}
			var label byte
			var r walshBits
			var ok bool
			if fold {
				label, r, ok = b.nearFold(x)
			} else {
				label, r, ok = b.near(x)
			}
			if !ok {
				if b.n == 8 {
					return false
				}
				b.rows[b.n], b.pivot[b.n] = r, r.first()
				label |= 1 << b.n
				b.n++
			} else {
				for i := r.first(); i >= 0; i = r.first() {
					e := walshEntry{byte(i), byte(j)}
					if mendBit(x, i) != 0 {
						p.extra[p.nextra] = e
						p.nextra++
					} else {
						p.down[p.ndown] = e
						p.ndown++
					}
					r[i>>5] &^= 1 << (i & 31)
				}
			}
			if label != 0 {
				p.full[p.nfull] = walshEntry{label, byte(j)}
				p.nfull++
			}
		}
	}
	p.assignKeys(&b.walshBasis, len(terms))
	for i := range p.ndown {
		p.down[i].index = p.keys[p.down[i].index]
	}
	return true
}

// PackPanel32 uses the same wire format and reader as PackMendWalsh.
// With fold disabled it changes column collection only.
func PackPanel32(a []int8, m, k, start int, fold bool) (*MendWalshPlan, error) {
	if start < 0 || start >= k {
		return nil, ErrShape
	}
	var groups [16]peelTable
	n, err := peelGroups(a, m, k, start, true, &groups)
	if err != nil {
		return nil, err
	}
	return panelFit(groups[:n], m, k, start, fold)
}

func panelFit(groups []peelTable, m, k, start int, fold bool) (*MendWalshPlan, error) {
	var parts [2]mendPart
	if len(groups) != 2 || !parts[0].discoverPanel(groups[0].terms, k, start, fold) ||
		!parts[1].discoverPanel(groups[1].terms, k, start, fold) {
		return panelFallback(groups, m, k)
	}
	return panelEmit(groups, m, k, &parts), nil
}

func panelFallback(groups []peelTable, m, k int) (*MendWalshPlan, error) {
	ordinary, err := emitPeel(groups, m, k)
	if err != nil {
		return nil, err
	}
	return &MendWalshPlan{FoundWalshPlan: FoundWalshPlan{m: m, k: k, ordinary: ordinary}}, nil
}

func panelEmit(groups []peelTable, m, k int, parts *[2]mendPart) *MendWalshPlan {
	at := 2 * m
	data := make([]byte, at+parts[0].size()+parts[1].size())
	for j := range parts {
		p := &parts[j]
		end := at + p.size()
		p.encode(data[at:end])
		for i, u := range groups[j].code {
			data[2*i+j] = p.keys[u]
		}
		at = end
	}
	return &MendWalshPlan{FoundWalshPlan: FoundWalshPlan{m: m, k: k, data: data}}
}
