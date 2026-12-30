// Independent Go evaluation of the public lambda-M feature transform.
// Reference and array conventions: docs/WEIGHT_PROGRAMS.md. No learned
// values are built into this program.
package main

import "math"

const (
	side     = 28
	pixels   = side * side
	features = 47
	classes  = 10
	regions  = 13
)

type input [features]float32
type scores [classes]float64

// Force the rounding points of the single-precision transform even when
// fused multiply-add is available. A byte is a grey value in [0,255].
func mul(x, y float32) float32 { return float32(x * y) }
func root(x float32) float32   { return float32(math.Sqrt(float64(x))) }
func abs(x float32) float32    { return max(x, -x) }

type frame struct{ x, y, tilt, width, height float32 }

func axes(grey []byte) frame {
	var moment [6]float32
	for k, s := range grey {
		if s == 0 {
			continue
		}
		a, b := float32(k%side), float32(k/side)
		basis := [6]float32{1, a, b, a * a, a * b, b * b}
		for j, t := range basis {
			moment[j] += mul(float32(s), t)
		}
	}
	count := max(1, moment[0])
	for i := 1; i < len(moment); i++ {
		moment[i] /= count
	}
	x, y := moment[1], moment[2]
	v := max(1, moment[5]-mul(y, y))
	shear := (moment[4] - mul(x, y)) / v
	residual := moment[3] - mul(x, x) - mul(mul(shear, shear), v)
	return frame{x, y, shear, root(max(5, residual)), root(v)}
}

func tent(x float32, grid int) float32 {
	return max(0, 1-abs(x-mul(float32(grid-2), 0.7)))
}

// Each interior pixel contributes to two of four unsigned orientation
// bins. The second bin index depends on the sign of the slope.
func gradients(grey []byte, f frame) [regions][4]float32 {
	var cells [regions][4]float32
	for j := side + 1; j < pixels-side-1; j++ {
		col := j % side
		if col == 0 || col == side-1 {
			continue
		}
		h := float32(grey[j+1]) - float32(grey[j-1])
		v := float32(grey[j+side]) - float32(grey[j-side])
		if h == 0 && v == 0 {
			continue
		}
		u, w := h*f.width, (v+mul(f.tilt, h))*f.height
		straight, dq := 0, 3
		if abs(u) < abs(w) {
			straight = 2
		}
		if u*w > 0 {
			dq = 1
		}
		step, diag := abs(abs(u)-abs(w)), min(abs(u), abs(w))*root(2)
		dy := float32(j/side) - f.y
		px, py := (float32(col)-f.x-mul(f.tilt, dy))/f.width, dy/f.height
		var a, b [5]float32
		for k := range 5 {
			a[k] = tent(px, k)
			b[k] = tent(py, k)
		}
		for cell := range cells {
			id := cell * 2
			scale := a[id%5] * b[id/5]
			cells[cell][straight] += mul(scale, step)
			cells[cell][dq] += mul(scale, diag)
		}
	}
	return cells
}

func encode(grey []byte) (out input) {
	g := gradients(grey, axes(grey))
	var mass float32
	for _, x := range g {
		for _, v := range x {
			mass += v
		}
	}
	scale := max(root(mass), float32(1e-4))
	pos := 0
	for j, x := range g {
		var s float32
		for i, v := range x {
			x[i] = root(v) / scale
			s += x[i]
		}
		for k := range x {
			x[k] -= mul(s, 3.0/16)
		}
		switch j {
		case 0, 2, 6, 10, 12:
			for _, sign := range [3][3]float32{{-1, 1, -1}, {1, -1, -1}, {-1, -1, 1}} {
				out[pos] = 0.5 * (x[0] + mul(x[1], sign[0]) + mul(x[2], sign[1]) + mul(x[3], sign[2]))
				pos++
			}
		default:
			pos += copy(out[pos:], x[:])
		}
	}
	if pos != features {
		panic("feature count")
	}
	return
}
