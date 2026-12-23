// istio18454 reproduces a goroutine leak that was fixed in Istio.
//
// Upstream: https://github.com/istio/istio/pull/18454
//
// Galley's publishing strategy runs an event loop that selects on a timer, a
// reset channel and a stop channel. On a reset it followed the usual recipe:
// if Stop reports that the timer already fired, receive from timer.C to
// drain it. But the same loop may already have received that value in its
// timer case, and then the drain blocks for ever. The loop stops serving
// resets and never notices that it has been stopped. The fix drains with a
// select that has a default case.
//
// want: ok
package main

import "time"

const quiesceDuration = time.Second

type Strategy struct {
	timerRunning bool
	resetChan    chan struct{}
}

// OnChange is called by the processor for every change event.
func (s *Strategy) OnChange(stop <-chan struct{}) {
	if s.timerRunning {
		s.resetChan <- struct{}{}
		return
	}
	s.timerRunning = true
	go s.startTimer(stop)
}

func (s *Strategy) startTimer(stop <-chan struct{}) {
	timer := time.NewTimer(quiesceDuration)
	for {
		select {
		case <-timer.C:
			// Quiet for long enough: publish.
		case <-s.resetChan:
			if !timer.Stop() {
				select {
				case <-timer.C:
				default:
				}
			}
			// Start the next quiet period.
			timer = time.NewTimer(quiesceDuration)
		case <-stop:
			timer.Stop()
			return
		}
	}
}

func main() {
	stop := make(chan struct{})
	s := &Strategy{resetChan: make(chan struct{}, 1)}

	// Two change events arrive from the source.
	s.OnChange(stop)
	s.OnChange(stop)

	// The processor shuts down.
	close(stop)
}
