//go:build !darwin || !cgo || !accelerate

package main

func initBLAS() {}

var accelerate func([]float32, []float32, []float32, int, int, int)
