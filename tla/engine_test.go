package tla_test

import (
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/cB-Sigma/gotlaplus/tla"
)

// want runs the model and requires a violation of the given kind whose
// headline contains substr.
func want(t *testing.T, kind tla.ViolationKind, substr string, model func(), opts ...tla.Option) *tla.Result {
	t.Helper()
	res := tla.Run(model, opts...)
	if res.Err != nil {
		t.Fatalf("model error: %v", res.Err)
	}
	if res.Violation == nil {
		t.Fatalf("want %v, but the check passed (%d states)", kind, res.States)
	}
	if res.Violation.Kind != kind || !strings.Contains(res.Violation.Headline(), substr) {
		t.Fatalf("want %v containing %q, got:\n%s", kind, substr, res.Violation.Format(res))
	}
	// Every counterexample must replay to the same violation.
	again := tla.RunReplay(res.Violation.Replay, model, opts...)
	if again.Violation == nil || again.Violation.Headline() != res.Violation.Headline() {
		t.Fatalf("replay of %s did not reproduce the violation: %+v", res.Violation.Replay, again)
	}
	if len(again.Violation.Trace) != len(res.Violation.Trace) {
		t.Fatalf("replay trace has %d steps, original %d", len(again.Violation.Trace), len(res.Violation.Trace))
	}
	return res
}

func pass(t *testing.T, model func(), opts ...tla.Option) *tla.Result {
	t.Helper()
	res := tla.Run(model, opts...)
	if !res.OK() {
		if res.Violation != nil {
			t.Fatalf("unexpected violation:\n%s", res.Violation.Format(res))
		}
		t.Fatalf("unexpected result: %+v", res)
	}
	return res
}

// Two goroutines taking k independent steps each have exactly (k+1)^2
// reachable states; without state hashing the search would visit one state
// per interleaving prefix.
func TestStateCountIndependentGoroutines(t *testing.T) {
	for _, k := range []int{1, 2, 3, 5} {
		res := pass(t, func() {
			for g := 0; g < 2; g++ {
				tla.Go(func() {
					for i := 0; i < k; i++ {
						tla.Yield("step")
					}
				})
			}
		})
		if got, want := res.States, (k+1)*(k+1); got != want {
			t.Errorf("k=%d: %d states, want %d", k, got, want)
		}
	}
}

func TestInvariantShortestTrace(t *testing.T) {
	res := want(t, tla.InvariantViolated, "x stays below 3", func() {
		x := tla.NewVar("x", 0)
		tla.Invariant("x stays below 3", func() bool { return x.Load() < 3 })
		for g := 0; g < 2; g++ {
			tla.Go(func() {
				for i := 0; i < 5; i++ {
					x.Update(func(v int) int { return v + 1 })
				}
			})
		}
	})
	if steps := len(res.Violation.Trace) - 1; steps != 3 {
		t.Errorf("counterexample has %d steps, want the shortest, 3", steps)
	}
}

func TestInvariantInInitialState(t *testing.T) {
	res := want(t, tla.InvariantViolated, "positive", func() {
		x := tla.NewVar("x", 0)
		tla.Invariant("positive", func() bool { return x.Load() > 0 })
	})
	if len(res.Violation.Trace) != 1 {
		t.Errorf("trace has %d entries, want only the initial state", len(res.Violation.Trace))
	}
}

func TestUnbufferedRendezvous(t *testing.T) {
	res := pass(t, func() {
		ch := tla.NewChan[int]("ch", 0)
		got := tla.NewVar("got", 0)
		tla.Go(func() { ch.Send(7) })
		v, ok := ch.Recv()
		tla.Assert(ok && v == 7, "received %d, %v", v, ok)
		got.Store(v)
	})
	// initial, after the rendezvous, after the store
	if res.States != 3 {
		t.Errorf("%d states, want 3", res.States)
	}
}

func TestUnbufferedSendBlocksWithoutReceiver(t *testing.T) {
	res := want(t, tla.Deadlock, "deadlock", func() {
		ch := tla.NewChan[int]("ch", 0)
		ch.Send(1)
	})
	if len(res.Violation.Blocked) != 1 || !strings.Contains(res.Violation.Blocked[0], "send to ch") || !strings.Contains(res.Violation.Blocked[0], "engine_test.go") {
		t.Errorf("blocked = %q", res.Violation.Blocked)
	}
}

