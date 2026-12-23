// etcd7492 reproduces a deadlock that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/pull/7492
//
// Assigning a simple token took the token store's mutex and, still holding
// it, sent the token to the TTL keeper over a channel with room for one. The
// keeper's loop, on a tick, deleted expired tokens through a callback that
// takes the same mutex. Once the keeper was waiting for the mutex it could no
// longer drain the channel, so an assignment that found the channel full
// blocked with the mutex held.
// The fix drops the channel: the keeper's token map gets its own mutex,
// always taken before the store's.
//
// want: ok
package main

import (
	"sync"
	"time"
)

type simpleTokenTTLKeeper struct {
	mu              sync.Mutex
	tokens          map[string]bool
	stopCh          chan chan struct{}
	deleteTokenFunc func(string)
}

func newSimpleTokenTTLKeeper(deletefunc func(string)) *simpleTokenTTLKeeper {
	stk := &simpleTokenTTLKeeper{
		tokens:          make(map[string]bool),
		stopCh:          make(chan chan struct{}),
		deleteTokenFunc: deletefunc,
	}
	go stk.run()
	return stk
}

func (tm *simpleTokenTTLKeeper) stop() {
	waitCh := make(chan struct{})
	tm.stopCh <- waitCh
	<-waitCh
}

func (tm *simpleTokenTTLKeeper) addSimpleToken(token string) {
	tm.tokens[token] = true
}

func (tm *simpleTokenTTLKeeper) run() {
	for {
		select {
		case <-time.After(time.Millisecond):
			// Every token the keeper knows of has expired by now.
			tm.mu.Lock()
			for t := range tm.tokens {
				tm.deleteTokenFunc(t)
				delete(tm.tokens, t)
			}
			tm.mu.Unlock()
		case waitCh := <-tm.stopCh:
			waitCh <- struct{}{}
			return
		}
	}
}

type tokenSimple struct {
	simpleTokenKeeper *simpleTokenTTLKeeper
	simpleTokensMu    sync.RWMutex
	simpleTokens      map[string]string // token -> username
}

func (t *tokenSimple) assignSimpleTokenToUser(username, token string) {
	t.simpleTokenKeeper.mu.Lock()
	t.simpleTokensMu.Lock()
	t.simpleTokens[token] = username
	t.simpleTokenKeeper.addSimpleToken(token)
	t.simpleTokensMu.Unlock()
	t.simpleTokenKeeper.mu.Unlock()
}

func (t *tokenSimple) enable() {
	delf := func(tk string) {
		t.simpleTokensMu.Lock()
		delete(t.simpleTokens, tk)
		t.simpleTokensMu.Unlock()
	}
	t.simpleTokenKeeper = newSimpleTokenTTLKeeper(delf)
}

func (t *tokenSimple) disable() {
	t.simpleTokenKeeper.stop()
}

func main() {
	t := &tokenSimple{simpleTokens: make(map[string]string)}
	t.enable()

	// Three users authenticate.
	for _, token := range []string{"t1", "t2", "t3"} {
		t.assignSimpleTokenToUser("root", token)
	}

	t.disable()
}
