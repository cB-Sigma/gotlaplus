// Package context is gotlaplus's stand-in for the standard context
// package: cancellation, deadlines that can pass at any moment, and values.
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
	lock     chan struct{} // a one-slot channel used as a mutex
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
	if c.done == nil {
		return nil
	}
	c.lock <- struct{}{}
	err := c.err
	<-c.lock
	return err
}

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
	c := &ctx{lock: make(chan struct{}, 1), done: make(chan struct{})}
	p, ok := parent.(*ctx)
	if !ok {
		return c
	}
	c.parent = p
	for p.source != nil {
		p = p.source
	}
	if p.done == nil {
		return c
	}
	p.lock <- struct{}{}
	if p.err != nil {
		err := p.err
		<-p.lock
		c.cancel(err)
		return c
	}
	p.children = append(p.children, c)
	<-p.lock
	return c
}

func (c *ctx) cancel(err error) {
	c.lock <- struct{}{}
	if c.err != nil {
		<-c.lock
		return
	}
	c.err = err
	close(c.done)
	kids := c.children
	c.children = nil
	<-c.lock
	for _, k := range kids {
		k.cancel(err)
	}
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

func WithValue(parent Context, key, val any) Context {
	c := &ctx{key: key, val: val}
	if p, ok := parent.(*ctx); ok {
		c.parent = p
		c.source = p
	}
	return c
}
