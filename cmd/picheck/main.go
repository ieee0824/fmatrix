// Command picheck runs as an initramfs entry point or a regular executable.
package main

import (
	"fmatrix"
	"fmt"
	"os"
	"runtime"
)

func main() {
	fmt.Println("fmatrix boot", runtime.GOOS, runtime.GOARCH, os.Getpid())
	a := []float32{1, 2, 3, 4}
	c := make([]float32, 4)
	fmatrix.Mul(c, a, a, 2, 2, 2)
	fmt.Println(c)
	fmt.Println("FM-DONE")
}
