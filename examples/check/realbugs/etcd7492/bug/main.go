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
//
// want: deadlock
package main

import (
	"sync"
	"time"
)

type simpleTokenTTLKeeper struct {
	tokens           map[string]bool
	addSimpleTokenCh chan string
	stopCh           chan chan struct{}
	deleteTokenFunc  func(string)
}

func newSimpleTokenTTLKeeper(deletefunc func(string)) *simpleTokenTTLKeeper {
	stk := &simpleTokenTTLKeeper{
		tokens:           make(map[string]bool),
		addSimpleTokenCh: make(chan string, 1),
		stopCh:           make(chan chan struct{}),
		deleteTokenFunc:  deletefunc,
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
	tm.addSimpleTokenCh <- token
}

func (tm *simpleTokenTTLKeeper) run() {
	for {
		select {
		case t := <-tm.addSimpleTokenCh:
			tm.tokens[t] = true
		case <-time.After(time.Millisecond):
			// Every token the keeper knows of has expired by now.
			for t := range tm.tokens {
				tm.deleteTokenFunc(t)
				delete(tm.tokens, t)
			}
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
	t.simpleTokensMu.Lock()
	t.simpleTokens[token] = username
	t.simpleTokenKeeper.addSimpleToken(token)
	t.simpleTokensMu.Unlock()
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
