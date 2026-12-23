// grpc3090 reproduces a data race that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/3090
//
// newCCResolverWrapper stores the result of the resolver builder's Build in
// ccr.resolver. Build may report an error before it returns, and that report
// makes the wrapper start a polling goroutine that calls resolveNow, which
// reads ccr.resolver. resolveNow held the wrapper's mutex but the assignment
// did not, and it could not take it because the call made from inside Build
// needs the same mutex to start polling. The fix splits the mutex in two:
// one guards the polling state, the other guards the resolver field and is
// held across Build and the assignment.
//
// want: ok
package main

import "sync"

type dnsResolver struct{}

func (d *dnsResolver) ResolveNow() {}

type ccResolverWrapper struct {
	resolverMu sync.Mutex
	resolver   *dnsResolver
	pollingMu  sync.Mutex
	polling    sync.WaitGroup
}

func (ccr *ccResolverWrapper) resolveNow() {
	ccr.resolverMu.Lock()
	ccr.resolver.ResolveNow()
	ccr.resolverMu.Unlock()
}

// poll starts a goroutine that asks the resolver to try again.
func (ccr *ccResolverWrapper) poll() {
	ccr.pollingMu.Lock()
	defer ccr.pollingMu.Unlock()
	ccr.polling.Add(1)
	go func() {
		defer ccr.polling.Done()
		ccr.resolveNow()
	}()
}

func (ccr *ccResolverWrapper) ReportError() {
	ccr.poll()
}

// Build is the resolver builder. This resolver has bad news already.
func Build(ccr *ccResolverWrapper) *dnsResolver {
	ccr.ReportError()
	return &dnsResolver{}
}

func newCCResolverWrapper() *ccResolverWrapper {
	ccr := &ccResolverWrapper{}
	ccr.resolverMu.Lock()
	ccr.resolver = Build(ccr)
	ccr.resolverMu.Unlock()
	return ccr
}

func main() {
	ccr := newCCResolverWrapper()
	ccr.polling.Wait()
}