func TestBufferedChannelOrderAndCapacity(t *testing.T) {
	pass(t, func() {
		ch := tla.NewChan[int]("ch", 2)
		tla.Invariant("never over capacity", func() bool { return ch.Len() <= 2 })
		tla.Go(func() {
			for i := 1; i <= 4; i++ {
				ch.Send(i)
			}
			ch.Close()
		})
		next := 1
		for v := range ch.All() {
			tla.Assert(v == next, "got %d, want %d", v, next)
			next++
		}
		tla.Assert(next == 5, "received %d values", next-1)
		_, ok := ch.Recv()
		tla.Assert(!ok, "receive from a closed, drained channel reported ok")
	})
}

func TestSendOnClosedChannel(t *testing.T) {
	want(t, tla.Panic, "send on closed channel jobs", func() {
		ch := tla.NewChan[int]("jobs", 1)
		tla.Go(func() { ch.Close() })
		ch.Send(1)
	})
}

func TestCloseTwice(t *testing.T) {
	want(t, tla.Panic, "close of closed channel", func() {
		ch := tla.NewChan[int]("ch", 0)
		ch.Close()
		ch.Close()
	})
}

func TestCloseWakesReceivers(t *testing.T) {
	pass(t, func() {
		ch := tla.NewChan[int]("ch", 0)
		var wg tla.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Go(func() {
				_, ok := ch.Recv()
				tla.Assert(!ok, "got a value from a channel nobody sends on")
			})
		}
		ch.Close()
		wg.Wait()
	})
}

func TestSelectExploresEveryReadyCase(t *testing.T) {
	seen := map[string]bool{}
	pass(t, func() {
		a := tla.NewChan[string]("a", 1)
		b := tla.NewChan[string]("b", 1)
		a.Send("a")
		b.Send("b")
		tla.Select(
			a.OnRecv(func(v string, ok bool) { seen[v] = true }),
			b.OnRecv(func(v string, ok bool) { seen[v] = true }),
		)
	})
	if !seen["a"] || !seen["b"] {
		t.Errorf("select explored %v, want both cases", seen)
	}
}

func TestSelectDefault(t *testing.T) {
	// With nothing ready, default must run; with a buffered value ready, it
	// must not.
	pass(t, func() {
		ch := tla.NewChan[int]("ch", 1)
		i := tla.Select(ch.OnRecv(nil), tla.Default(nil))
		tla.Assert(i == 1, "empty channel: select took case %d", i)
		ch.Send(1)
		i = tla.Select(ch.OnRecv(nil), tla.Default(nil))
		tla.Assert(i == 0, "ready channel: select took case %d", i)
	})
}

func TestSelectSendAndRendezvous(t *testing.T) {
	pass(t, func() {
		ch := tla.NewChan[int]("ch", 0)
		quit := tla.NewChan[struct{}]("quit", 0)
		sum := tla.NewVar("sum", 0)
		var wg tla.WaitGroup
		wg.Go(func() {
			for {
				stop := false
				tla.Select(
					ch.OnRecv(func(v int, ok bool) { sum.Update(func(s int) int { return s + v }) }),
					quit.OnRecv(func(struct{}, bool) { stop = true }),
				)
				if stop {
					return
				}
			}
		})
		for i := 1; i <= 3; i++ {
			tla.Select(ch.OnSend(i, nil))
		}
		quit.Send(struct{}{})
		wg.Wait()
		tla.Assert(sum.Load() == 6, "sum is %d", sum.Load())
	})
}

func TestLockOrderDeadlock(t *testing.T) {
	res := want(t, tla.Deadlock, "deadlock", func() {
		a, b := tla.NewMutex("a"), tla.NewMutex("b")
		var wg tla.WaitGroup
		wg.Go(func() { a.Lock(); b.Lock(); b.Unlock(); a.Unlock() })
		wg.Go(func() { b.Lock(); a.Lock(); a.Unlock(); b.Unlock() })
		wg.Wait()
	})
	// Add, Add, lock a, lock b: nothing shorter deadlocks.
	if steps := len(res.Violation.Trace) - 1; steps != 4 {
		t.Errorf("deadlock found after %d steps, want 4:\n%s", steps, res.Violation.Format(res))
	}
	if len(res.Violation.Blocked) != 3 {
		t.Errorf("blocked = %q, want three goroutines", res.Violation.Blocked)
	}
}

func TestUnlockOfUnlockedMutex(t *testing.T) {
	want(t, tla.Panic, "unlock of unlocked mutex", func() {
		var mu tla.Mutex
		mu.Unlock()
	})
}

