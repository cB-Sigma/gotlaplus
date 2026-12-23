package gosrc

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/cB-Sigma/gotlaplus/internal/tlcjar"
)

// Config says how to check a set of Go files.
type Config struct {
	Options
	Engine    string // "auto", "tlc", "go" or "both"
	OutDir    string // where the .tla and .cfg go; default: next to the source
	MaxStates int    // limit for the built-in search
	Jar       string // tla2tools.jar; default: found as the library finds it
	Download  bool   // fetch the pinned TLA+ tools if no jar is found
	Timeout   time.Duration
}

// Report is the outcome of Check.
type Report struct {
	Program   *Program
	TLAPath   string
	CFGPath   string
	Native    *Result
	TLC       *TLCResult // nil when TLC did not run
	TLCNote   string     // why TLC did not run
	Violation *Violation
}

// mutateModule lets a test damage the generated TLA+ on purpose, to show
// that a difference between the two engines is noticed.
var mutateModule func(string) string

// Check translates the files, writes the TLA+ module, and checks the
// program with TLC, the built-in search, or both. When both run they must
// agree, and Check returns an error if they do not.
func Check(files []string, cfg Config) (*Report, error) {
	if cfg.Engine == "" {
		cfg.Engine = "auto"
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 10 * time.Minute
	}
	prog, err := Translate(files, cfg.Options)
	if err != nil {
		return nil, err
	}
	m := &Machine{P: prog}
	init, err := m.Initial()
	if err != nil {
		return nil, err
	}
	module, tlcCfg, err := prog.TLA(init)
	if err != nil {
		return nil, err
	}
	if mutateModule != nil {
		module = mutateModule(module)
	}
	dir := cfg.OutDir
	if dir == "" {
		dir = filepath.Dir(files[0])
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, err
	}
	rep := &Report{Program: prog, TLAPath: filepath.Join(dir, prog.Name+".tla"), CFGPath: filepath.Join(dir, prog.Name+".cfg")}
	if err := os.WriteFile(rep.TLAPath, []byte(module), 0o644); err != nil {
		return nil, err
	}
	if err := os.WriteFile(rep.CFGPath, []byte(tlcCfg), 0o644); err != nil {
		return nil, err
	}

	rep.Native, err = m.Search(cfg.MaxStates)
	if err != nil {
		return nil, err
	}
	rep.Violation = rep.Native.Violation
	if cfg.Engine == "go" {
		return rep, nil
	}
	if rep.Violation == nil && !rep.Native.Complete {
		// TLC would not finish either; do not make the user wait for it.
		rep.TLCNote = "the built-in search did not finish, so TLC was not started"
		return rep, nil
	}

	java, jerr := tlcjar.Java()
	var jar string
	if jerr == nil {
		jar, jerr = tlcjar.Find(cfg.Jar, "-tlc-jar", cfg.Download)
	}
	if jerr != nil {
		if cfg.Engine != "auto" {
			return nil, jerr
		}
		rep.TLCNote = jerr.Error()
		return rep, nil
	}
	if jar, err = filepath.Abs(jar); err != nil {
		return nil, err
	}
	rep.TLC, err = RunTLC(java, jar, dir, prog.Name, cfg.Timeout)
	if err != nil {
		return nil, err
	}
	if err := agree(rep.Native, rep.TLC); err != nil {
		return nil, err
	}
	if rep.TLC.Verdict != "ok" {
		// Show the counterexample TLC found, as Go steps.
		if rep.Violation, err = m.Follow(rep.TLC); err != nil {
			return nil, fmt.Errorf("%v. This is a bug in gotlaplus; please report it with the Go file", err)
		}
	}
	return rep, nil
}

// agree checks that the two engines reached the same conclusion.
func agree(native *Result, tlc *TLCResult) error {
	bug := func(format string, args ...any) error {
		return fmt.Errorf("TLC and the built-in search disagree: "+format+". This is a bug in gotlaplus; please report it with the Go file", args...)
	}
	want := "ok"
	if v := native.Violation; v != nil {
		switch v.Kind {
		case Deadlock, Leak:
			want = "deadlock"
		default:
			want = "invariant"
		}
	}
	if !native.Complete && native.Violation == nil {
		return nil // the built-in search gave up; TLC's answer stands
	}
	if want != tlc.Verdict {
		return bug("TLC says %q, the built-in search says %q", tlc.Verdict, want)
	}
	if want == "ok" && native.States != tlc.States {
		return bug("TLC found %d states, the built-in search %d", tlc.States, native.States)
	}
	if want != "ok" && native.Depth != tlc.Steps {
		return bug("TLC's shortest counterexample has %d steps, the built-in search's %d", tlc.Steps, native.Depth)
	}
	return nil
}

// Summary is the closing lines of the command's output.
func (r *Report) Summary() string {
	var b strings.Builder
	for _, n := range r.Program.Notes {
		fmt.Fprintf(&b, "Note: %s.\n", n)
	}
	fmt.Fprintf(&b, "Wrote %s and %s.\n", r.TLAPath, filepath.Base(r.CFGPath))
	switch {
	case r.TLC != nil && r.TLC.Verdict == "ok":
		fmt.Fprintf(&b, "TLC checked all %d states and found no violation. The built-in search agrees.\n", r.TLC.States)
	case r.TLC != nil:
		what := "a deadlock"
		if r.Violation != nil && r.Violation.Kind == Leak {
			what = "the leak (a deadlock in the TLA+ model)"
		}
		if r.TLC.Verdict == "invariant" {
			what = "a violation of " + strings.TrimPrefix(r.TLC.Invariant, "Inv_")
		}
		fmt.Fprintf(&b, "TLC found %s after %d steps of the TLA+ model. The built-in search agrees.\n", what, r.TLC.Steps)
	default:
		if r.Native.Violation == nil && r.Native.Complete {
			fmt.Fprintf(&b, "The built-in search checked all %d states and found no violation.\n", r.Native.States)
		} else if r.Native.Violation == nil {
			fmt.Fprintf(&b, "Not finished: the search stopped after %d states without finding a violation. This is not a pass.\n", r.Native.States)
			if r.Program.API {
				b.WriteString("The program may never run out of new states, for example because each call allocates. Limit the calls with -calls, or raise -max-states.\n")
			} else {
				b.WriteString("Make the program smaller, or raise -max-states.\n")
			}
		} else {
			fmt.Fprintf(&b, "Found by the built-in search after %d steps (%d states).\n", r.Native.Depth, r.Native.States)
		}
		if r.TLCNote != "" {
			fmt.Fprintf(&b, "TLC did not run: %s.\n", r.TLCNote)
		}
	}
	return b.String()
}
