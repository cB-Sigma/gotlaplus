package conformance

import "github.com/cB-Sigma/gotlaplus/tla"

func unbuffered() {
	ch := tla.NewChan[int]("ch", 0)
	var wg tla.WaitGroup
	for i := 1; i <= 2; i++ {
		wg.Go(func() { ch.Send(i) })
	}
	a, _ := ch.Recv()
	b, _ := ch.Recv()
	wg.Wait()
	tla.Assert(a+b == 3, "received %d and %d", a, b)
}

func bufferedCloseRange() {
	ch := tla.NewChan[int]("ch", 2)
	tla.Invariant("within capacity", func() bool { return ch.Len() <= 2 })
	tla.Go(func() {
		for i := 1; i <= 3; i++ {
			ch.Send(i)
		}
		ch.Close()
	})
	sum := 0
	for v := range ch.All() {
		sum += v
	}
	tla.Assert(sum == 6, "sum is %d", sum)
}

func sendOnClosed() {
	ch := tla.NewChan[int]("ch", 1)
	tla.Go(func() { ch.Close() })
	ch.Send(1)
}

func closeTwice() {
	ch := tla.NewChan[int]("ch", 0)
	tla.Go(func() { ch.Close() })
	tla.Go(func() { ch.Close() })
}

func selectBothReady() {
	a := tla.NewChan[int]("a", 1)
	b := tla.NewChan[int]("b", 1)
	got := tla.NewVar("got", 0)
	a.Send(1)
	b.Send(2)
	tla.Select(
		a.OnRecv(func(v int, _ bool) { got.Store(v) }),
		b.OnRecv(func(v int, _ bool) { got.Store(v) }),
	)
}

func selectDefault() {
	ch := tla.NewChan[int]("ch", 0)
	hits := tla.NewVar("hits", 0)
	tla.Go(func() { ch.Send(1) })
	for i := 0; i < 2; i++ {
		tla.Select(
			ch.OnRecv(func(int, bool) { hits.Update(func(n int) int { return n + 1 }) }),
			tla.Default(nil),
		)
	}
}

func selectLoopQuit() {
	ch := tla.NewChan[int]("ch", 0)
	quit := tla.NewChan[struct{}]("quit", 0)
	sum := tla.NewVar("sum", 0)
	var wg tla.WaitGroup
	wg.Go(func() {
		for {
			stop := false
			tla.Select(
				ch.OnRecv(func(v int, _ bool) { sum.Update(func(s int) int { return s + v }) }),
				quit.OnRecv(func(struct{}, bool) { stop = true }),
			)
			if stop {
				return
			}
		}
	})
	for i := 1; i <= 2; i++ {
		ch.Send(i)
	}
	quit.Send(struct{}{})
	wg.Wait()
	tla.Assert(sum.Load() == 3, "sum is %d", sum.Load())
}

func selectSendDefault() {
	ch := tla.NewChan[int]("ch", 1)
	dropped := tla.NewVar("dropped", 0)
	var wg tla.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			tla.Select(
				ch.OnSend(i, nil),
				tla.Default(func() { dropped.Update(func(n int) int { return n + 1 }) }),
			)
		})
	}
	wg.Wait()
	tla.Assert(dropped.Load() == 1, "dropped %d", dropped.Load())
}

func tryLock() {
	mu := tla.NewMutex("mu")
	wins := tla.NewVar("wins", 0)
	var wg tla.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Go(func() {
			if mu.TryLock() {
				wins.Update(func(n int) int { return n + 1 })
			}
		})
	}
	wg.Wait()
	tla.Assert(wins.Load() == 1, "wins is %d", wins.Load())
}

func unlockUnlocked() {
	mu := tla.NewMutex("mu")
	tla.Go(func() { mu.Lock() })
	mu.Unlock()
}

func rwExclusion() {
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
}

func rwRecursiveRLock() {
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
}

func wgNegative() {
	wg := tla.NewWaitGroup("wg")
	wg.Add(1)
	tla.Go(func() { wg.Done() })
	tla.Go(func() { wg.Done() })
}

func once() {
	o := tla.NewOnce("init")
	calls := tla.NewVar("calls", 0)
	var wg tla.WaitGroup
	for g := 0; g < 3; g++ {
		wg.Go(func() {
			o.Do(func() { calls.Update(func(n int) int { return n + 1 }) })
		})
	}
	wg.Wait()
	tla.Assert(calls.Load() == 1, "ran %d times", calls.Load())
}

func condBroadcast() {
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
}

func cas() {
	x := tla.NewVar("x", 0)
	var wg tla.WaitGroup
	for g := 0; g < 2; g++ {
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
	tla.Assert(x.Load() == 2, "x is %d", x.Load())
}

func choose() {
	x := tla.NewVar("x", "")
	tla.Go(func() { x.Store(tla.Choose("a", "b", "c")) })
	tla.Go(func() {
		if tla.Choose(true, false) {
			x.Store("d")
		}
	})
}

func invariant() {
	x := tla.NewVar("x", 0)
	tla.Invariant("x stays below 3", func() bool { return x.Load() < 3 })
	for g := 0; g < 2; g++ {
		tla.Go(func() {
			for i := 0; i < 3; i++ {
				x.Update(func(v int) int { return v + 1 })
			}
		})
	}
}

func invariantInitial() {
	x := tla.NewVar("x", 0)
	tla.Invariant("positive", func() bool { return x.Load() > 0 })
	x.Store(1)
}

func structState() {
	type account struct {
		Owner   string
		Balance int
	}
	bank := tla.NewVar("bank", map[string]account{"a": {"alice", 5}, "b": {"bob", 5}})
	log := tla.NewVar("log", []string{})
	tla.Invariant("money is conserved", func() bool {
		total := 0
		for _, acct := range bank.Load() {
			total += acct.Balance
		}
		return total == 10
	})
	for g, who := range []string{"x", "y"} {
		tla.Go(func() {
			bank.Update(func(m map[string]account) map[string]account {
				a, b := m["a"], m["b"]
				a.Balance -= g + 1
				b.Balance += g + 1
				m["a"], m["b"] = a, b
				return m
			})
			log.Store(append(log.Load(), who))
		})
	}
}

func serverLoop() {
	requests := tla.NewChan[int]("requests", 0)
	handled := tla.NewVar("handled", 0)
	tla.Go(func() {
		for range requests.All() {
			handled.Update(func(n int) int { return n + 1 })
		}
	})
	requests.Send(1)
	requests.Send(2)
}

func nested() {
	x := tla.NewVar("x", 0)
	var wg tla.WaitGroup
	wg.Go(func() {
		x.Store(1)
		wg.Go(func() {
			x.Store(2)
			wg.Go(func() { x.Store(3) })
		})
	})
	wg.Go(func() { x.Store(4) })
	wg.Wait()
}

// A variable created part-way through, with an initial value that depends on
// the schedule.
func lateVar() {
	x := tla.NewVar("x", 0)
	var wg tla.WaitGroup
	wg.Go(func() { x.Store(1) })
	wg.Go(func() {
		seen := x.Load()
		y := tla.NewVar("y", seen*10)
		y.Store(y.Load() + 1)
	})
	wg.Wait()
}

func panicInChild() {
	x := tla.NewVar("x", 0)
	tla.Go(func() { x.Store(1) })
	tla.Go(func() {
		v := x.Load()
		tla.Go(func() {
			if v == 1 {
				panic("child saw 1")
			}
			x.Store(2)
		})
	})
}