func TestTryLock(t *testing.T) {
	pass(t, func() {
		var mu tla.Mutex
		tla.Assert(mu.TryLock(), "TryLock on a free mutex failed")
		tla.Assert(!mu.TryLock(), "TryLock on a held mutex succeeded")
		mu.Unlock()
	})
}

func TestMutualExclusion(t *testing.T) {
	model := func(broken bool) func() {
		return func() {
			var mu tla.Mutex
			inside := tla.NewVar("inside", 0)
			tla.Invariant("one goroutine in the critical section", func() bool { return inside.Load() <= 1 })
			for g := 0; g < 3; g++ {
				tla.Go(func() {
					if !broken {
						mu.Lock()
						defer mu.Unlock()
					}
					inside.Update(func(n int) int { return n + 1 })
					inside.Update(func(n int) int { return n - 1 })
				})
			}
		}
	}
	pass(t, model(false))
	want(t, tla.InvariantViolated, "critical section", model(true))
}

// A goroutine that read-locks twice deadlocks if a writer arrives in between,
// because a waiting writer blocks new readers. sync.RWMutex documents this.
func TestRWMutexRecursiveReadLockDeadlock(t *testing.T) {
	want(t, tla.Deadlock, "deadlock", func() {
		rw := tla.NewRWMutex("rw")
		var wg tla.WaitGroup
		wg.Go(func() {
			rw.RLock()
			rw.RLock()
			rw.RUnlock()
			rw.RUnlock()
		})
		wg.Go(func() {
			rw.Lock()
			rw.Unlock()
		})
		wg.Wait()
	})
}

func TestRWMutexExclusion(t *testing.T) {
	pass(t, func() {
		rw := tla.NewRWMutex("rw")
		readers := tla.NewVar("readers", 0)
		writers := tla.NewVar("writers", 0)
		tla.Invariant("writer excludes everyone", func() bool {
			return writers.Load() == 0 || (writers.Load() == 1 && readers.Load() == 0)
		})
		add := func(d int) func(int) int { return func(n int) int { return n + d } }
		for g := 0; g < 2; g++ {
			tla.Go(func() {
				rw.RLock()
				readers.Update(add(1))
				readers.Update(add(-1))
				rw.RUnlock()
			})
		}
		tla.Go(func() {
			rw.Lock()
			writers.Update(add(1))
			writers.Update(add(-1))
			rw.Unlock()
		})
	})
}

func TestWaitGroupNegativeCounter(t *testing.T) {
	want(t, tla.Panic, "negative WaitGroup counter", func() {
		var wg tla.WaitGroup
		wg.Done()
	})
}

func TestOnceRunsOnce(t *testing.T) {
	pass(t, func() {
		once := tla.NewOnce("init")
		calls := tla.NewVar("calls", 0)
		ready := tla.NewVar("ready", false)
		var wg tla.WaitGroup
		for g := 0; g < 3; g++ {
			wg.Go(func() {
				once.Do(func() {
					calls.Update(func(n int) int { return n + 1 })
					ready.Store(true)
				})
				tla.Assert(ready.Load(), "Do returned before the function finished")
			})
		}
		wg.Wait()
		tla.Assert(calls.Load() == 1, "function ran %d times", calls.Load())
	})
}

func TestChooseExploresEveryOption(t *testing.T) {
	seen := map[int]bool{}
	pass(t, func() {
		seen[tla.Choose(1, 2, 3)] = true
	})
	if len(seen) != 3 {
		t.Errorf("Choose explored %v", seen)
	}
	want(t, tla.AssertionFailed, "picked 3", func() {
		v := tla.Choose(1, 2, 3)
		tla.Assert(v != 3, "picked %d", v)
	})
}

func TestCompareAndSwap(t *testing.T) {
	pass(t, func() {
		x := tla.NewVar("x", 0)
		var wg tla.WaitGroup
		for g := 0; g < 3; g++ {
			wg.Go(func() {
				for {
					old := x.Load()
					if x.CompareAndSwap(old, old+1) {
						return
					}
				}
			})
		}
		wg.Wait()
		tla.Assert(x.Load() == 3, "x is %d", x.Load())
	})
}

