package main

import (
	"fmt"
	"io"
	"os"

	"github.com/glennhartmann/ledger-tools/src/transactionsorter/lib"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stderr))
}

func run(args []string, stderr io.Writer) int {
	if len(args) != 1 {
		fmt.Fprintln(stderr, "Usage: transactionsorter <file>")
		fmt.Fprintln(stderr, "Sort Ledger transactions by date in place.")
		return 1
	}

	if err := lib.SortFile(args[0]); err != nil {
		fmt.Fprintf(stderr, "transactionsorter: %v\n", err)
		return 1
	}
	return 0
}
