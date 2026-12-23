// grpc3090 reproduces a data race that was fixed in gRPC-Go.
//
// Upstream: https://github.com/grpc/grpc-go/pull/3090
//
// newCCResolverWrapper stores the result of the resolver builder's Build in
// ccr.resolver. Build may report an error before it returns, and that report
// makes the wrapper start a polling goroutine that calls resolveNow, which
// reads ccr.resolver. resolveNow held the wrapper's mutex but the assignment
// did not, and it could not take it because the call made from inside Build
// needs the same mutex to start polling.
//
// want: data race
package main

import "sync"

type dnsResolver struct{}

func (d *dnsResolver) ResolveNow() {}

type ccResolverWrapper struct {
	mu       sync.Mutex
	resolver *dnsResolver
	polling  sync.WaitGroup
}

func (ccr *ccResolverWrapper) resolveNow() {
	ccr.mu.Lock()
	ccr.resolver.ResolveNow()
	ccr.mu.Unlock()
}

// poll starts a goroutine that asks the resolver to try again.
func (ccr *ccResolverWrapper) poll() {
	ccr.mu.Lock()
	defer ccr.mu.Unlock()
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
	ccr.resolver = Build(ccr)
	return ccr
}

func main() {
	ccr := newCCResolverWrapper()
	ccr.polling.Wait()
}