func TestVarHasValueSemantics(t *testing.T) {
	pass(t, func() {
		list := tla.NewVar("list", []int{1, 2, 3})
		got := list.Load()
		got[0] = 99 // must not reach the model's state
		tla.Assert(list.Load()[0] == 1, "mutating a loaded slice changed the variable")
		mine := []int{4}
		list.Store(mine)
		mine[0] = 5
		tla.Assert(list.Load()[0] == 4, "mutating a stored slice changed the variable")
	})
}

func TestStructAndMapState(t *testing.T) {
	type account struct {
		Owner   string
		Balance int
	}
	pass(t, func() {
		bank := tla.NewVar("bank", map[string]account{"a": {"alice", 5}, "b": {"bob", 5}})
		tla.Invariant("money is conserved", func() bool {
			total := 0
			for _, acct := range bank.Load() {
				total += acct.Balance
			}
			return total == 10
		})
		for g := 0; g < 2; g++ {
			tla.Go(func() {
				bank.Update(func(m map[string]account) map[string]account {
					a, b := m["a"], m["b"]
					a.Balance--
					b.Balance++
					m["a"], m["b"] = a, b
					return m
				})
			})
		}
	})
}

func TestDeferredOperationsRunNormally(t *testing.T) {
	pass(t, func() {
		var mu tla.Mutex
		n := tla.NewVar("n", 0)
		var wg tla.WaitGroup
		for g := 0; g < 2; g++ {
			wg.Go(func() {
				mu.Lock()
				defer mu.Unlock()
				n.Store(n.Load() + 1)
			})
		}
		wg.Wait()
		tla.Assert(n.Load() == 2, "n is %d", n.Load())
	})
}

func TestUserPanicIsAViolation(t *testing.T) {
	res := want(t, tla.Panic, "index out of range", func() {
		xs := []int{1}
		i := tla.Choose(0, 1)
		_ = xs[i]
	})
	if !strings.Contains(res.Violation.Stack, "engine_test.go") {
		t.Errorf("panic stack does not point at the model:\n%s", res.Violation.Stack)
	}
	if strings.Contains(res.Violation.Stack, "sched.go") || strings.Contains(res.Violation.Stack, "runtime.") {
		t.Errorf("panic stack shows the checker's own frames:\n%s", res.Violation.Stack)
	}
}

func TestIgnoreDeadlock(t *testing.T) {
	model := func() {
		ch := tla.NewChan[int]("requests", 0)
		tla.Go(func() {
			for range ch.All() {
			}
		})
		ch.Send(1)
	}
	res := want(t, tla.Deadlock, "goroutine leak: main returned, but 1 goroutine can never finish", model)
	// The receive is inside ch.All; the report must point at the model's loop.
	if res != nil && res.Violation != nil && !strings.Contains(res.Violation.Blocked[0], "engine_test.go") {
		t.Errorf("blocked goroutine is not located in the model: %q", res.Violation.Blocked[0])
	}
	pass(t, model, tla.IgnoreDeadlock())
}

func TestBoundsAreReportedNotHidden(t *testing.T) {
	forever := func() {
		x := tla.NewVar("x", 0)
		for {
			x.Update(func(v int) int { return v + 1 })
		}
	}
	res := tla.Run(forever, tla.MaxDepth(20))
	if res.Complete || res.Violation != nil || !strings.Contains(res.Truncated, "depth bound of 20") {
		t.Errorf("depth bound: %+v", res)
	}
	res = tla.Run(forever, tla.MaxStates(50))
	if res.Complete || res.Violation != nil || !strings.Contains(res.Truncated, "bound of 50 states") {
		t.Errorf("state bound: %+v", res)
	}
	var tb fakeTB
	tla.Check(&tb, forever, tla.MaxDepth(5))
	if len(tb.errors) != 1 || !strings.Contains(tb.errors[0], "search incomplete") {
		t.Errorf("Check on a truncated search reported %q", tb.errors)
	}
}

type fakeTB struct{ errors []string }

func (f *fakeTB) Helper()             {}
func (f *fakeTB) Logf(string, ...any) {}
func (f *fakeTB) Errorf(format string, args ...any) {
	f.errors = append(f.errors, fmt.Sprintf(format, args...))
}

