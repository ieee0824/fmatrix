//go:build benchcontrol

package main

import "fmatrix/residual"

func init() { shiftRow = residual.BenchmarkShift }
