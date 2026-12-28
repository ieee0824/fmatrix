//go:build (darwin || linux) && (!arm64 || purego)

package main

func foldVector(d, w []int32) { foldScalar(d, w) }
