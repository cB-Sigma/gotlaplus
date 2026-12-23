// cockroachce9631ff reproduces a data race that was fixed in CockroachDB.
//
// Upstream: https://github.com/cockroachdb/cockroach/commit/e9631ff35d1418bd9cb18e56e3180bd195c64f89
//
// The config package has global hooks that tests install and remove while
// holding testingLock. GetZoneConfigForID, which runs on server goroutines,
// checked the hook for nil and then called it without taking that lock, so
// it could read the variable while a test was changing it.
// The fix copies the hook into a local under testingLock and uses the copy.
//
// want: ok
package main

import (
	"errors"
	"sync"
)

type ZoneConfig struct {
	RangeMaxBytes int
}

var (
	// ZoneConfigHook is set by the server, and replaced by tests.
	ZoneConfigHook func(id int) (*ZoneConfig, error)

	testingLock sync.Mutex
)

var errNoHook = errors.New("ZoneConfigHook not set, unable to lookup zone config")

func GetZoneConfigForID(id int) (*ZoneConfig, error) {
	testingLock.Lock()
	hook := ZoneConfigHook
	testingLock.Unlock()
	if hook == nil {
		return nil, errNoHook
	}
	return hook(id)
}

// TestingDisableTableSplits removes the hook, as a test's cleanup does.
func TestingDisableTableSplits() {
	testingLock.Lock()
	ZoneConfigHook = nil
	testingLock.Unlock()
}

func main() {
	ZoneConfigHook = func(id int) (*ZoneConfig, error) {
		return &ZoneConfig{RangeMaxBytes: 64}, nil
	}

	// A server goroutine looks up a zone config while the test cleans up.
	go func() {
		_, _ = GetZoneConfigForID(1)
	}()
	TestingDisableTableSplits()
}