func TestCheckReportsTraceAndReplayToken(t *testing.T) {
	var tb fakeTB
	res := tla.Check(&tb, counter(2, false))
	if len(tb.errors) != 1 {
		t.Fatalf("Check reported %d errors", len(tb.errors))
	}
	out := tb.errors[0]
	for _, s := range []string{"assertion failed: lost update", "shortest schedule", "load count = 0", "store count = 1", "basic_test.go:", "GOTLA_REPLAY=" + res.Violation.Replay} {
		if !strings.Contains(out, s) {
			t.Errorf("report is missing %q:\n%s", s, out)
		}
	}

	var pinned fakeTB
	tla.Replay(&pinned, res.Violation.Replay, counter(2, false))
	if len(pinned.errors) != 1 || !strings.Contains(pinned.errors[0], "lost update") {
		t.Errorf("Replay of the token reported %q", pinned.errors)
	}
	// The same schedule on the fixed model is fine or no longer fits; either
	// way it must not report the old violation.
	var fixed fakeTB
	tla.Replay(&fixed, res.Violation.Replay, counter(2, true))
	for _, e := range fixed.errors {
		if strings.Contains(e, "lost update") {
			t.Errorf("fixed model still reports the violation: %s", e)
		}
	}
}

func TestReplayEnvironmentVariable(t *testing.T) {
	res := tla.Run(counter(2, false))
	t.Setenv("GOTLA_REPLAY", res.Violation.Replay)
	var tb fakeTB
	got := tla.Check(&tb, counter(2, false))
	if got.Transitions > len(res.Violation.Trace) || len(tb.errors) != 1 {
		t.Errorf("GOTLA_REPLAY ran %d executions and reported %d errors", got.Transitions, len(tb.errors))
	}
}

func TestBadReplayToken(t *testing.T) {
	for _, token := range []string{"nonsense", "v1:1.x", "v1:99"} {
		if res := tla.RunReplay(token, counter(1, true)); res.Err == nil {
			t.Errorf("token %q: no error", token)
		}
	}
}

// --- models the checker must refuse rather than check wrongly ---

