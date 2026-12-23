// kubernetesc6205509 reproduces a data race that was fixed in Kubernetes.
//
// Upstream: https://github.com/kubernetes/kubernetes/commit/62055090b491e971bf24b69ef54a83ca0f93b8fd
//
// The replication controller's watch test started watchControllers in a
// goroutine. That goroutine calls the fake etcd client's Watch, which stores
// the response channel in the fake's public field. The test then slept ten
// milliseconds and used the field, assuming Watch had run by then. A sleep
// orders nothing, so the test raced with the assignment and could send on a
// channel field that was still nil.
//
// want: data race
package main

type FakeEtcdClient struct {
	WatchResponse chan string
}

func (f *FakeEtcdClient) Watch(receiver chan string) {
	f.WatchResponse = receiver
}

func watchControllers(client *FakeEtcdClient) {
	receiver := make(chan string)
	client.Watch(receiver)
	// The manager handles the response.
	<-receiver
}

func main() {
	fakeEtcd := &FakeEtcdClient{}
	go watchControllers(fakeEtcd)

	// The test slept here, which guarantees nothing.
	fakeEtcd.WatchResponse <- "controller foo set"
}
