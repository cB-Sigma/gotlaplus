// Package atomic is gotlaplus's stand-in for sync/atomic. Each operation
// runs under one package-wide lock, which gives the same results as the
// real, lock-free operations. The lock is a one-slot channel because this
// package cannot import sync.
package atomic

var lock = make(chan struct{}, 1)

func AddInt32(addr *int32, delta int32) int32 {
	lock <- struct{}{}
	*addr += delta
	v := *addr
	<-lock
	return v
}

func AddInt64(addr *int64, delta int64) int64 {
	lock <- struct{}{}
	*addr += delta
	v := *addr
	<-lock
	return v
}

func LoadInt32(addr *int32) int32 {
	lock <- struct{}{}
	v := *addr
	<-lock
	return v
}

func LoadInt64(addr *int64) int64 {
	lock <- struct{}{}
	v := *addr
	<-lock
	return v
}

func StoreInt32(addr *int32, val int32) {
	lock <- struct{}{}
	*addr = val
	<-lock
}

func StoreInt64(addr *int64, val int64) {
	lock <- struct{}{}
	*addr = val
	<-lock
}

func SwapInt32(addr *int32, val int32) int32 {
	lock <- struct{}{}
	old := *addr
	*addr = val
	<-lock
	return old
}

func SwapInt64(addr *int64, val int64) int64 {
	lock <- struct{}{}
	old := *addr
	*addr = val
	<-lock
	return old
}

func CompareAndSwapInt32(addr *int32, old, val int32) bool {
	lock <- struct{}{}
	ok := *addr == old
	if ok {
		*addr = val
	}
	<-lock
	return ok
}

func CompareAndSwapInt64(addr *int64, old, val int64) bool {
	lock <- struct{}{}
	ok := *addr == old
	if ok {
		*addr = val
	}
	<-lock
	return ok
}

type Int32 struct{ v int32 }

func (x *Int32) Load() int32           { return LoadInt32(&x.v) }
func (x *Int32) Store(val int32)       { StoreInt32(&x.v, val) }
func (x *Int32) Add(delta int32) int32 { return AddInt32(&x.v, delta) }
func (x *Int32) Swap(val int32) int32  { return SwapInt32(&x.v, val) }
func (x *Int32) CompareAndSwap(old, val int32) bool {
	return CompareAndSwapInt32(&x.v, old, val)
}

type Int64 struct{ v int64 }

func (x *Int64) Load() int64           { return LoadInt64(&x.v) }
func (x *Int64) Store(val int64)       { StoreInt64(&x.v, val) }
func (x *Int64) Add(delta int64) int64 { return AddInt64(&x.v, delta) }
func (x *Int64) Swap(val int64) int64  { return SwapInt64(&x.v, val) }
func (x *Int64) CompareAndSwap(old, val int64) bool {
	return CompareAndSwapInt64(&x.v, old, val)
}

type Bool struct{ v bool }

func (x *Bool) Load() bool {
	lock <- struct{}{}
	v := x.v
	<-lock
	return v
}

func (x *Bool) Store(val bool) {
	lock <- struct{}{}
	x.v = val
	<-lock
}

func (x *Bool) Swap(val bool) bool {
	lock <- struct{}{}
	old := x.v
	x.v = val
	<-lock
	return old
}

func (x *Bool) CompareAndSwap(old, val bool) bool {
	lock <- struct{}{}
	ok := x.v == old
	if ok {
		x.v = val
	}
	<-lock
	return ok
}

// Value holds any value.
type Value struct{ v any }

func (x *Value) Load() any {
	lock <- struct{}{}
	v := x.v
	<-lock
	return v
}

func (x *Value) Store(val any) {
	lock <- struct{}{}
	x.v = val
	<-lock
}

// The remaining names exist so that the standard library still compiles
// against this package. gotlaplus does not translate them.
type (
	Uint32  struct{ v uint32 }
	Uint64  struct{ v uint64 }
	Uintptr struct{ v uintptr }
)

func (x *Uint32) Load() uint32            { panic("gotlaplus: not supported") }
func (x *Uint32) Store(val uint32)        { panic("gotlaplus: not supported") }
func (x *Uint32) Add(delta uint32) uint32 { panic("gotlaplus: not supported") }
func (x *Uint64) Load() uint64            { panic("gotlaplus: not supported") }
func (x *Uint64) Store(val uint64)        { panic("gotlaplus: not supported") }
func (x *Uint64) Add(delta uint64) uint64 { panic("gotlaplus: not supported") }
