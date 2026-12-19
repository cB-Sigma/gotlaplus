package tla

import "fmt"

// node is a schedule prefix waiting to be executed. Prefixes are stored as a
// tree so that the frontier costs one pointer per entry, not one slice.
type node struct {
	parent *node
	pick   int32
	key    choiceKey
	depth  int32
	fp     digest
}

func (n *node) prefix() []pick {
	out := make([]pick, n.depth)
	for m := n; m.parent != nil; m = m.parent {
		out[m.depth-1] = pick{idx: m.pick, key: &m.key}
	}
	return out
}

// guard turns a modelError panic from the scheduler into a returned error.
func guard(res *Result, f func()) {
	defer func() {
		if v := recover(); v != nil {
			me, ok := v.(*modelError)
			if !ok {
				panic(v)
			}
			res.Err = me
		}
	}()
	f()
}

// explore is a breadth-first search over schedules. Each queue entry is
// re-executed from the start of the model; a state whose fingerprint has been
// seen is not expanded again. Breadth-first order means the first violation
// found has the shortest possible schedule.
func (c *config) explore(model func()) *Result {
	checkMu.Lock()
	defer checkMu.Unlock()
	return c.supervise(func(res *Result) {
		seen := make(map[digest]struct{})
		queue := []*node{{}}
		var first *failure
		var firstPrefix []pick
		defer func() {
			if first != nil && res.Err == nil {
				res.Complete = false
				res.Violation = c.violation(model, firstPrefix, first)
			}
		}()
		for len(queue) > 0 {
			n := queue[0]
			queue[0] = nil
			queue = queue[1:]
			var parent *digest
			if n.parent != nil {
				parent = &n.parent.fp
			}
			prefix := n.prefix()
			out := c.exec(model, prefix, parent, false)
			res.Transitions++
			if int(n.depth) > res.Depth {
				res.Depth = int(n.depth)
			}
			fail := out.fail
			if fail == nil && out.blocked != nil && !c.ignoreDeadlock {
				fail = &failure{kind: Deadlock}
			}
			if fail != nil {
				if c.rec == nil {
					res.States++
					res.Violation = c.violation(model, prefix, fail)
					return
				}
				// Exporting: keep going so that every goroutine's behaviour is
				// recorded, but remember the first (shortest) violation.
				if first == nil {
					first, firstPrefix = fail, prefix
				}
				if out.fail != nil {
					res.States++
					continue // a failed execution is not a state to expand
				}
			}
			if _, dup := seen[out.fp]; dup {
				continue
			}
			seen[out.fp] = struct{}{}
			res.States++
			n.fp = out.fp
			if len(out.choices) == 0 {
				continue
			}
			if int(n.depth) >= c.maxDepth {
				res.Truncated = fmt.Sprintf("reached the depth bound of %d steps", c.maxDepth)
				continue
			}
			if res.States >= c.maxStates {
				res.Truncated = fmt.Sprintf("reached the bound of %d states", c.maxStates)
				return
			}
			for i, key := range out.choices {
				queue = append(queue, &node{parent: n, pick: int32(i), key: key, depth: n.depth + 1})
			}
		}
		res.Complete = res.Truncated == ""
	})
}

// violation re-executes the failing schedule with recording on to build the
// trace.
func (c *config) violation(model func(), prefix []pick, fail *failure) *Violation {
	out := c.exec(model, prefix, nil, true)
	v := &Violation{
		Kind:    fail.kind,
		Name:    fail.name,
		Message: fail.msg,
		Stack:   fail.stack,
		Trace:   out.steps,
		Replay:  formatToken(out.indices),
		Blocked: out.blocked,
	}
	// The search runs without capturing call sites; the recorded execution
	// has them.
	if out.fail != nil && out.fail.at[0] != 0 {
		v.Location = out.fail.at.location()
	}
	if out.fail != nil && out.fail.stack != "" {
		v.Stack = out.fail.stack
	}
	return v
}

// replay runs one schedule and reports the violation it ends in, if any.
func (c *config) replay(model func(), prefix []pick) *Result {
	checkMu.Lock()
	defer checkMu.Unlock()
	return c.supervise(func(res *Result) {
		res.Truncated = "replayed a single schedule"
		// Walk the schedule one step at a time so that a violation part-way
		// along it is reported where it happens.
		for d := 0; d <= len(prefix); d++ {
			out := c.exec(model, prefix[:d], nil, false)
			res.Transitions++
			res.States++
			res.Depth = d
			fail := out.fail
			if fail == nil && out.blocked != nil && !c.ignoreDeadlock {
				fail = &failure{kind: Deadlock}
			}
			if fail != nil {
				res.Violation = c.violation(model, prefix[:d], fail)
				return
			}
			if d < len(prefix) && int(prefix[d].idx) >= len(out.choices) {
				panic(modelErrorf("the replay token does not fit this model: step %d picks transition %d but only %d are enabled there. The model has changed since the token was recorded", d+1, prefix[d].idx, len(out.choices)))
			}
		}
	})
}
