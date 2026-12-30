package factorgrid

// One arity dispatch for each run. All positions are inferred.
// The zero-term case has no source and the one-term case may read
// address zero. Nonempty sums do not contain zero padding.
func emitRuns[T tapeIndex](runs []tapeRun, refs []T, y []int64, n int, w []int64) {
	i, j := 0, 0
	for _, r := range runs {
		end, k := int(r.end), int(r.arity)
		switch k {
		case 0:
			for ; i < end; i++ {
				y[i*n] = 0
			}
		case 1:
			for ; i < end; i++ {
				y[i*n] = w[refs[j]]
				j++
			}
		case 2:
			for ; i < end; i++ {
				y[i*n] = w[refs[j]] + w[refs[j+1]]
				j += 2
			}
		case 3:
			for ; i < end; i++ {
				y[i*n] = w[refs[j]] + w[refs[j+1]] + w[refs[j+2]]
				j += 3
			}
		case 4:
			for ; i < end; i++ {
				y[i*n] = w[refs[j]] + w[refs[j+1]] + w[refs[j+2]] + w[refs[j+3]]
				j += 4
			}
		default:
			for ; i < end; i++ {
				next := j + k
				v := w[refs[j]]
				j++
				for ; j < next; j++ {
					v += w[refs[j]]
				}
				y[i*n] = v
			}
		}
	}
}

func emitRuns4[T tapeIndex](runs []tapeRun, refs []T, y []int64, n int, w []int64) {
	i, j := 0, 0
	for _, r := range runs {
		end, k := int(r.end), int(r.arity)
		switch k {
		case 0:
			for ; i < end; i++ {
				*(*tapePanel)(y[i*n:]) = tapePanel{}
			}
		case 1:
			for ; i < end; i++ {
				*(*tapePanel)(y[i*n:]) = *panelAt(w, int(refs[j]))
				j++
			}
		case 2:
			for ; i < end; i++ {
				v := *panelAt(w, int(refs[j]))
				v.plus(panelAt(w, int(refs[j+1])))
				*(*tapePanel)(y[i*n:]) = v
				j += 2
			}
		case 3:
			for ; i < end; i++ {
				v := *panelAt(w, int(refs[j]))
				v.plus(panelAt(w, int(refs[j+1])))
				v.plus(panelAt(w, int(refs[j+2])))
				*(*tapePanel)(y[i*n:]) = v
				j += 3
			}
		case 4:
			for ; i < end; i++ {
				v := *panelAt(w, int(refs[j]))
				v.plus(panelAt(w, int(refs[j+1])))
				v.plus(panelAt(w, int(refs[j+2])))
				v.plus(panelAt(w, int(refs[j+3])))
				*(*tapePanel)(y[i*n:]) = v
				j += 4
			}
		default:
			for ; i < end; i++ {
				next := j + k
				v := *panelAt(w, int(refs[j]))
				j++
				for ; j < next; j++ {
					v.plus(panelAt(w, int(refs[j])))
				}
				*(*tapePanel)(y[i*n:]) = v
			}
		}
	}
}
