// etcdccb9a3e0 reproduces a goroutine leak that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/cb9a3e04b141d150a370f1e6329428b621742041
//
// simpleHTTPClient.Do derived a cancellable context from the caller's and,
// when a header timeout was configured, derived a second one with a timeout
// and stored it in the same variables. Only the second cancel function was
// ever called. The first context kept its goroutine, which waits for the
// parent or the child to be done, for as long as the caller's context lived.
// The fix creates exactly one derived context.
//
// want: ok
package main

import "time"

// Context is the part of the context package the bug needs. A derived
// context runs a goroutine that lives until its parent or it is done, as the
// context package of the time did for a parent it did not know.
type Context struct {
	done chan struct{}
}

func derive(parent *Context) (*Context, func()) {
	child := &Context{done: make(chan struct{})}
	go func() {
		select {
		case <-parent.done:
		case <-child.done:
		}
	}()
	return child, func() { close(child.done) }
}

func WithCancel(parent *Context) (*Context, func()) {
	return derive(parent)
}

func WithTimeout(parent *Context, timeout time.Duration) (*Context, func()) {
	return derive(parent)
}

type simpleHTTPClient struct {
	headerTimeout time.Duration
}

func (c *simpleHTTPClient) Do(ctx *Context) {
	var hctx *Context
	var hcancel func()
	if c.headerTimeout > 0 {
		hctx, hcancel = WithTimeout(ctx, c.headerTimeout)
	} else {
		hctx, hcancel = WithCancel(ctx)
	}
	defer hcancel()

	// The request runs under hctx.
	select {
	case <-hctx.done:
	default:
	}
}

func main() {
	// The caller's context is never cancelled.
	ctx := &Context{done: make(chan struct{})}
	c := &simpleHTTPClient{headerTimeout: time.Second}
	c.Do(ctx)
}
