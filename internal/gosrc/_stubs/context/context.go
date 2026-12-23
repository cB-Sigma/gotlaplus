// Package context is gotlaplus's stand-in for the standard context
// package: cancellation, deadlines that can pass at any moment, and values.
//
// The functions marked gotlaplus:onestep run as a single step, which stands
// for the lock the real package holds while it does the same work.
package context

import (
	"errors"
	"time"
)

var (
	Canceled         = errors.New("context canceled")
	DeadlineExceeded = errors.New("context deadline exceeded")
)

type CancelFunc func()

type Context interface {
	Done() <-chan struct{}
	Err() error
	Value(key any) any
}

type ctx struct {
	done     chan struct{} // nil for a context that is never cancelled
	err      error
	children []*ctx
	parent   *ctx
	source   *ctx // a WithValue context takes Done and Err from here
	key, val any
}

func (c *ctx) Done() <-chan struct{} {
	if c.source != nil {
		return c.source.done
	}
	return c.done
}

func (c *ctx) Err() error {
	if c.source != nil {
		return c.source.Err()
	}
	return c.state()
}

//gotlaplus:onestep
func (c *ctx) state() error { return c.err }

func (c *ctx) Value(key any) any {
	for p := c; p != nil; p = p.parent {
		if p.key != nil && p.key == key {
			return p.val
		}
	}
	return nil
}

var background = &ctx{}

func Background() Context { return background }
func TODO() Context       { return background }

// newChild makes a cancellable context under parent.
func newChild(parent Context) *ctx {
	c := &ctx{done: make(chan struct{})}
	p, ok := parent.(*ctx)
	if !ok {
		return c
	}
	c.parent = p
	for p.source != nil {
		p = p.source
	}
	if p.done != nil {
		p.adopt(c)
	}
	return c
}

// adopt makes c a child of p, or cancels c at once if p is already
// cancelled.
//
//gotlaplus:onestep
func (p *ctx) adopt(c *ctx) {
	if p.err != nil {
		c.err = p.err
		close(c.done)
		return
	}
	p.children = append(p.children, c)
}

// cancel marks c and everything under it as done.
//
//gotlaplus:onestep
func (c *ctx) cancel(err error) {
	if c.err != nil {
		return
	}
	c.err = err
	close(c.done)
	for _, k := range c.children {
		k.cancel(err)
	}
	c.children = nil
}

func WithCancel(parent Context) (Context, CancelFunc) {
	c := newChild(parent)
	return c, func() { c.cancel(Canceled) }
}

// WithTimeout returns a context whose deadline can pass at any moment.
func WithTimeout(parent Context, timeout time.Duration) (Context, CancelFunc) {
	c := newChild(parent)
	go func() {
		select {
		case <-time.After(timeout):
			c.cancel(DeadlineExceeded)
		case <-c.done:
		}
	}()
	return c, func() { c.cancel(Canceled) }
}

// WithDeadline is WithTimeout: there is no clock, so any deadline can pass
// at any moment.
func WithDeadline(parent Context, deadline time.Time) (Context, CancelFunc) {
	return WithTimeout(parent, 0)
}

func WithValue(parent Context, key, val any) Context {
	c := &ctx{key: key, val: val}
	if p, ok := parent.(*ctx); ok {
		c.parent = p
		c.source = p
	}
	return c
}
