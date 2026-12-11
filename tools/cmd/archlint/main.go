package main

import (
	"flag"
	"fmt"
	"os"

	"github.com/eventflow/eventflow/tools/archlint"
)

func main() {
	root := flag.String("root", ".", "thu muc goc cua repo EventFlow")
	flag.Parse()

	violations, err := archlint.CheckServices(*root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "archlint error: %v\n", err)
		os.Exit(2)
	}
	if len(violations) > 0 {
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "FAIL archlint:", v.String())
		}
		fmt.Fprintf(os.Stderr, "archlint: %d violation(s)\n", len(violations))
		os.Exit(1)
	}
	fmt.Println("archlint: OK")
}
