// serving3148 reproduces a data race that was fixed in Knative Serving.
//
// Upstream: https://github.com/knative/serving/pull/3148
//
// A revision controller test shared one controller between its cases. The
// controller was already running and reconciling a new revision, which sends
// requests through the fake client and so walks its reaction chain, when the
// test case installed its update hook by prepending a reactor to that same
// chain. Nothing ordered the two. The fix builds a controller per test case and
// installs the hooks before the controller is started.
//
// want: ok
package main

import "sync"

// Fake is the fake client: every request walks the reaction chain.
type Fake struct {
	ReactionChain []string
}

func (c *Fake) PrependReactor(reactor string) {
	c.ReactionChain = append([]string{reactor}, c.ReactionChain...)
}

func (c *Fake) Invokes(action string) int {
	handled := 0
	for range c.ReactionChain {
		handled++
	}
	return handled
}

type Controller struct {
	client    *Fake
	workqueue chan string
	wg        sync.WaitGroup
}

// Run starts one worker that reconciles each revision on the queue, which
// creates objects through the fake client.
func (c *Controller) Run() {
	c.wg.Add(1)
	go func() {
		defer c.wg.Done()
		for rev := range c.workqueue {
			c.client.Invokes("create deployment for " + rev)
		}
	}()
}

func main() {
	// The test case.
	client := &Fake{ReactionChain: []string{"object tracker"}}
	controller := &Controller{client: client, workqueue: make(chan string, 1)}
	client.PrependReactor("update hook")
	controller.Run()
	controller.workqueue <- "rev"

	// End of the test: stop the controller and wait for it.
	close(controller.workqueue)
	controller.wg.Wait()
}
