// Package grpc3090 models a data race in resolver set-up fixed in gRPC-Go.
//
//	Upstream: https://github.com/grpc/grpc-go/pull/3090
//	Kind:     data race (field assigned from a call that already started its reader)
//
// newCCResolverWrapper stores the result of the resolver builder's Build in
// ccr.resolver. Build may report a state or an error before it returns, and
// that report makes the wrapper start a polling goroutine that calls
// resolveNow, which reads ccr.resolver. resolveNow held the wrapper's mutex,
// but the assignment did not, and it could not simply take it because the
// call made from inside Build needs the same mutex to start polling. The fix
// splits the mutex in two: one guards the polling state, the other guards
// the resolver field and is held across Build and the assignment.
package grpc3090

import (
	"github.com/cB-Sigma/gotlaplus/examples/realbugs/internal/race"
	"github.com/cB-Sigma/gotlaplus/tla"
)

// Model is one Dial with a resolver that reports an error from inside Build.
// With fixed true the wrapper has separate polling and resolver mutexes.
func Model(fixed bool) func() {
	return func() {
		resolver := race.New("ccr.resolver")

		// Before the fix there is a single mutex.
		pollingMu := tla.NewMutex("ccr.mu")
		resolverMu := pollingMu
		if fixed {
			pollingMu = tla.NewMutex("ccr.pollingMu")
			resolverMu = tla.NewMutex("ccr.resolverMu")
		}

		var polling tla.WaitGroup

		resolveNow := func() {
			resolverMu.Lock()
			resolver.Read() // ccr.resolver.ResolveNow()
			resolverMu.Unlock()
		}
		poll := func() {
			pollingMu.Lock()
			defer pollingMu.Unlock()
			polling.Go(resolveNow)
		}
		build := func() {
			// The resolver has bad news already: ReportError -> poll.
			poll()
		}

		// newCCResolverWrapper
		if fixed {
			resolverMu.Lock()
		}
		build()
		resolver.Write() // ccr.resolver = <result of Build>
		if fixed {
			resolverMu.Unlock()
		}

		polling.Wait()
	}
}