func TestNondeterministicModelIsRejected(t *testing.T) {
	calls := 0
	res := tla.Run(func() {
		calls++
		x := tla.NewVar("x", 0)
		x.Store(calls) // differs between executions of the same schedule
		x.Store(0)
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "not deterministic") {
		t.Errorf("want a nondeterminism error, got %+v", res)
	}
}

func TestGoStatementIsRejected(t *testing.T) {
	res := tla.Run(func() {
		x := tla.NewVar("x", 0)
		done := make(chan struct{})
		go func() { // a real goroutine: the scheduler cannot control it
			defer close(done)
			x.Store(1)
		}()
		time.Sleep(20 * time.Millisecond)
		x.Store(2)
	}, tla.Watchdog(2*time.Second))
	if res.Err == nil || !strings.Contains(res.Err.Error(), "not the go statement") {
		t.Errorf("want an error about the go statement, got %+v", res)
	}
}

// A goroutine blocked on a real channel cannot be recovered, and the checker
// refuses to run further checks in that process, so this runs in a child.
func TestBlockingOnRealChannelIsReported(t *testing.T) {
	if os.Getenv("GOTLA_TEST_CHILD") == "1" {
		block := make(chan struct{})
		res := tla.Run(func() {
			x := tla.NewVar("x", 0)
			x.Store(1)
			<-block // a real channel: the goroutine never reaches a tla operation
		}, tla.Watchdog(200*time.Millisecond))
		fmt.Println("FIRST:", res.Err)
		fmt.Println("SECOND:", tla.Run(func() {}).Err)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestBlockingOnRealChannelIsReported$")
	cmd.Env = append(os.Environ(), "GOTLA_TEST_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
	for _, s := range []string{"FIRST: goroutine main did not reach a tla operation within 200ms", "engine_test.go", "SECOND: an earlier check in this process abandoned goroutines"} {
		if !strings.Contains(string(out), s) {
			t.Errorf("child output is missing %q:\n%s", s, out)
		}
	}
}

func TestUnfingerprintableValueIsRejected(t *testing.T) {
	res := tla.Run(func() {
		f := tla.NewVar("callback", func() {})
		f.Store(func() {})
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "cannot fingerprint") {
		t.Errorf("want a fingerprint error, got %+v", res)
	}
}

func TestSchedulingInsideInvariantIsRejected(t *testing.T) {
	res := tla.Run(func() {
		x := tla.NewVar("x", 0)
		tla.Invariant("bad", func() bool { x.Store(1); return true })
		x.Store(2)
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "cannot be used inside an invariant") {
		t.Errorf("want an invariant misuse error, got %+v", res)
	}
}

func TestOperationOutsideModelPanics(t *testing.T) {
	defer func() {
		if v := recover(); v == nil || !strings.Contains(fmt.Sprint(v), "outside a model") {
			t.Errorf("recovered %v", v)
		}
	}()
	tla.NewVar("x", 0).Load()
}

func TestChecksCanFollowOneAnother(t *testing.T) {
	// Objects created outside any model are rebound to each execution.
	shared := tla.NewVar("shared", 10)
	for i := 0; i < 3; i++ {
		pass(t, func() {
			tla.Assert(shared.Load() == 10, "state leaked between executions: %d", shared.Load())
			shared.Store(11)
		})
	}
}

func TestCondSignalWakesExactlyOneWaiter(t *testing.T) {
	// Two waiters, one Signal: one of them is left waiting, and the checker
	// must explore both choices of who is woken.
	woken := map[string]bool{}
	res := tla.Run(func() {
		mu := tla.NewMutex("mu")
		cond := tla.NewCond("cond", mu)
		ready := tla.NewVar("ready", 0)
		for _, name := range []string{"a", "b"} {
			tla.GoNamed(name, func() {
				mu.Lock()
				ready.Update(func(n int) int { return n + 1 })
				cond.Wait()
				woken[name] = true
				mu.Unlock()
			})
		}
		for {
			mu.Lock()
			n := ready.Load()
			mu.Unlock()
			if n == 2 {
				break
			}
		}
		// Both have joined the waiters: each did so before releasing mu.
		mu.Lock()
		cond.Signal()
		mu.Unlock()
	}, tla.IgnoreDeadlock(), tla.MaxDepth(40))
	if res.Err != nil || res.Violation != nil {
		t.Fatalf("unexpected result: %+v", res)
	}
	if !woken["a"] || !woken["b"] {
		t.Errorf("Signal only ever woke %v", woken)
	}
}

func TestCondBroadcast(t *testing.T) {
	pass(t, func() {
		mu := tla.NewMutex("mu")
		cond := tla.NewCond("cond", mu)
		open := tla.NewVar("open", false)
		var wg tla.WaitGroup
		for g := 0; g < 2; g++ {
			wg.Go(func() {
				mu.Lock()
				for !open.Load() {
					cond.Wait()
				}
				mu.Unlock()
			})
		}
		mu.Lock()
		open.Store(true)
		cond.Broadcast()
		mu.Unlock()
		wg.Wait()
	})
}

// A goroutine hands its result to main through a captured plain variable.
// That is ordinary Go, but the checker cannot see the variable, so states
// that differ only in it would be merged. It must be reported, not explored
// wrongly.
func TestPlainSharedVariableIsReported(t *testing.T) {
	res := tla.Run(func() {
		flag := tla.NewVar("flag", 0)
		out := tla.NewVar("out", 0)
		var wg tla.WaitGroup
		seen := 0 // plain, written by the goroutine, read by main
		wg.Go(func() { seen = flag.Load() })
		flag.Store(1)
		wg.Wait()
		out.Store(seen)
	})
	if res.Err == nil || !strings.Contains(res.Err.Error(), "cannot see") {
		t.Fatalf("expected a hidden-state error, got %+v", res)
	}
	if !strings.Contains(res.Err.Error(), "store out") {
		t.Errorf("error does not name the diverging operation: %v", res.Err)
	}
}

func TestMapOrderDependenceIsReported(t *testing.T) {
	// Run a few times: map order is random, so one run can get lucky.
	for i := 0; i < 20; i++ {
		res := tla.Run(func() {
			m := map[int]bool{1: true, 2: true, 3: true, 4: true, 5: true, 6: true, 7: true, 8: true}
			a, b := tla.NewVar("a", 0), tla.NewVar("b", 0)
			tla.Go(func() { a.Store(1) })
			tla.Go(func() { a.Store(2) })
			for k := range m {
				b.Store(k)
				break
			}
		})
		if res.Err != nil {
			if !strings.Contains(res.Err.Error(), "map iteration order") {
				t.Fatalf("unexpected error: %v", res.Err)
			}
			return
		}
	}
	t.Fatal("dependence on map order was never reported")
}

// Automatic names depend on creation order; behaviour must not.
func TestUnnamedObjectsCreatedInScheduleOrder(t *testing.T) {
	res := tla.Check(t, func() {
		var wg tla.WaitGroup
		for i := 0; i < 2; i++ {
			wg.Go(func() {
				var mu tla.Mutex
				tla.Yield("before")
				mu.Lock()
				mu.Unlock()
			})
		}
		wg.Wait()
	})
	if !res.Complete {
		t.Fatalf("incomplete: %+v", res)
	}
}

// The go statement may sit behind many steps, where only late executions of
// the search reach it. It must be caught there too.
func TestGoStatementDeepInTheModelIsRejected(t *testing.T) {
	res := tla.Run(func() {
		x := tla.NewVar("x", 0)
		var wg tla.WaitGroup
		wg.Go(func() { x.Update(func(v int) int { return v + 1 }) })
		wg.Go(func() { x.Update(func(v int) int { return v + 1 }) })
		for i := 0; i < 6; i++ {
			tla.Yield("warm up")
		}
		wg.Wait()
		go func() { x.Store(100) }()
		time.Sleep(20 * time.Millisecond)
		x.Store(2)
	}, tla.Watchdog(2*time.Second))
	if res.Err == nil || !strings.Contains(res.Err.Error(), "tla.Go (or WaitGroup.Go), not the go statement") {
		t.Fatalf("want an error about the go statement, got %+v", res)
	}
	if !strings.Contains(res.Err.Error(), "engine_test.go") {
		t.Errorf("error does not say where: %v", res.Err)
	}
	if res.Transitions < 20 {
		t.Errorf("the go statement was meant to be reached late, but the search stopped after %d executions", res.Transitions)
	}
}

// If the model then waits for that goroutine on a real channel, the scheduler
// is stuck; the report must still name the go statement, and promptly.
func TestGoStatementThatBlocksTheModelIsReportedQuickly(t *testing.T) {
	if os.Getenv("GOTLA_TEST_CHILD") == "1" {
		start := time.Now()
		res := tla.Run(func() {
			x := tla.NewVar("x", 0)
			done := make(chan bool)
			go func() { x.Store(1); done <- true }()
			<-done
		})
		fmt.Println("ERR:", res.Err)
		fmt.Println("QUICK:", time.Since(start) < 5*time.Second)
		return
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestGoStatementThatBlocksTheModelIsReportedQuickly$")
	cmd.Env = append(os.Environ(), "GOTLA_TEST_CHILD=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("child failed: %v\n%s", err, out)
	}
	for _, s := range []string{"ERR: Var.Store at engine_test.go", "not the go statement", "QUICK: true"} {
		if !strings.Contains(string(out), s) {
			t.Errorf("child output is missing %q:\n%s", s, out)
		}
	}
}

func TestCondOnTheReadSideOfAnRWMutex(t *testing.T) {
	pass(t, func() {
		rw := tla.NewRWMutex("rw")
		ready := tla.NewVar("ready", false)
		cond := tla.NewCond("changed", rw.RLocker())
		tla.Go(func() {
			rw.Lock()
			ready.Store(true)
			rw.Unlock()
			cond.Broadcast()
		})
		rw.RLock()
		for !ready.Load() {
			cond.Wait()
		}
		rw.RUnlock()
	})
}

// A goroutine started with the go statement that never calls into the package
// is still concurrency the checker cannot see.
func TestGoStatementThatNeverCallsInIsRejected(t *testing.T) {
	stop := make(chan struct{})
	defer close(stop)
	res := tla.Run(func() {
		x := tla.NewVar("x", 0)
		go func() { <-stop }()
		x.Store(1)
	}, tla.Watchdog(2*time.Second))
	if res.Err == nil || !strings.Contains(res.Err.Error(), "started a goroutine with the go statement at engine_test.go:") {
		t.Fatalf("want an error about the go statement, got %+v", res)
	}
}

// One that calls in only after the check is over must not take the process
// down with a second, misleading error.
func TestGoStatementThatCallsInAfterTheCheck(t *testing.T) {
	late := make(chan struct{})
	done := make(chan struct{})
	res := tla.Run(func() {
		x := tla.NewVar("x", 0)
		go func() {
			<-late
			defer close(done)
			x.Store(100)
		}()
		x.Store(1)
	}, tla.Watchdog(2*time.Second))
	if res.Err == nil || !strings.Contains(res.Err.Error(), "not the go statement") {
		t.Fatalf("want an error about the go statement, got %+v", res)
	}
	close(late)
	select {
	case <-done:
		t.Fatal("the stray goroutine ran its Store after the check")
	case <-time.After(100 * time.Millisecond):
	}
}
