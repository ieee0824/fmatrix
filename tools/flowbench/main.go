// Command flowbench times alternative propagation policies, including
// independent sparse and dictionary controls, on fixed integer matrices.
package main

import (
	"flag"

	"fmatrix/internal/benchpair"
)

func main() {
	cmd := benchpair.Register(flag.CommandLine, 55101)
	flag.Parse()
	if flag.NArg() != 0 {
		panic("unexpected arguments")
	}
	cmd.Execute(flowJobs(), "positive")
}
