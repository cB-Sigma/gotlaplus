// etcdc7b7feb4 reproduces a goroutine leak that was fixed in etcd.
//
// Upstream: https://github.com/etcd-io/etcd/commit/7b7feb46fcf13da75f93797740ffc6034bb585ff
//
// TimeToLiveHTTP ran the HTTP request in a goroutine that reported its
// outcome on an unbuffered error channel, while the caller waited for either
// that report or the cancellation of its context. When the context was
// cancelled first the caller returned, and the request goroutine stayed
// blocked on its send for ever. The fix gives the channel a buffer, so the
// report can be left behind.
//
// want: ok
package main

import (
	"context"
	"errors"
	"math/rand"
	"time"
)

func TimeToLiveHTTP(ctx context.Context) error {
	errc := make(chan error, 2)
	go func() {
		// The request may fail, and so may reading the response body.
		if rand.Intn(2) == 0 {
			errc <- errors.New("request failed")
			return
		}
		if rand.Intn(2) == 0 {
			errc <- errors.New("cannot read response")
			return
		}
		errc <- nil
	}()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	TimeToLiveHTTP(ctx)
}
