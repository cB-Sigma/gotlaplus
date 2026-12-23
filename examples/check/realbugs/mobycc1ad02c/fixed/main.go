// mobycc1ad02c reproduces a data race that was fixed in Docker (moby).
//
// Upstream: https://github.com/moby/moby/commit/c1ad02ccc8791b3c517aa37223d27792863cbf17
//
// The mock CloudWatch Logs client of the awslogs driver tests passed the
// PutLogEvents input it was given straight to the test over a channel. The
// input's event slice belongs to the driver's batching goroutine, which
// reuses it for the next batch as soon as the call returns, while the test is
// still inspecting what it received. The fix has the mock copy the events before
// handing them over.
//
// want: ok
package main

type PutLogEventsInput struct {
	LogEvents []string
}

type mockcwlogsclient struct {
	putLogEventsArgument chan *PutLogEventsInput
	putLogEventsResult   chan string
}

func (m *mockcwlogsclient) PutLogEvents(input *PutLogEventsInput) string {
	events := make([]string, len(input.LogEvents))
	copy(events, input.LogEvents)
	m.putLogEventsArgument <- &PutLogEventsInput{LogEvents: events}
	return <-m.putLogEventsResult
}

// collectBatch is the driver's batching goroutine: it publishes a batch and
// then reuses the slice for the next one.
func collectBatch(client *mockcwlogsclient) {
	events := []string{"first batch"}
	client.PutLogEvents(&PutLogEventsInput{LogEvents: events})
	events = events[:0]
	events = append(events, "second batch")
}

func main() {
	mockClient := &mockcwlogsclient{
		putLogEventsArgument: make(chan *PutLogEventsInput, 1),
		putLogEventsResult:   make(chan string, 1),
	}
	go collectBatch(mockClient)

	// The test.
	argument := <-mockClient.putLogEventsArgument
	mockClient.putLogEventsResult <- "next sequence token"
	if argument.LogEvents[0] != "first batch" {
		panic("the test saw the events of a later batch")
	}
}
