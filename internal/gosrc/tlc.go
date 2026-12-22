package gosrc

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

// TLCResult is what TLC said about a module.
type TLCResult struct {
	Verdict   string   // "ok", "invariant", "deadlock"
	Invariant string   // the invariant that failed
	States    int      // distinct states
	Steps     int      // length of the counterexample
	Trace     []string // per state of the counterexample, a signature of where each goroutine is
	Output    string
}

var (
	reTLCStates  = regexp.MustCompile(`(\d+) states generated, (\d+) distinct states found`)
	reTLCInv     = regexp.MustCompile(`Error: Invariant (\w+) is violated`)
	reTLCState   = regexp.MustCompile(`(?m)^State \d+: `)
	reTLCPC      = regexp.MustCompile(`pc \|-> "(\w+)"`)
	reTLCVersion = regexp.MustCompile(`TLC2 Version ([^\n]+)`)
)

// RunTLC checks dir/name.tla with TLC.
func RunTLC(java, jar, dir, name string, timeout time.Duration) (*TLCResult, error) {
	scratch, err := os.MkdirTemp("", "gotlaplus-tlc-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	// One worker makes TLC's breadth-first search report a shortest trace.
	// It gets its own temp directory because it unpacks its standard
	// modules there and removes them on exit.
	cmd := exec.CommandContext(ctx, java, "-XX:+UseParallelGC", "-Djava.io.tmpdir="+scratch, "-cp", jar, "tlc2.TLC",
		"-workers", "1", "-nowarning", "-metadir", filepath.Join(scratch, "states"), "-config", name+".cfg", name+".tla")
	cmd.Dir = dir
	raw, runErr := cmd.CombinedOutput()
	out := string(raw)
	res := &TLCResult{Output: out}
	if m := reTLCStates.FindAllStringSubmatch(out, -1); m != nil {
		res.States, _ = strconv.Atoi(m[len(m)-1][2])
	}
	switch {
	case ctx.Err() != nil:
		return res, fmt.Errorf("TLC did not finish within %s", timeout)
	case strings.Contains(out, "Model checking completed. No error has been found."):
		res.Verdict = "ok"
		return res, nil
	case reTLCInv.MatchString(out):
		res.Verdict = "invariant"
		res.Invariant = reTLCInv.FindStringSubmatch(out)[1]
	case strings.Contains(out, "Deadlock reached"):
		res.Verdict = "deadlock"
	default:
		return res, fmt.Errorf("TLC could not check the module (%v). Its output:\n%s", runErr, lastLines(out, 30))
	}
	idx := reTLCState.FindAllStringIndex(out, -1)
	for i, at := range idx {
		end := len(out)
		if i+1 < len(idx) {
			end = idx[i+1][0]
		}
		var pcs []string
		for _, m := range reTLCPC.FindAllStringSubmatch(out[at[0]:end], -1) {
			pcs = append(pcs, m[1])
		}
		sort.Strings(pcs)
		res.Trace = append(res.Trace, strings.Join(pcs, " "))
	}
	res.Steps = len(res.Trace) - 1
	return res, nil
}

// TLCVersion extracts the version line from TLC's output.
func TLCVersion(out string) string {
	if m := reTLCVersion.FindStringSubmatch(out); m != nil {
		return strings.TrimSpace(m[1])
	}
	return ""
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\n"), "\n")
	var kept []string
	for _, l := range lines {
		if !strings.HasPrefix(l, "Picked up ") {
			kept = append(kept, l)
		}
	}
	if len(kept) > n {
		kept = kept[len(kept)-n:]
	}
	return strings.Join(kept, "\n")
}

// signature is where each goroutine of s is, in the form RunTLC extracts
// from TLC's states.
func (m *Machine) signature(s *State) string {
	var pcs []string
	for _, g := range s.gs {
		for i, f := range g.stack {
			switch {
			case g.panic != "" && i == len(g.stack)-1:
				pcs = append(pcs, "panic")
			case f.pc < 0:
				pcs = append(pcs, "return")
			default:
				pcs = append(pcs, f.fn.Instrs[f.pc].Label)
			}
		}
	}
	sort.Strings(pcs)
	return strings.Join(pcs, " ")
}

// Follow replays TLC's counterexample in the built-in machine, so that it
// can be shown as Go steps. It fails if the machine cannot take the same
// path, which would mean the two disagree about the program.
func (m *Machine) Follow(tlc *TLCResult) (*Violation, error) {
	init, err := m.Initial()
	if err != nil {
		return nil, err
	}
	if len(tlc.Trace) == 0 || m.signature(init) != tlc.Trace[0] {
		return nil, fmt.Errorf("TLC's first state is not the program's initial state")
	}
	var steps []Step
	var walk func(s *State, i int) *Violation
	walk = func(s *State, i int) *Violation {
		if i == len(tlc.Trace)-1 {
			if v := m.violates(s); v != nil {
				return v
			}
			if len(s.gs) > 0 && len(m.successors(s)) == 0 {
				return m.stuck(s)
			}
			return nil
		}
		for _, n := range m.successors(s) {
			if m.signature(n.s) != tlc.Trace[i+1] {
				continue
			}
			steps = append(steps, n.step)
			if v := walk(n.s, i+1); v != nil {
				return v
			}
			steps = steps[:len(steps)-1]
		}
		return nil
	}
	v := walk(init, 0)
	if v == nil {
		return nil, fmt.Errorf("the built-in machine cannot follow TLC's counterexample")
	}
	v.Trace = append([]Step(nil), steps...)
	return v, nil
}
