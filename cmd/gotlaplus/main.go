// Command gotlaplus checks ordinary Go code by translating it to TLA+.
//
//	gotlaplus check counter.go
//
// It writes counter.tla next to the file, checks it with TLC, and prints
// any violation as the Go steps that lead to it.
package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/cB-Sigma/gotlaplus/internal/gosrc"
)

const usage = `gotlaplus translates Go code to TLA+ and checks it.

Usage:

  gotlaplus check [flags] file.go...
  gotlaplus check [flags] directory

A package with func main is run once, under every ordering of its
goroutines. In any other package the exported functions are called in
every order, with every argument from a small set of values.

Exported functions of type func() bool are rules that must always hold.
A panic, a data race, a deadlock and a goroutine that can never finish
are violations.

Flags:
`

func main() {
	if len(os.Args) < 2 || os.Args[1] != "check" {
		fmt.Fprint(os.Stderr, usage)
		flags(&gosrc.Config{}).PrintDefaults()
		os.Exit(2)
	}
	var cfg gosrc.Config
	fs := flags(&cfg)
	ints := fs.Lookup("ints")
	fs.Parse(os.Args[2:])
	cfg.NoRace = fs.Lookup("race").Value.String() == "false"
	files, err := sources(fs.Args())
	if err == nil {
		cfg.Ints, err = parseInts(ints.Value.String())
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "gotlaplus:", err)
		os.Exit(2)
	}
	rep, err := gosrc.Check(files, cfg)
	if err != nil {
		var u *gosrc.Unsupported
		if errors.As(err, &u) {
			fmt.Fprintf(os.Stderr, "%v\n\ngotlaplus check understands a subset of Go. Nothing was checked.\n", err)
		} else {
			fmt.Fprintln(os.Stderr, "gotlaplus:", err)
		}
		os.Exit(2)
	}
	if rep.Violation != nil {
		fmt.Print(rep.Violation.Format(rep.Program))
		fmt.Println()
		fmt.Print(rep.Summary())
		os.Exit(1)
	}
	fmt.Print(rep.Summary())
	if rep.TLC == nil && !rep.Native.Complete {
		os.Exit(1)
	}
}

func flags(cfg *gosrc.Config) *flag.FlagSet {
	fs := flag.NewFlagSet("gotlaplus check", flag.ExitOnError)
	fs.StringVar(&cfg.Engine, "engine", "auto", "`which` checker decides: tlc, go (built in, no Java), both, or auto (TLC when Java and tla2tools.jar are available)")
	fs.StringVar(&cfg.OutDir, "o", "", "`directory` for the .tla and .cfg files (default: next to the Go file)")
	fs.StringVar(&cfg.Jar, "tlc-jar", "", "`path` to tla2tools.jar (default: $GOTLA_TLA2TOOLS, then the download cache)")
	fs.BoolVar(&cfg.Download, "download-tlc", false, "download the TLA+ tools if no tla2tools.jar is found")
	fs.IntVar(&cfg.Calls, "calls", 0, "`number` of calls each caller makes before it stops (packages without main; 0 for no limit)")
	fs.IntVar(&cfg.Callers, "callers", 1, "`number` of goroutines calling the exported functions at once (packages without main)")
	fs.String("ints", "0,1,2", "`values` an int parameter of an exported function can take")
	race := fs.Bool("race", true, "report data races")
	_ = race
	fs.IntVar(&cfg.MaxStates, "max-states", 1_000_000, "stop the built-in search after this `many` states")
	fs.Usage = func() {
		fmt.Fprint(os.Stderr, usage)
		fs.PrintDefaults()
	}
	return fs
}

func parseInts(s string) ([]int, error) {
	var out []int
	for _, part := range strings.Split(s, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(part))
		if err != nil {
			return nil, fmt.Errorf("-ints: %q is not an integer", part)
		}
		out = append(out, n)
	}
	return out, nil
}

// sources expands the arguments to the Go files to check.
func sources(args []string) ([]string, error) {
	if len(args) == 0 {
		return nil, errors.New("check needs a Go file or a directory")
	}
	var files []string
	for _, a := range args {
		info, err := os.Stat(a)
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			files = append(files, a)
			continue
		}
		matches, _ := filepath.Glob(filepath.Join(a, "*.go"))
		for _, m := range matches {
			if !strings.HasSuffix(m, "_test.go") {
				files = append(files, m)
			}
		}
	}
	if len(files) == 0 {
		return nil, errors.New("no Go files to check")
	}
	return files, nil
}
