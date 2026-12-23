// Package atomic is gotlaplus's stand-in for sync/atomic. Each function
// marked gotlaplus:atomic runs as a single step that no other goroutine
// can interleave with, which is what the real operations guarantee.
//
// Unsigned values do not wrap around: all integers here are mathematical
// integers.
package atomic

//gotlaplus:atomic
func AddInt32(addr *int32, delta int32) int32 {
	*addr += delta
	return *addr
}

//gotlaplus:atomic
func LoadInt32(addr *int32) int32 { return *addr }

//gotlaplus:atomic
func StoreInt32(addr *int32, val int32) { *addr = val }

//gotlaplus:atomic
func SwapInt32(addr *int32, val int32) int32 {
	old := *addr
	*addr = val
	return old
}

//gotlaplus:atomic
func CompareAndSwapInt32(addr *int32, old, val int32) bool {
	if *addr != old {
		return false
	}
	*addr = val
	return true
}

type Int32 struct{ v int32 }

func (x *Int32) Load() int32           { return LoadInt32(&x.v) }
func (x *Int32) Store(val int32)       { StoreInt32(&x.v, val) }
func (x *Int32) Add(delta int32) int32 { return AddInt32(&x.v, delta) }
func (x *Int32) Swap(val int32) int32  { return SwapInt32(&x.v, val) }
func (x *Int32) CompareAndSwap(old, val int32) bool {
	return CompareAndSwapInt32(&x.v, old, val)
}

//gotlaplus:atomic
func AddInt64(addr *int64, delta int64) int64 {
	*addr += delta
	return *addr
}

//gotlaplus:atomic
func LoadInt64(addr *int64) int64 { return *addr }

//gotlaplus:atomic
func StoreInt64(addr *int64, val int64) { *addr = val }

//gotlaplus:atomic
func SwapInt64(addr *int64, val int64) int64 {
	old := *addr
	*addr = val
	return old
}

//gotlaplus:atomic
func CompareAndSwapInt64(addr *int64, old, val int64) bool {
	if *addr != old {
		return false
	}
	*addr = val
	return true
}

type Int64 struct{ v int64 }

func (x *Int64) Load() int64           { return LoadInt64(&x.v) }
func (x *Int64) Store(val int64)       { StoreInt64(&x.v, val) }
func (x *Int64) Add(delta int64) int64 { return AddInt64(&x.v, delta) }
func (x *Int64) Swap(val int64) int64  { return SwapInt64(&x.v, val) }
func (x *Int64) CompareAndSwap(old, val int64) bool {
	return CompareAndSwapInt64(&x.v, old, val)
}

//gotlaplus:atomic
func AddUint32(addr *uint32, delta uint32) uint32 {
	*addr += delta
	return *addr
}

//gotlaplus:atomic
func LoadUint32(addr *uint32) uint32 { return *addr }

//gotlaplus:atomic
func StoreUint32(addr *uint32, val uint32) { *addr = val }

//gotlaplus:atomic
func SwapUint32(addr *uint32, val uint32) uint32 {
	old := *addr
	*addr = val
	return old
}

//gotlaplus:atomic
func CompareAndSwapUint32(addr *uint32, old, val uint32) bool {
	if *addr != old {
		return false
	}
	*addr = val
	return true
}

type Uint32 struct{ v uint32 }

func (x *Uint32) Load() uint32            { return LoadUint32(&x.v) }
func (x *Uint32) Store(val uint32)        { StoreUint32(&x.v, val) }
func (x *Uint32) Add(delta uint32) uint32 { return AddUint32(&x.v, delta) }
func (x *Uint32) Swap(val uint32) uint32  { return SwapUint32(&x.v, val) }
func (x *Uint32) CompareAndSwap(old, val uint32) bool {
	return CompareAndSwapUint32(&x.v, old, val)
}

//gotlaplus:atomic
func AddUint64(addr *uint64, delta uint64) uint64 {
	*addr += delta
	return *addr
}

//gotlaplus:atomic
func LoadUint64(addr *uint64) uint64 { return *addr }

//gotlaplus:atomic
func StoreUint64(addr *uint64, val uint64) { *addr = val }

//gotlaplus:atomic
func SwapUint64(addr *uint64, val uint64) uint64 {
	old := *addr
	*addr = val
	return old
}

//gotlaplus:atomic
func CompareAndSwapUint64(addr *uint64, old, val uint64) bool {
	if *addr != old {
		return false
	}
	*addr = val
	return true
}

type Uint64 struct{ v uint64 }

func (x *Uint64) Load() uint64            { return LoadUint64(&x.v) }
func (x *Uint64) Store(val uint64)        { StoreUint64(&x.v, val) }
func (x *Uint64) Add(delta uint64) uint64 { return AddUint64(&x.v, delta) }
func (x *Uint64) Swap(val uint64) uint64  { return SwapUint64(&x.v, val) }
func (x *Uint64) CompareAndSwap(old, val uint64) bool {
	return CompareAndSwapUint64(&x.v, old, val)
}

type Bool struct{ v bool }

//gotlaplus:atomic
func (x *Bool) Load() bool { return x.v }

//gotlaplus:atomic
func (x *Bool) Store(val bool) { x.v = val }

//gotlaplus:atomic
func (x *Bool) Swap(val bool) bool {
	old := x.v
	x.v = val
	return old
}

//gotlaplus:atomic
func (x *Bool) CompareAndSwap(old, val bool) bool {
	if x.v != old {
		return false
	}
	x.v = val
	return true
}

// Value holds any value.
type Value struct{ v any }

//gotlaplus:atomic
func (x *Value) Load() any { return x.v }

//gotlaplus:atomic
func (x *Value) Store(val any) { x.v = val }

//gotlaplus:atomic
func (x *Value) Swap(val any) any {
	old := x.v
	x.v = val
	return old
}

// Pointer holds a *T.
type Pointer[T any] struct{ p *T }

//gotlaplus:atomic
func (x *Pointer[T]) Load() *T { return x.p }

//gotlaplus:atomic
func (x *Pointer[T]) Store(val *T) { x.p = val }

//gotlaplus:atomic
func (x *Pointer[T]) Swap(val *T) *T {
	old := x.p
	x.p = val
	return old
}

//gotlaplus:atomic
func (x *Pointer[T]) CompareAndSwap(old, val *T) bool {
	if x.p != old {
		return false
	}
	x.p = val
	return true
}

// Uintptr exists so that the standard library still compiles against this
// package. gotlaplus does not translate it.
type Uintptr struct{ v uintptr }
