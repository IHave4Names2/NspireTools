//go:build !windows

package main

import (
	"flag"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	if len(os.Args) == 2 && os.Args[1] == "--check" {
		os.Exit(selfCheck())
	}
	var o options
	flag.BoolVar(&o.combine, "combine", false, "put every program in one .tns")
	flag.StringVar(&o.outDir, "o", "", "output folder")
	flag.IntVar(&o.screen, "screen", 0, "0 auto, 1 black and white, 2 colour")
	source := flag.String("compile", "", "compile a .c, .lua or .txt (TI-BASIC) file")
	dump := flag.String("dump", "", "print the script inside a .tns")
	flag.Parse()
	if *dump != "" {
		b, _ := os.ReadFile(*dump)
		if g, err := luaFrom(b); err != nil {
			fmt.Println(err)
		} else {
			fmt.Print(g.script)
		}
		return
	}
	if *source != "" {
		b, err := os.ReadFile(*source)
		if err != nil {
			fmt.Println(err)
			os.Exit(1)
		}
		out, msgs := compileSource(langOf(*source), titleOf(*source), string(b), filepath.Dir(*source))
		for _, m := range msgs {
			fmt.Println(m)
		}
		if out == nil {
			os.Exit(1)
		}
		os.WriteFile(filepath.Join(o.outDir, titleOf(*source)+".tns"), out, 0o644)
		return
	}
	if len(convert(flag.Args(), o, func(s string) { fmt.Println(s) })) == 0 {
		os.Exit(1)
	}
}
