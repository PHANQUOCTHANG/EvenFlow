package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"

	"github.com/eventflow/eventflow/tools/newservice"
)

func main() {
	name := flag.String("name", "", "ten service (vd: analytics)")
	port := flag.Int("port", 8089, "cong HTTP mac dinh")
	out := flag.String("out", "", "duong dan thu muc dich (mac dinh services/<name>)")
	flag.Parse()

	if *name == "" {
		fmt.Fprintln(os.Stderr, "bat buoc tham so -name")
		os.Exit(2)
	}
	outDir := *out
	if outDir == "" {
		outDir = filepath.Join("services", *name)
	}
	if err := newservice.Generate(newservice.Options{
		Name:   *name,
		Port:   *port,
		OutDir: outDir,
	}); err != nil {
		fmt.Fprintf(os.Stderr, "newservice: %v\n", err)
		os.Exit(1)
	}
	fmt.Printf("Da tao service %s tai %s\n", *name, outDir)
}
