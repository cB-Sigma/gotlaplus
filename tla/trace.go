package tla

import (
	"fmt"
	"strings"
)

// Headline is a one-line description of the violation.
func (v *Violation) Headline() string {
	switch v.Kind {
	case InvariantViolated:
		return fmt.Sprintf("invariant %q violated", v.Name)
	case AssertionFailed:
		s := "assertion failed: " + v.Message
		if v.Location != "" {
			s += " (" + v.Location + ")"
		}
		return s
	case Deadlock:
		// When main has returned, what is left is a leak rather than the whole
		// program seizing up. It is the same condition, named more usefully.
		mainStuck := len(v.Blocked) == 0
		for _, b := range v.Blocked {
			if strings.HasPrefix(b, "main is blocked") {
				mainStuck = true
			}
		}
		if !mainStuck {
			return fmt.Sprintf("goroutine leak: main returned, but %s can never finish", plural(len(v.Blocked), "goroutine"))
		}
		return "deadlock: no goroutine can make progress"
	case Panic:
		return "panic in model: " + v.Message
	}
	return v.Message
}

// Format renders the violation with its trace. res may be nil.
func (v *Violation) Format(res *Result) string { return v.format(res, "<this test>") }

func plural(n int, word string) string {
	if n == 1 {
		return fmt.Sprintf("1 %s", word)
	}
	return fmt.Sprintf("%d %ss", n, word)
}

func (v *Violation) format(res *Result, test string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "tla: %s\n", v.Headline())
	steps := len(v.Trace) - 1
	if res != nil && res.Truncated == "" {
		fmt.Fprintf(&b, "shortest schedule: %s (%s explored in %v)\n", plural(steps, "step"), plural(res.States, "state"), res.Elapsed.Round(100_000))
	} else {
		fmt.Fprintf(&b, "schedule: %s\n", plural(steps, "step"))
	}
	for _, line := range v.Blocked {
		fmt.Fprintf(&b, "  %s\n", line)
	}
	b.WriteString("\n")

	// Columns: step, goroutine, operation, location; then the state that
	// changed in this step.
	rows := make([][4]string, len(v.Trace))
	var w [4]int
	for i, s := range v.Trace {
		rows[i] = [4]string{fmt.Sprint(s.Index), s.Goroutine, s.Op, s.Location}
		if i == 0 {
			rows[i][0] = ""
		}
		for j, cell := range rows[i] {
			if j < 3 && len(cell) > w[j] {
				w[j] = len(cell)
			}
		}
	}
	var prev map[string]string
	for i, s := range v.Trace {
		r := rows[i]
		line := fmt.Sprintf("  %*s  %-*s  %-*s  %s", w[0], r[0], w[1], r[1], w[2], r[2], r[3])
		b.WriteString(strings.TrimRight(line, " "))
		b.WriteString("\n")
		cur := make(map[string]string, len(s.State))
		var changed []string
		for _, vs := range s.State {
			cur[vs.Name] = vs.Value
			if old, ok := prev[vs.Name]; i == 0 || !ok || old != vs.Value {
				changed = append(changed, vs.Name+" = "+vs.Value)
			}
		}
		if len(changed) > 0 {
			fmt.Fprintf(&b, "  %*s    %s\n", w[0], "", strings.Join(changed, ", "))
		}
		prev = cur
	}
	if v.Stack != "" {
		b.WriteString("\npanic stack:\n")
		for _, line := range strings.Split(v.Stack, "\n") {
			b.WriteString("  " + line + "\n")
		}
	}
	fmt.Fprintf(&b, "\nreplay this schedule:  GOTLA_REPLAY=%s go test -run %s\n", v.Replay, test)
	fmt.Fprintf(&b, "or pin it in a test:   tla.Replay(t, %q, model)\n", v.Replay)
	return b.String()
}
