package gosrc

import (
	"fmt"
	"path/filepath"
	"strings"
)

// Kind is the kind of a violation.
type Kind string

const (
	Panic           Kind = "panic"
	Deadlock        Kind = "deadlock"
	Leak            Kind = "goroutine leak"
	Race            Kind = "data race"
	InvariantBroken Kind = "invariant"
)

// Violation is something that went wrong, with the steps that lead to it.
type Violation struct {
	Kind    Kind
	Subject string // data race: " on <variable>" when it has a name
	Message string
	Trace   []Step
	Blocked []string // deadlock and leak: where each stuck goroutine is
}

// Result is the outcome of a search.
type Result struct {
	Violation *Violation
	States    int  // distinct states seen
	Depth     int  // steps to the violation, or the longest path explored
	Complete  bool // false when the search stopped at MaxStates
}

type node struct {
	s      *State
	parent int
	step   Step
	depth  int
}

// Search explores every state of the program breadth-first, so the first
// violation it meets is one with the fewest steps.
func (m *Machine) Search(maxStates int) (*Result, error) {
	init, err := m.Initial()
	if err != nil {
		return nil, err
	}
	if maxStates <= 0 {
		maxStates = 1_000_000
	}
	nodes := []node{{s: init, parent: -1}}
	seen := map[string]bool{init.key(m.P): true}
	res := &Result{Complete: true}
	trace := func(i int) []Step {
		var steps []Step
		for ; nodes[i].parent >= 0; i = nodes[i].parent {
			steps = append(steps, nodes[i].step)
		}
		for l, r := 0, len(steps)-1; l < r; l, r = l+1, r-1 {
			steps[l], steps[r] = steps[r], steps[l]
		}
		return steps
	}
	if v := m.violates(init); v != nil {
		res.Violation, res.States = v, 1
		return res, nil
	}
	for i := 0; i < len(nodes); i++ {
		cur := nodes[i]
		next := m.successors(cur.s)
		if len(next) == 0 && len(cur.s.gs) > 0 {
			v := m.stuck(cur.s)
			v.Trace = trace(i)
			res.Violation, res.States, res.Depth = v, len(seen), cur.depth
			return res, nil
		}
		for _, n := range next {
			k := n.s.key(m.P)
			if seen[k] {
				continue
			}
			seen[k] = true
			nodes = append(nodes, node{s: n.s, parent: i, step: n.step, depth: cur.depth + 1})
			if cur.depth+1 > res.Depth {
				res.Depth = cur.depth + 1
			}
			if v := m.violates(n.s); v != nil {
				v.Trace = trace(len(nodes) - 1)
				res.Violation, res.States = v, len(seen)
				res.Depth = cur.depth + 1
				return res, nil
			}
			if len(seen) >= maxStates {
				res.Complete, res.States = false, len(seen)
				return res, nil
			}
		}
		nodes[i].s = nil // free memory; only the links are needed now
	}
	res.States = len(seen)
	return res, nil
}

// quiescent reports whether every caller is between calls (API mode).
func (m *Machine) quiescent(s *State) bool {
	for id, g := range s.gs {
		if !strings.Contains(id, ".") && len(g.stack) != 1 {
			return false
		}
	}
	return true
}

func (m *Machine) violates(s *State) *Violation {
	for _, id := range sortedKeys(s.gs) {
		if g := s.gs[id]; g.panic != "" {
			return &Violation{Kind: Panic, Message: g.panic}
		}
	}
	if m.P.Race {
		if v := m.race(s); v != nil {
			return v
		}
	}
	if m.P.API && !m.quiescent(s) {
		return nil
	}
	for _, inv := range m.P.Invariants {
		if !(env{s: s}).eval(inv.Cond).(bool) {
			return &Violation{Kind: InvariantBroken, Message: inv.Name + " is false"}
		}
	}
	return nil
}

func (m *Machine) stuck(s *State) *Violation {
	v := &Violation{Kind: Deadlock, Message: "all goroutines are asleep"}
	if _, mainAlive := s.gs["0"]; !mainAlive && !m.P.API {
		v.Kind = Leak
		n := len(s.gs)
		v.Message = fmt.Sprintf("main returned, but %d goroutine%s can never finish", n, map[bool]string{true: "", false: "s"}[n == 1])
	}
	for _, id := range sortedKeys(s.gs) {
		in := m.shown(s.gs[id], m.instr(s.gs[id]))
		v.Blocked = append(v.Blocked, fmt.Sprintf("%s is stuck at %s:%d  %s", goroutineName(m.P, id), filepath.Base(in.Pos.Filename), in.Pos.Line, in.Src))
	}
	return v
}

// Format renders a violation the way the command prints it. Consecutive
// steps of one goroutine on one source line are shown as a single row.
func (v *Violation) Format(p *Program) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s%s: %s\n", v.Kind, v.Subject, v.Message)
	for _, bl := range v.Blocked {
		fmt.Fprintf(&b, "  %s\n", bl)
	}
	type row struct {
		who, loc, text, note string
		g                    string
		line                 int
	}
	var rows []row
	for _, st := range v.Trace {
		if st.Line == 0 && !strings.HasPrefix(st.Note, "call ") {
			continue // returning and other bookkeeping
		}
		if strings.HasPrefix(st.File, "gotlaplus/") {
			continue // inside a built-in package, with no user line to show
		}
		r := row{g: st.G, line: st.Line, who: goroutineName(p, st.G), text: st.Src, note: st.Note,
			loc: fmt.Sprintf("%s:%d", filepath.Base(st.File), st.Line)}
		if st.Line == 0 {
			r.loc, r.text, r.note, r.line = "", st.Note, "", -len(rows)-1
		}
		if st.Partner != "" {
			r.who += " -> " + goroutineName(p, st.Partner)
		}
		if n := len(rows); n > 0 && rows[n-1].g == r.g && rows[n-1].line == r.line && st.Partner == "" {
			if r.note != "" {
				rows[n-1].note = r.note
			}
			continue
		}
		rows = append(rows, r)
	}
	b.WriteString("\n")
	wWho, wLoc, wText := 0, 0, 0
	for _, r := range rows {
		wWho, wLoc = max(wWho, len(r.who)), max(wLoc, len(r.loc))
		if r.note != "" {
			wText = max(wText, len(r.text))
		}
	}
	for i, r := range rows {
		line := fmt.Sprintf("  %3d  %-*s  %-*s  %s", i+1, wWho, r.who, wLoc, r.loc, r.text)
		if r.note != "" {
			line = fmt.Sprintf("  %3d  %-*s  %-*s  %-*s  // %s", i+1, wWho, r.who, wLoc, r.loc, wText, r.text, r.note)
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	return b.String()
}
